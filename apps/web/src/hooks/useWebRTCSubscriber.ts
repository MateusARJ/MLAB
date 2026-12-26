import { useState, useEffect, useRef, useCallback } from 'react';
import type { ChatMutedPayload, ErrorPayload } from '@mlab/types';
import { CLOSE_REMOVED_BY_MODERATOR, MODERATION_TEXT } from '@mlab/types';
import { buildQualityReport, QUALITY_REPORT_INTERVAL_MS } from './qualityReport';
import { mergePrivateHistory, replacePublicHistory } from './chatHistory';

/** Texto padrão do aviso de limite do chat quando o servidor não envia mensagem (005/C-503). */
export const CHAT_RATE_LIMITED_FALLBACK = 'Você está enviando mensagens rápido demais. Aguarde alguns segundos.';
const CHAT_NOTICE_DURATION_MS = 5000;

// Reinício de ICE do aluno (059/C-5905): espera em `disconnected` antes de pedir e prazo para voltar a `connected`.
export const ICE_RESTART_WAIT_MS = 3000;
export const ICE_RESTART_DEADLINE_MS = 10000;

/** Mídia já estabelecida que vale manter quando só a sinalização cai (059/RF-5906). */
function isMediaEstablished(pc: RTCPeerConnection): boolean {
  const state = (pc as any).connectionState as string | undefined;
  const ice = pc.iceConnectionState as string | undefined;
  return state === 'connected' || state === 'disconnected' || ice === 'connected' || ice === 'completed';
}

function parseJwtSub(token: string): string | null {
  try {
    const parts = token.split('.');
    if (parts.length < 2) return null;
    const payload = JSON.parse(atob(parts[1].replace(/-/g, '+').replace(/_/g, '/')));
    return payload.sub || null;
  } catch {
    return null;
  }
}

export function useWebRTCSubscriber(token: string, roomInfo: { room_id: string; ws_url: string; ice_servers: any[]; participant_id?: string }) {
  const [stream, setStream] = useState<MediaStream | null>(null);
  const [autoplayBlocked, setAutoplayBlocked] = useState(false);
  const [connectionStatus, setConnectionStatus] = useState<
    | 'connecting'
    | 'connected'
    | 'reconnecting'
    | 'closed'
    | 'duplicate'
    | 'student-id-in-use'
    | 'removed'
    | 'publishing'
    | 'waiting'
  >('connecting');
  const [isStreamPaused, setIsStreamPaused] = useState<boolean>(false);
  const [sharedFiles, setSharedFiles] = useState<any[]>([]);
  const [messages, setMessages] = useState<any[]>([]);
  // O primeiro private-chat-history é o carregamento inicial; os seguintes vêm de reconexões (066/RF-6609).
  const privateHistoryLoadedRef = useRef(false);
  const [isHandRaised, setIsHandRaised] = useState<boolean>(false);
  const [chatNotice, setChatNotice] = useState<string | null>(null);
  // WebSocket da sala aberto: o chat só aceita mensagens quando verdadeiro (005/RF-506, C-506).
  const [isChatReady, setIsChatReady] = useState<boolean>(false);
  // Moderação pelo painel de diagnóstico (058/RF-5831, RF-5832): silêncio do próprio aluno, chat pausado e aviso.
  const [chatMuted, setChatMuted] = useState<ChatMutedPayload | null>(null);
  const [isChatPaused, setIsChatPaused] = useState<boolean>(false);
  const [moderatorNotice, setModeratorNotice] = useState<string>('');
  const chatNoticeTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const dismissChatNotice = useCallback(() => {
    if (chatNoticeTimerRef.current) {
      clearTimeout(chatNoticeTimerRef.current);
      chatNoticeTimerRef.current = null;
    }
    setChatNotice(null);
  }, []);

  const showChatNotice = useCallback((text: string) => {
    if (chatNoticeTimerRef.current) clearTimeout(chatNoticeTimerRef.current);
    setChatNotice(text);
    chatNoticeTimerRef.current = setTimeout(() => {
      chatNoticeTimerRef.current = null;
      setChatNotice(null);
    }, CHAT_NOTICE_DURATION_MS);
  }, []);

  useEffect(() => () => {
    if (chatNoticeTimerRef.current) clearTimeout(chatNoticeTimerRef.current);
  }, []);

  // Silêncio com prazo: o campo volta sozinho quando o prazo vence (058/RF-5831).
  useEffect(() => {
    if (!chatMuted?.muted || !chatMuted.until) return;
    const ms = new Date(chatMuted.until).getTime() - Date.now();
    if (!(ms > 0)) {
      setChatMuted(null);
      return;
    }
    const timer = setTimeout(() => setChatMuted(null), ms);
    return () => clearTimeout(timer);
  }, [chatMuted]);

  // Motivo que impede o aluno de enviar mensagens agora, ou null (058/RF-5831).
  const chatBlockedReason: string | null = isChatPaused
    ? MODERATION_TEXT.chatPaused
    : chatMuted?.muted
      ? MODERATION_TEXT.muted
      : null;

  const pcRef = useRef<RTCPeerConnection | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const reconnectAttemptRef = useRef(0);
  const reconnectTimerRef = useRef<any>(null);
  // Reinício de ICE em andamento ou agendado (059/RF-5907).
  const iceRestartTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const iceRestartInFlightRef = useRef(false);
  // Envio periódico do quality-report da conexão de mídia atual (059/RF-5913).
  const qualityTimerRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const stopQualityReports = () => {
    if (qualityTimerRef.current) {
      clearInterval(qualityTimerRef.current);
      qualityTimerRef.current = null;
    }
  };
  const hasSubscribedStateRef = useRef(false);
  const isCleanedUpRef = useRef(false);
  const isClosedRef = useRef(false);
  const connectionStatusRef = useRef(connectionStatus);
  connectionStatusRef.current = connectionStatus;

  const myParticipantId = (roomInfo as any)?.participant_id || parseJwtSub(token);
  const myParticipantIdRef = useRef<string | null>(myParticipantId);
  myParticipantIdRef.current = myParticipantId;

  const roomId = roomInfo?.room_id;
  const wsUrl = roomInfo?.ws_url;
  const iceServers = roomInfo?.ice_servers;

  const connect = useCallback(() => {
    if (isCleanedUpRef.current || isClosedRef.current) return;

    // Evita conexões duplicadas se o WebSocket atual já estiver aberto ou conectando
    if (wsRef.current && (wsRef.current.readyState === WebSocket.OPEN || wsRef.current.readyState === WebSocket.CONNECTING)) {
      return;
    }

    setConnectionStatus('connecting');
    setIsChatReady(false);

    let finalWsUrl = wsUrl;
    if (typeof window !== 'undefined' && window.location && window.location.host) {
      const wsProto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
      finalWsUrl = `${wsProto}//${window.location.host}/ws/rooms/${roomId}/signal`;
    }

    const ws = new WebSocket(`${finalWsUrl}?token=${token}`);
    wsRef.current = ws;

    // A mídia pode sobreviver a este WebSocket (059/RF-5906): os handlers da PC enviam pela sinalização atual.
    const sendSignal = (message: unknown): boolean => {
      const current = wsRef.current;
      if (current && current.readyState === WebSocket.OPEN) {
        current.send(JSON.stringify(message));
        return true;
      }
      return false;
    };

    const clearIceRestart = () => {
      if (iceRestartTimerRef.current) {
        clearTimeout(iceRestartTimerRef.current);
        iceRestartTimerRef.current = null;
      }
      iceRestartInFlightRef.current = false;
    };

    // Pede ao servidor uma oferta com ICE restart na mesma conexão; se ela não voltar no prazo, recria (059/RF-5907).
    const requestIceRestart = (pc: RTCPeerConnection) => {
      if (pcRef.current !== pc || iceRestartInFlightRef.current) return;
      if (iceRestartTimerRef.current) {
        clearTimeout(iceRestartTimerRef.current);
        iceRestartTimerRef.current = null;
      }
      // Sem sinalização aberta, o pedido sai quando ela voltar (ws.onopen).
      if (!sendSignal({ type: 'subscribe-request', payload: { ice_restart: true } })) return;
      console.warn('[WebRTC] Mídia caiu; pedindo reinício de ICE ao servidor');
      iceRestartInFlightRef.current = true;
      iceRestartTimerRef.current = setTimeout(() => {
        iceRestartTimerRef.current = null;
        iceRestartInFlightRef.current = false;
        if (pcRef.current !== pc) return;
        if (pc.iceConnectionState === 'connected' || pc.iceConnectionState === 'completed') return;
        const current = wsRef.current;
        if (current && current.readyState === WebSocket.OPEN) {
          console.warn('[WebRTC] Reinício de ICE sem sucesso; recriando a conexão de mídia');
          setupPeerConnectionAndSubscribe(current);
        }
      }, ICE_RESTART_DEADLINE_MS);
    };

    // A cada 2 s, com a mídia connected, conta à SFU o que o aluno decodifica (059/RF-5913), pela sinalização atual.
    const startQualityReports = (pc: RTCPeerConnection) => {
      stopQualityReports();
      qualityTimerRef.current = setInterval(() => {
        if (pcRef.current !== pc || pc.connectionState !== 'connected' || typeof pc.getStats !== 'function') return;
        pc.getStats()
          .then((stats) => {
            const report = buildQualityReport(stats as any);
            if (report && pcRef.current === pc) sendSignal({ type: 'quality-report', payload: report });
          })
          .catch(() => {});
      }, QUALITY_REPORT_INTERVAL_MS);
    };

    const setupPeerConnectionAndSubscribe = (targetWs: WebSocket) => {
      clearIceRestart();
      stopQualityReports();
      if (pcRef.current) {
        try {
          pcRef.current.close();
        } catch {}
        pcRef.current = null;
      }
      setStream(null);

      const pc = new RTCPeerConnection({
        iceServers: Array.isArray(iceServers)
          ? iceServers
          : [{ urls: 'stun:stun.l.google.com:19302' }],
      });
      pcRef.current = pc;
      hasSubscribedStateRef.current = true;
      startQualityReports(pc);

      pc.ontrack = (event) => {
        // Reduz o buffer de jitter para zero para latência ultra-baixa em tempo real (< 100ms)
        const receiver = event.receiver;
        if (receiver) {
          try {
            // @ts-ignore
            if ('playoutDelayHint' in receiver) {
              // @ts-ignore
              receiver.playoutDelayHint = 0;
            }
            // @ts-ignore
            if ('jitterBufferTarget' in receiver) {
              // @ts-ignore
              receiver.jitterBufferTarget = 0;
            }
          } catch {}
        }

        setStream((prev) => {
          const activePrevTracks = prev ? prev.getTracks().filter((t) => t.readyState === 'live') : [];
          if (activePrevTracks.some((t) => t.id === event.track.id)) {
            return prev;
          }
          // Retorna nova instância de MediaStream contendo apenas faixas ativas para atualizar o elemento <video>
          return new MediaStream([...activePrevTracks, event.track]);
        });
      };

      pc.onicecandidate = (event) => {
        if (event.candidate) {
          sendSignal({
            type: 'ice-candidate',
            payload: { candidate: JSON.stringify(event.candidate) },
          });
        }
      };

      // O keyframe de quem acabou de conectar é pedido pela SFU, uma vez por conexão (059/RF-5908); o aluno só pede
      // keyframe quando detecta o vídeo congelado (requestKeyframe, usado pela sala).
      pc.onconnectionstatechange = () => {
        if (pc.connectionState === 'connected') {
          setConnectionStatus('connected');
        }
      };

      // Monitoramento de ICE (RF-25): o aluno só responde ofertas, então o reinício é pedido ao servidor, que manda
      // uma oferta com ICE restart (059/RF-5907): 3 s em disconnected, ou na hora em failed.
      pc.oniceconnectionstatechange = () => {
        if (pcRef.current !== pc) return;
        if (pc.iceConnectionState === 'connected' || pc.iceConnectionState === 'completed') {
          setConnectionStatus('connected');
          clearIceRestart();
        } else if (pc.iceConnectionState === 'disconnected') {
          if (!iceRestartTimerRef.current && !iceRestartInFlightRef.current) {
            iceRestartTimerRef.current = setTimeout(() => {
              iceRestartTimerRef.current = null;
              if (pc.iceConnectionState === 'disconnected' || pc.iceConnectionState === 'failed') {
                requestIceRestart(pc);
              }
            }, ICE_RESTART_WAIT_MS);
          }
        } else if (pc.iceConnectionState === 'failed') {
          requestIceRestart(pc);
        }
      };

      if (targetWs.readyState === WebSocket.OPEN) {
        targetWs.send(
          JSON.stringify({
            type: 'subscribe-request',
            payload: {},
          })
        );
      }
    };

    ws.onopen = () => {
      if (wsRef.current === ws) setIsChatReady(true);
      // Só a sinalização caiu e voltou: a mídia já estabelecida continua, sem nova assinatura nem keyframe
      // (059/RF-5906). Se ela também caiu, pede o reinício de ICE pela sinalização nova.
      const existing = pcRef.current;
      if (existing && isMediaEstablished(existing)) {
        console.info('[WebRTC] Sinalização reconectada; mídia mantida');
        const ice = existing.iceConnectionState;
        if ((ice === 'disconnected' || ice === 'failed') && !iceRestartInFlightRef.current) {
          requestIceRestart(existing);
        }
        return;
      }
      // Solicita a transmissão ao abrir a conexão WebSocket
      setupPeerConnectionAndSubscribe(ws);
    };

    // Uma fila por WebSocket: as mensagens de sinalização são tratadas uma de cada vez, na ordem de chegada, para um
    // stream-started não fechar a PeerConnection no meio da negociação de uma offer (023/RF-2305).
    let messageQueue: Promise<void> = Promise.resolve();

    const handleMessage = async (data: string) => {
      try {
        const msg = JSON.parse(data);
        if (msg.type === 'chat-message') {
          setMessages((prev) => [...prev, msg.payload]);
        } else if (msg.type === 'chat-message-pinned') {
          const pinUpdate = msg.payload;
          if (pinUpdate && pinUpdate.message_id) {
            setMessages((prev) =>
              prev.map((m) =>
                (m.message_id || m.id) === pinUpdate.message_id
                  ? { ...m, pinned: !!pinUpdate.pinned }
                  : m
              )
            );
          }
        } else if (msg.type === 'chat-message-deleted') {
          // Mensagem apagada pelo moderador: some o conteúdo e a fixação (058/RF-5830).
          const deletedId = msg.payload?.message_id;
          if (deletedId) {
            setMessages((prev) =>
              prev.map((m) =>
                (m.message_id || m.id) === deletedId ? { ...m, content: '', pinned: false, deleted: true } : m
              )
            );
          }
        } else if (msg.type === 'chat-muted') {
          setChatMuted(msg.payload?.muted ? (msg.payload as ChatMutedPayload) : null);
        } else if (msg.type === 'chat-paused') {
          setIsChatPaused(!!msg.payload?.paused);
        } else if (msg.type === 'moderator-notice') {
          setModeratorNotice(typeof msg.payload?.text === 'string' ? msg.payload.text : '');
        } else if (msg.type === 'chat-history') {
          if (msg.payload && Array.isArray(msg.payload.messages)) {
            const history = msg.payload.messages;
            setMessages((prev) => replacePublicHistory(prev, history));
          }
        } else if (msg.type === 'private-chat-history') {
          if (msg.payload && Array.isArray(msg.payload.messages)) {
            const history = msg.payload.messages;
            const firstLoad = !privateHistoryLoadedRef.current;
            privateHistoryLoadedRef.current = true;
            setMessages((prev) => mergePrivateHistory(prev, history, firstLoad));
          }
        } else if (msg.type === 'stream-paused') {
          setIsStreamPaused(!!msg.payload?.paused);
        } else if (msg.type === 'file-shared') {
          if (msg.payload) {
            setSharedFiles((prev) => {
              if (prev.some((f) => f.id === msg.payload.id)) return prev;
              return [...prev, msg.payload];
            });
          }
        } else if (msg.type === 'files-history') {
          if (msg.payload && Array.isArray(msg.payload.files)) {
            setSharedFiles(msg.payload.files);
          }
        } else if (msg.type === 'hand-updated') {
          const myId = myParticipantIdRef.current;
          if (msg.payload && (!myId || msg.payload.participant_id === myId)) {
            setIsHandRaised(!!msg.payload.raised);
          }
        } else if (msg.type === 'participants-update') {
          const myId = myParticipantIdRef.current;
          if (myId && msg.payload && Array.isArray(msg.payload.participants)) {
            const me = msg.payload.participants.find((p: any) => p.participant_id === myId);
            if (me && typeof me.hand_raised === 'boolean') {
              setIsHandRaised(me.hand_raised);
            }
          }
        } else if (msg.type === 'stream-started') {
          // O professor iniciou a transmissão com vídeo pronto: reinicializa PeerConnection e conecta sem F5
          setConnectionStatus('publishing');
          setupPeerConnectionAndSubscribe(ws);
        } else if (msg.type === 'session-state') {
          if (msg.payload && msg.payload.status === 'closed') {
            isClosedRef.current = true;
            connectionStatusRef.current = 'closed';
            setConnectionStatus('closed');
            setStream(null);
            if (reconnectTimerRef.current) {
              clearTimeout(reconnectTimerRef.current);
              reconnectTimerRef.current = null;
            }
            stopQualityReports();
            if (pcRef.current) {
              pcRef.current.close();
              pcRef.current = null;
            }
            if (wsRef.current) {
              wsRef.current.onclose = null;
              wsRef.current.close(1000, 'Session closed');
              wsRef.current = null;
            }
            setIsChatReady(false);
          } else {
            setConnectionStatus(msg.payload.status);
            if (msg.payload.status === 'publishing') {
              if (!hasSubscribedStateRef.current || !pcRef.current) {
                setupPeerConnectionAndSubscribe(ws);
              }
            } else if (msg.payload.status === 'waiting' || msg.payload.status === 'reconnecting') {
              hasSubscribedStateRef.current = false;
            }
          }
        } else if (msg.type === 'room-closed') {
          isClosedRef.current = true;
          connectionStatusRef.current = 'closed';
          setConnectionStatus('closed');
          setStream(null);
          if (reconnectTimerRef.current) {
            clearTimeout(reconnectTimerRef.current);
            reconnectTimerRef.current = null;
          }
          stopQualityReports();
          if (pcRef.current) {
            pcRef.current.close();
            pcRef.current = null;
          }
          if (wsRef.current) {
            wsRef.current.onclose = null;
            wsRef.current.close(1000, 'Room closed');
            wsRef.current = null;
          }
          setIsChatReady(false);
        } else if (msg.type === 'offer') {
          const currentPc = pcRef.current;
          if (currentPc && msg.payload && msg.payload.sdp) {
            if (currentPc.signalingState !== 'stable' && currentPc.signalingState !== 'have-local-offer') {
              console.warn('Ignorando offer fora de estado estável:', currentPc.signalingState);
              return;
            }
            // A PC pode ser trocada ou fechada fora da fila (desmontagem, reconexão) enquanto a negociação
            // aguarda: nesse caso o resultado é descartado e nenhuma answer sai (023/RF-2306).
            const isStale = () => pcRef.current !== currentPc || currentPc.signalingState === 'closed';
            await currentPc.setRemoteDescription(
              new RTCSessionDescription({
                type: 'offer',
                sdp: msg.payload.sdp,
              })
            );
            if (isStale()) return;
            // Garante que todos os receptores WebRTC (vídeo e áudio) operem em ultra-baixa latência (zero playout delay)
            currentPc.getReceivers().forEach((receiver) => {
              try {
                // @ts-ignore
                if ('playoutDelayHint' in receiver) receiver.playoutDelayHint = 0;
                // @ts-ignore
                if ('jitterBufferTarget' in receiver) receiver.jitterBufferTarget = 0;
              } catch {}
            });
            const answer = await currentPc.createAnswer();
            if (isStale()) return;
            await currentPc.setLocalDescription(answer);
            if (isStale()) return;
            if (ws.readyState === WebSocket.OPEN) {
              ws.send(
                JSON.stringify({
                  type: 'answer',
                  payload: { sdp: answer.sdp },
                })
              );
            }
          }
        } else if (msg.type === 'ice-candidate') {
          const currentPc = pcRef.current;
          if (currentPc && msg.payload && msg.payload.candidate) {
            try {
              const candInit = JSON.parse(msg.payload.candidate);
              await currentPc.addIceCandidate(new RTCIceCandidate(candInit));
            } catch {
              // Não insiste numa PC já substituída ou fechada (023/RF-2306)
              if (pcRef.current !== currentPc || currentPc.signalingState === 'closed') return;
              await currentPc.addIceCandidate(new RTCIceCandidate({ candidate: msg.payload.candidate }));
            }
          }
        } else if (msg.type === 'error') {
          // Erros de sinalização não encerram a conexão. O limite do chat vira aviso visual
          // (001/plan.md §10b — 005/C-503).
          const err = msg.payload as ErrorPayload | undefined;
          if (err?.code === 'CHAT_RATE_LIMITED') {
            showChatNotice(err.message?.trim() || CHAT_RATE_LIMITED_FALLBACK);
          } else if (err?.code === 'CHAT_MUTED') {
            showChatNotice(MODERATION_TEXT.muted);
          } else if (err?.code === 'CHAT_PAUSED') {
            showChatNotice(MODERATION_TEXT.chatPaused);
          } else if (err) {
            console.warn('Erro de sinalização:', err.code, err.message);
          }
        } else if (msg.type === 'ice-servers') {
          const currentPc = pcRef.current;
          if (currentPc && msg.payload && msg.payload.ice_servers) {
            currentPc.setConfiguration({ iceServers: msg.payload.ice_servers });
          }
        }
      } catch (err) {
        console.error('Erro ao processar mensagem WS:', err);
      }
    };

    ws.onmessage = (evt) => {
      messageQueue = messageQueue.then(() => handleMessage(evt.data));
      return messageQueue;
    };

    ws.onclose = (evt) => {
      if (wsRef.current === ws) setIsChatReady(false);
      if (isCleanedUpRef.current) return;

      // Sessão aberta em outra aba ou dispositivo (RN-04 — 4001 Duplicate Session): não reconecta.
      if (evt.code === 4001) {
        isClosedRef.current = true;
        connectionStatusRef.current = 'duplicate';
        setConnectionStatus('duplicate');
        return;
      }

      // Outro aluno com a mesma matrícula já está na sala (RN-04, ADR 0010 — 4002 Student ID In Use):
      // a conexão foi recusada e não reconecta (027/RF-2706).
      if (evt.code === 4002) {
        isClosedRef.current = true;
        connectionStatusRef.current = 'student-id-in-use';
        setConnectionStatus('student-id-in-use');
        return;
      }

      // Removido ou banido pelo moderador (058/RF-5829 — 4003 Removed By Moderator): não reconecta.
      if (evt.code === CLOSE_REMOVED_BY_MODERATOR) {
        isClosedRef.current = true;
        connectionStatusRef.current = 'removed';
        setConnectionStatus('removed');
        return;
      }

      // Trata encerramento intencional da sala pelo professor (4004 / 1000)
      if (
        isClosedRef.current ||
        connectionStatusRef.current === 'closed' ||
        evt.code === 1000 ||
        evt.code === 4004
      ) {
        isClosedRef.current = true;
        connectionStatusRef.current = 'closed';
        setConnectionStatus('closed');
        return;
      }

      // Reconexão com backoff exponencial: 1s, 2s, 4s, 8s, 16s, 30s (RF-19, RN-14)
      if (reconnectAttemptRef.current >= 4) {
        // Se o servidor/app do professor foi fechado e não responde após 4 tentativas (~15s), encerra a sessão
        isClosedRef.current = true;
        connectionStatusRef.current = 'closed';
        setConnectionStatus('closed');
        return;
      }

      setConnectionStatus('reconnecting');
      const attempts = reconnectAttemptRef.current;
      const delay = Math.min(1000 * Math.pow(2, attempts), 30000);
      reconnectAttemptRef.current += 1;

      reconnectTimerRef.current = setTimeout(() => {
        connect();
      }, delay);
    };
  }, [token, roomId, wsUrl, iceServers, showChatNotice]);

  useEffect(() => {
    isCleanedUpRef.current = false;
    // Abre a conexão um tick depois da montagem, cancelável no cleanup (044/RF-4401). Uma montagem desfeita na hora,
    // como a do StrictMode, não deixa um WebSocket descartável a caminho do hub: se ele registrasse depois do
    // definitivo, o hub fecharia o definitivo com 4001 (027/RF-2704) e o aluno veria um aviso falso de outra aba.
    const initialConnectTimer = setTimeout(connect, 0);
    return () => {
      isCleanedUpRef.current = true;
      clearTimeout(initialConnectTimer);
      if (iceRestartTimerRef.current) {
        clearTimeout(iceRestartTimerRef.current);
        iceRestartTimerRef.current = null;
      }
      iceRestartInFlightRef.current = false;
      stopQualityReports();
      if (reconnectTimerRef.current) {
        clearTimeout(reconnectTimerRef.current);
        reconnectTimerRef.current = null;
      }
      if (wsRef.current) {
        wsRef.current.onclose = null;
        wsRef.current.close();
        wsRef.current = null;
      }
      setIsChatReady(false);
      if (pcRef.current) {
        pcRef.current.close();
        pcRef.current = null;
      }
    };
  }, [connect]);

  // Carrega lista inicial de arquivos compartilhados
  useEffect(() => {
    if (!roomId) return;
    fetch(`/rooms/${roomId}/files`, { headers: { Authorization: `Bearer ${token}` } })
      .then((res) => (res.ok ? res.json() : []))
      .then((data) => {
        if (Array.isArray(data)) {
          setSharedFiles((prev) => {
            const map = new Map();
            prev.forEach((f) => map.set(f.id, f));
            data.forEach((f) => map.set(f.id, f));
            return Array.from(map.values());
          });
        }
      })
      .catch((err) => console.warn('Erro ao carregar arquivos da sala:', err));
  }, [roomId, token]);

  const sendChatMessage = useCallback((text: string, isPrivate: boolean = false) => {
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      wsRef.current.send(
        JSON.stringify({
          type: 'chat-message',
          payload: { content: text, is_private: isPrivate },
        })
      );
    }
  }, []);

  const requestKeyframe = useCallback(() => {
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      wsRef.current.send(JSON.stringify({ type: 'request-keyframe', payload: {} }));
    }
  }, []);

  const toggleHand = useCallback((desiredRaised?: boolean) => {
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      const nextRaised = typeof desiredRaised === 'boolean' ? desiredRaised : !isHandRaised;
      try {
        wsRef.current.send(
          JSON.stringify({
            type: 'raise-hand',
            payload: { raised: nextRaised },
          })
        );
        setIsHandRaised(nextRaised);
      } catch (err) {
        console.warn('Erro ao enviar sinal de raise-hand:', err);
      }
    }
  }, [isHandRaised]);

  return {
    stream,
    autoplayBlocked,
    setAutoplayBlocked,
    connectionStatus,
    isStreamPaused,
    sharedFiles,
    messages,
    isHandRaised,
    toggleHand,
    sendChatMessage,
    requestKeyframe,
    chatNotice,
    dismissChatNotice,
    isChatReady,
    chatBlockedReason,
    moderatorNotice,
  };
}
