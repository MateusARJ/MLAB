import { useState, useRef, useEffect, useCallback } from 'react';
import { clearHandToastOnLower, clearHandToastOnParticipants, type HandToast } from './handToast';
import { mergePrivateHistory, replacePublicHistory } from './chatHistory';
import {
  collectSenderStats,
  collectSourceFps,
  CPU_FALLBACK_SAMPLES,
  formatSenderStats,
  nextCpuStrikes,
  SENDER_STATS_INTERVAL_MS,
  type SenderStatsHistory,
} from './publisherStats';

export interface UseWebRTCPublisherProps {
  roomId: string;
  stream: MediaStream | null;
  token: string | null;
  wsUrl?: string;
  targetFps?: 30 | 60;
}

/**
 * Escapa os metacaracteres de expressão regular. O payload type vem do SDP, que pode ser a answer do servidor;
 * mesmo capturado como dígitos, ele passa pelo escape antes de entrar num `new RegExp` (056/RF-5603).
 */
function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

export type SimulcastRid = 'q' | 'h' | 'f';

export interface SimulcastLayer {
  rid: SimulcastRid;
  scaleResolutionDownBy: number;
  maxBitrate: number;
  maxFramerate: number;
}

/**
 * Camadas do vídeo do professor (059/C-5901), da menor para a maior, como o Chrome espera. A camada f é a publicação
 * de antes do simulcast: resolução de captura, FPS escolhido e 6 Mbps (60 FPS) ou 4 Mbps (30 FPS).
 */
export function simulcastLayers(fps: 30 | 60): SimulcastLayer[] {
  return fps === 60
    ? [
        { rid: 'q', scaleResolutionDownBy: 3, maxBitrate: 600_000, maxFramerate: 30 },
        { rid: 'h', scaleResolutionDownBy: 1.5, maxBitrate: 2_500_000, maxFramerate: 60 },
        { rid: 'f', scaleResolutionDownBy: 1, maxBitrate: 6_000_000, maxFramerate: 60 },
      ]
    : [
        { rid: 'q', scaleResolutionDownBy: 3, maxBitrate: 500_000, maxFramerate: 30 },
        { rid: 'h', scaleResolutionDownBy: 1.5, maxBitrate: 1_500_000, maxFramerate: 30 },
        { rid: 'f', scaleResolutionDownBy: 1, maxBitrate: 4_000_000, maxFramerate: 30 },
      ];
}

/**
 * Ajusta os parâmetros de envio de vídeo ao FPS escolhido. Em simulcast, cada camada recebe o perfil dela e mantém o
 * `active` atual (a camada h desligada pelo fallback de CPU continua desligada); numa camada só, vale a publicação de
 * antes do simulcast (RN-5903).
 */
export function buildVideoSenderParameters(
  params: RTCRtpSendParameters,
  fps: 30 | 60,
  simulcast: boolean
): RTCRtpSendParameters {
  if (!params.encodings || params.encodings.length === 0) {
    params.encodings = [{}];
  }
  const highPriority = (encoding: RTCRtpEncodingParameters) => {
    // @ts-ignore
    encoding.networkPriority = 'high';
    // @ts-ignore
    encoding.priority = 'high';
  };
  if (simulcast) {
    const layers = simulcastLayers(fps);
    params.encodings.forEach((encoding) => {
      const layer = layers.find((l) => l.rid === encoding.rid);
      if (!layer) return;
      encoding.maxBitrate = layer.maxBitrate;
      encoding.maxFramerate = layer.maxFramerate;
      encoding.scaleResolutionDownBy = layer.scaleResolutionDownBy;
      highPriority(encoding);
    });
  } else {
    const encoding = params.encodings[0];
    encoding.maxBitrate = fps === 60 ? 6_000_000 : 4_000_000;
    encoding.maxFramerate = fps;
    encoding.scaleResolutionDownBy = 1.0;
    highPriority(encoding);
  }
  // @ts-ignore
  params.degradationPreference = 'maintain-resolution';
  return params;
}

/**
 * Adiciona o vídeo do professor em 3 camadas (059/RF-5910). Se o navegador recusar as camadas ou ficar com menos de
 * 3, a publicação segue numa camada só, como antes. Devolve se o vídeo ficou em simulcast.
 */
export function addPublisherVideo(
  pc: RTCPeerConnection,
  track: MediaStreamTrack,
  stream: MediaStream,
  fps: 30 | 60
): boolean {
  if (typeof pc.addTransceiver === 'function') {
    try {
      const transceiver = pc.addTransceiver(track, {
        direction: 'sendonly',
        streams: [stream],
        sendEncodings: simulcastLayers(fps).map((layer) => ({ ...layer })),
      });
      const count = transceiver.sender.getParameters().encodings?.length ?? 0;
      if (count >= 3) {
        console.info('[WebRTC Publisher] vídeo em 3 camadas (q, h, f)');
        return true;
      }
      console.info(`[WebRTC Publisher] o navegador aceitou ${count} camada(s); publicando em uma camada`);
      return false;
    } catch (e) {
      console.warn('[WebRTC Publisher] simulcast recusado pelo navegador; publicando em uma camada:', e);
    }
  }
  pc.addTrack(track, stream);
  return false;
}

/**
 * Injeta diretivas no SDP para cravar a taxa de transmissão em alta qualidade (1080p @ 4 Mbps para 30fps ou 6 Mbps para 60fps)
 * Força o motor Chromium WebRTC a iniciar imediatamente no bitrate pretendido via x-google-start-bitrate e max-fr.
 * Em simulcast (059/C-5901), os limites de cada camada ficam nas encodings: o SDP leva só a taxa inicial da camada f,
 * sem mínimo, máximo nem max-fr, e as linhas b=AS/b=TIAS somam as camadas.
 */
export function enforceHighBitrateSDP(
  sdp: string,
  bitrateKbps: number = 4000,
  maxFramerate: number = 30,
  simulcast: boolean = false
): string {
  // Headroom controlado para burst sem sobrecarregar buffers intermediários de rede/Wi-Fi
  const burstBitrateKbps = maxFramerate === 60 ? 7500 : 5500;
  const minBitrateKbps = maxFramerate === 60 ? 4500 : 3200;
  const totalKbps = simulcast
    ? simulcastLayers(maxFramerate === 60 ? 60 : 30).reduce((sum, layer) => sum + layer.maxBitrate / 1000, 0)
    : bitrateKbps;
  let result = sdp.replace(/m=video ([^\r\n]+)\r\n/g, (match) => {
    return `${match}b=AS:${totalKbps}\r\nb=TIAS:${totalKbps * 1000}\r\n`;
  });

  const rtpmapRegex = /a=rtpmap:(\d+) (VP8|H264|VP9)\/90000/g;
  let match: RegExpExecArray | null;
  while ((match = rtpmapRegex.exec(result)) !== null) {
    const pt = match[1];
    const codec = match[2];
    const fmtpRegex = new RegExp(`a=fmtp:${escapeRegExp(pt)} (.*)\r\n`);
    const params = simulcast
      ? `x-google-start-bitrate=${bitrateKbps}`
      : `x-google-min-bitrate=${minBitrateKbps};x-google-start-bitrate=${bitrateKbps};x-google-max-bitrate=${burstBitrateKbps};max-fr=${maxFramerate}`;
    if (fmtpRegex.test(result)) {
      result = result.replace(fmtpRegex, `a=fmtp:${pt} $1;${params}\r\n`);
    } else {
      result = result.replace(
        `a=rtpmap:${pt} ${codec}/90000\r\n`,
        `a=rtpmap:${pt} ${codec}/90000\r\na=fmtp:${pt} ${params}\r\n`
      );
    }
  }

  // Otimiza o codec Opus para áudio de voz anti-microfonia:
  // usedtx=1: Desativa transmissão contínua em momentos de silêncio (quebra o loop de microfonia durante pausas)
  // stereo=0 / sprop-stereo=0: Força saída mono para eliminar defasagem estéreo
  const opusRegex = /a=rtpmap:(\d+) opus\/48000\/2/i;
  const opusMatch = opusRegex.exec(result);
  if (opusMatch) {
    const pt = opusMatch[1];
    const fmtpRegex = new RegExp(`a=fmtp:${escapeRegExp(pt)} (.*)\r\n`);
    if (fmtpRegex.test(result)) {
      result = result.replace(fmtpRegex, (_m, existing) => {
        let updated = existing;
        if (!updated.includes('usedtx')) updated += ';usedtx=1';
        if (!updated.includes('stereo=')) updated += ';stereo=0;sprop-stereo=0';
        return `a=fmtp:${pt} ${updated}\r\n`;
      });
    } else {
      result = result.replace(
        `a=rtpmap:${pt} opus/48000/2\r\n`,
        `a=rtpmap:${pt} opus/48000/2\r\na=fmtp:${pt} minptime=10;useinbandfec=1;usedtx=1;stereo=0;sprop-stereo=0\r\n`
      );
    }
  }

  return result;
}

export function useWebRTCPublisher({
  roomId,
  stream,
  token,
  wsUrl,
  targetFps = 30,
}: UseWebRTCPublisherProps) {
  const [isPublishing, setIsPublishing] = useState<boolean>(false);
  const [connectionState, setConnectionState] = useState<
    'idle' | 'connecting' | 'connected' | 'reconnecting' | 'failed' | 'closed'
  >('idle');
  const [error, setError] = useState<string | null>(null);
  const [messages, setMessages] = useState<any[]>([]);
  // O primeiro private-chat-history é o carregamento inicial; os seguintes vêm de reconexões (066/RF-6609).
  const privateHistoryLoadedRef = useRef(false);
  // Moderação pelo painel de diagnóstico (058/RF-5830, RF-5832): chat dos alunos pausado e aviso fixado.
  const [isStudentChatPaused, setIsStudentChatPaused] = useState<boolean>(false);
  const [moderatorNotice, setModeratorNotice] = useState<string>('');
  const [participants, setParticipants] = useState<any[]>([]);
  const [lastHandRaised, setLastHandRaised] = useState<HandToast | null>(null);

  const pcRef = useRef<RTCPeerConnection | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  // Amostras de envio de vídeo no log do app (059/RF-5903).
  const senderStatsTimerRef = useRef<ReturnType<typeof setInterval> | null>(null);
  // Versão mais recente de startPublishing, para a renegociação pedida pelo servidor (059/RF-5905).
  const startPublishingRef = useRef<((directStream?: MediaStream) => Promise<void>) | null>(null);
  // Vídeo em 3 camadas nesta publicação, e camada h desligada pelo fallback de CPU (059/RF-5910, C-5902).
  const simulcastRef = useRef<boolean>(false);
  const middleLayerOffRef = useRef<boolean>(false);
  const streamRef = useRef<MediaStream | null>(stream);
  streamRef.current = stream;

  const targetFpsRef = useRef<30 | 60>(targetFps);
  targetFpsRef.current = targetFps;

  const currentBitrateKbps = targetFps === 60 ? 6000 : 4000;
  const currentFramerate = targetFps === 60 ? 60 : 30;

  const stopSenderStats = useCallback(() => {
    if (senderStatsTimerRef.current) {
      clearInterval(senderStatsTimerRef.current);
      senderStatsTimerRef.current = null;
    }
  }, []);

  // Fallback de CPU (059/C-5902): desliga a camada h, sem renegociar, até a próxima publicação.
  const disableMiddleLayer = useCallback(async (pc: RTCPeerConnection) => {
    const videoSender = pc.getSenders().find((s) => s.track && s.track.kind === 'video');
    if (!videoSender) return;
    const params = videoSender.getParameters();
    const middle = params.encodings?.find((encoding) => encoding.rid === 'h');
    if (!middle) return;
    middle.active = false;
    try {
      await videoSender.setParameters(params);
      console.info('[WebRTC Publisher] CPU no limite: camada h desligada até a próxima publicação');
    } catch (e) {
      console.warn('[WebRTC Publisher] Erro ao desligar a camada h:', e);
    }
  }, []);

  const startSenderStats = useCallback(
    (pc: RTCPeerConnection) => {
      stopSenderStats();
      const history: SenderStatsHistory = new Map();
      let cpuStrikes = 0;
      senderStatsTimerRef.current = setInterval(() => {
        if (pcRef.current !== pc || typeof pc.getStats !== 'function') return;
        pc.getStats()
          .then((report) => {
            const stats = collectSenderStats(report as any, history);
            stats.forEach((sample) => console.info(formatSenderStats(sample)));
            if (!simulcastRef.current || middleLayerOffRef.current) return;
            cpuStrikes = nextCpuStrikes(cpuStrikes, stats, targetFpsRef.current, collectSourceFps(report as any));
            if (cpuStrikes >= CPU_FALLBACK_SAMPLES) {
              middleLayerOffRef.current = true;
              void disableMiddleLayer(pc);
            }
          })
          .catch(() => {});
      }, SENDER_STATS_INTERVAL_MS);
    },
    [stopSenderStats, disableMiddleLayer]
  );

  const stopPublishing = useCallback(() => {
    stopSenderStats();
    if (pcRef.current) {
      pcRef.current.close();
      pcRef.current = null;
    }
    if (wsRef.current) {
      wsRef.current.close();
      wsRef.current = null;
    }
    setIsPublishing(false);
    setConnectionState('idle');
  }, [stopSenderStats]);

  const endSession = useCallback(() => {
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      try {
        wsRef.current.send(
          JSON.stringify({
            type: 'end-session',
            payload: {},
          })
        );
      } catch (e) {
        console.warn('Erro ao enviar sinal de end-session:', e);
      }
    }
    setTimeout(() => {
      stopPublishing();
    }, 100);
  }, [stopPublishing]);

  const startPublishing = useCallback(async (directStream?: MediaStream) => {
    if (!token) {
      setError('Token de autenticação não encontrado.');
      return;
    }
    const activeStream = directStream || streamRef.current;
    if (!activeStream) {
      setError('Nenhum stream de vídeo/áudio ativo para publicação.');
      return;
    }
    streamRef.current = activeStream;

    stopPublishing();
    setConnectionState('connecting');
    setError(null);

    try {
      const finalWsUrl = wsUrl || `ws://localhost:8080/ws/rooms/${roomId}/signal`;
      const ws = new WebSocket(`${finalWsUrl}?token=${token}`);
      wsRef.current = ws;

      const pc = new RTCPeerConnection({
        iceServers: [],
      });
      pcRef.current = pc;

      const applyVideoSenderParameters = async (overrideFps?: number) => {
        if (!pcRef.current) return;
        const videoSender = pcRef.current.getSenders().find((s) => s.track && s.track.kind === 'video');
        if (videoSender) {
          const fps = (overrideFps || targetFpsRef.current) === 60 ? 60 : 30;
          const params = buildVideoSenderParameters(videoSender.getParameters(), fps, simulcastRef.current);
          try {
            await videoSender.setParameters(params);
            console.log(
              simulcastRef.current
                ? `[WebRTC Publisher] 3 camadas para ${fps}fps aplicadas ao videoSender.`
                : `[WebRTC Publisher] 1080p@${fps}fps ${(fps === 60 ? 6 : 4)}Mbps balanced aplicado ao videoSender.`
            );
          } catch (e) {
            console.warn('[WebRTC Publisher] Erro ao aplicar parâmetros no RTCRtpSender:', e);
          }
        }
      };

      // Adiciona tracks de vídeo (em 3 camadas, quando o navegador aceita) e áudio do stream ativo
      simulcastRef.current = false;
      middleLayerOffRef.current = false;
      activeStream.getTracks().forEach((track) => {
        if (track.kind === 'video') {
          // @ts-ignore
          track.contentHint = 'motion';
          simulcastRef.current = addPublisherVideo(pc, track, activeStream, targetFpsRef.current === 60 ? 60 : 30);
          return;
        }
        pc.addTrack(track, activeStream);
      });

      await applyVideoSenderParameters();

      pc.onicecandidate = (event) => {
        if (event.candidate && ws.readyState === WebSocket.OPEN) {
          ws.send(
            JSON.stringify({
              type: 'ice-candidate',
              payload: { candidate: JSON.stringify(event.candidate) },
            })
          );
        }
      };

      pc.oniceconnectionstatechange = () => {
        // Vai para o log do app, que o painel de diagnóstico mostra (058/RF-5835).
        console.info(`[WebRTC Publisher] conexão ICE: ${pc.iceConnectionState}`);
        if (pc.iceConnectionState === 'connected' || pc.iceConnectionState === 'completed') {
          setConnectionState('connected');
          setIsPublishing(true);
          if (!senderStatsTimerRef.current) startSenderStats(pc);
        } else if (pc.iceConnectionState === 'disconnected' || pc.iceConnectionState === 'failed') {
          setConnectionState('reconnecting');
          try {
            pc.restartIce();
          } catch (e) {
            console.warn('Falha ao acionar ICE restart:', e);
          }
        } else if (pc.iceConnectionState === 'closed') {
          stopSenderStats();
          setConnectionState('closed');
          setIsPublishing(false);
        }
      };

      ws.onopen = () => {
        console.info('[WebRTC Publisher] sinalização conectada');
        // Envia requisição para publicar na sala
        ws.send(
          JSON.stringify({
            type: 'publish-request',
            payload: {},
          })
        );
      };

      ws.onmessage = async (evt) => {
        try {
          const msg = JSON.parse(evt.data);

          if (msg.type === 'publish-approved') {
            // Cria a oferta SDP após aprovação do hub com diretivas estritas de alta taxa
            const offer = await pc.createOffer();
            const sdp = offer.sdp
              ? enforceHighBitrateSDP(offer.sdp, currentBitrateKbps, currentFramerate, simulcastRef.current)
              : offer.sdp;
            const modifiedOffer = new RTCSessionDescription({
              type: 'offer',
              sdp: sdp || offer.sdp,
            });
            await pc.setLocalDescription(modifiedOffer);
            await applyVideoSenderParameters();

            if (ws.readyState === WebSocket.OPEN) {
              ws.send(
                JSON.stringify({
                  type: 'offer',
                  payload: { sdp: modifiedOffer.sdp },
                })
              );
            }
          } else if (msg.type === 'answer') {
            if (msg.payload && msg.payload.sdp) {
              const answerSdp = enforceHighBitrateSDP(
                msg.payload.sdp,
                currentBitrateKbps,
                currentFramerate,
                simulcastRef.current
              );
              await pc.setRemoteDescription({
                type: 'answer',
                sdp: answerSdp,
              });
              await applyVideoSenderParameters();
            }
          } else if (msg.type === 'publisher-renegotiate') {
            // O vídeo não chegou à SFU: refaz a publicação com a mesma captura (059/RF-5905).
            const attempt = msg.payload?.attempt ?? '?';
            console.info(`[WebRTC Publisher] renegociação pedida pelo servidor: vídeo não chegou (tentativa ${attempt})`);
            const current = streamRef.current;
            if (current && startPublishingRef.current) {
              void startPublishingRef.current(current);
            }
          } else if (msg.type === 'ice-candidate') {
            if (msg.payload && msg.payload.candidate) {
              try {
                const candidateInit = JSON.parse(msg.payload.candidate);
                await pc.addIceCandidate(candidateInit);
              } catch {
                await pc.addIceCandidate({ candidate: msg.payload.candidate });
              }
            }
          } else if (msg.type === 'ice-servers') {
            // Atualiza servidores ICE dinâmicos (TURN/STUN) se recebidos
            if (msg.payload && msg.payload.ice_servers) {
              pc.setConfiguration({ iceServers: msg.payload.ice_servers });
            }
          } else if (msg.type === 'chat-message') {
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
          } else if (msg.type === 'chat-paused') {
            setIsStudentChatPaused(!!msg.payload?.paused);
          } else if (msg.type === 'moderator-notice') {
            setModeratorNotice(typeof msg.payload?.text === 'string' ? msg.payload.text : '');
          } else if (msg.type === 'participants-update') {
            if (msg.payload && Array.isArray(msg.payload.participants)) {
              setParticipants(msg.payload.participants);
              // 031, RF-3105: o aluno do aviso saiu ou está de mão abaixada.
              setLastHandRaised((prev) => clearHandToastOnParticipants(prev, msg.payload.participants));
            }
          } else if (msg.type === 'hand-updated') {
            const update = msg.payload;
            if (update && update.participant_id) {
              setParticipants((prev) =>
                prev.map((p) =>
                  p.participant_id === update.participant_id
                    ? {
                        ...p,
                        hand_raised: update.raised,
                        hand_raised_at: update.raised_at || (update.raised ? new Date().toISOString() : undefined),
                      }
                    : p
                )
              );
              if (update.raised) {
                setLastHandRaised({
                  participant_id: update.participant_id,
                  name: update.name || 'Aluno',
                  student_id: update.student_id,
                  timestamp: Date.now(),
                });
              } else {
                // 031, RF-3103: mão abaixada pelo aluno ou pelo professor (confirmada pelo servidor).
                setLastHandRaised((prev) => clearHandToastOnLower(prev, update.participant_id));
              }
            }
          } else if (msg.type === 'error') {
            setError(msg.payload.message || 'Erro de sinalização.');
          }
        } catch (err: any) {
          console.error('Erro ao processar mensagem de sinalização:', err);
        }
      };

      ws.onerror = (evt) => {
        console.error('Erro no WebSocket de sinalização:', evt);
        setError('Falha de conexão com o servidor de sinalização.');
        setConnectionState('failed');
      };

      ws.onclose = (evt) => {
        console.info(`[WebRTC Publisher] sinalização encerrada (código ${evt?.code ?? '?'})`);
        if (connectionState !== 'closed') {
          setConnectionState('closed');
          setIsPublishing(false);
        }
      };
    } catch (err: any) {
      console.error('Erro ao iniciar publicação WebRTC:', err);
      setError(err.message || 'Falha ao iniciar publicação');
      setConnectionState('failed');
    }
  }, [token, roomId, wsUrl, connectionState, stopPublishing, startSenderStats, stopSenderStats]);
  startPublishingRef.current = startPublishing;

  const changeStream = useCallback(async (newStream: MediaStream): Promise<boolean> => {
    streamRef.current = newStream;
    if (!pcRef.current) return false;

    const senders = pcRef.current.getSenders();
    const newVideoTrack = newStream.getVideoTracks()[0];
    const newAudioTrack = newStream.getAudioTracks()[0];
    let videoReplaced = false;

    if (newVideoTrack) {
      // @ts-ignore
      newVideoTrack.contentHint = 'detail';
      const videoSender = senders.find(
        (s) => (s.track && s.track.kind === 'video') ||
               (!s.track && pcRef.current?.getTransceivers().find((t) => t.sender === s)?.receiver.track?.kind === 'video')
      ) || senders[0];

      if (videoSender) {
        try {
          const oldTrack = videoSender.track;
          await videoSender.replaceTrack(newVideoTrack);
          if (oldTrack && oldTrack !== newVideoTrack) {
            oldTrack.stop();
          }

          const fps = targetFpsRef.current === 60 ? 60 : 30;
          const params = buildVideoSenderParameters(videoSender.getParameters(), fps, simulcastRef.current);
          await videoSender.setParameters(params).catch(() => {});
          videoReplaced = true;
          console.log(
            `[WebRTC Publisher] Track de vídeo substituído com sucesso via changeStream (${simulcastRef.current ? '3 camadas' : '1080p'}@${fps}fps).`
          );

          // Solicita Keyframe imediato ao SFU para propagação instantânea aos alunos sem F5
          const requestKeyFrame = () => {
            if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
              wsRef.current.send(JSON.stringify({ type: 'request-keyframe', payload: {} }));
            }
          };
          requestKeyFrame();
          setTimeout(requestKeyFrame, 150);
          setTimeout(requestKeyFrame, 400);
        } catch (err) {
          console.warn('[WebRTC Publisher] Falha no replaceTrack de vídeo:', err);
        }
      }
    }

    if (newAudioTrack) {
      const audioSender = senders.find(
        (s) => (s.track && s.track.kind === 'audio') ||
               (!s.track && pcRef.current?.getTransceivers().find((t) => t.sender === s)?.receiver.track?.kind === 'audio')
      );
      if (audioSender) {
        const oldAudio = audioSender.track;
        await audioSender.replaceTrack(newAudioTrack).then(() => {
          if (oldAudio && oldAudio !== newAudioTrack) {
            oldAudio.stop();
          }
        }).catch((err) => {
          console.warn('[WebRTC Publisher] Falha no replaceTrack de áudio:', err);
        });
      }
    }

    return videoReplaced;
  }, []);

  // Atualização dinâmica de tracks ao alterar fonte (RN-12, RN-20)
  useEffect(() => {
    if (!pcRef.current || !stream) return;

    const senders = pcRef.current.getSenders();
    const newVideoTrack = stream.getVideoTracks()[0];
    const videoSender = senders.find((s) => s.track && s.track.kind === 'video');

    if (videoSender && newVideoTrack && videoSender.track !== newVideoTrack) {
      // @ts-ignore
      newVideoTrack.contentHint = 'detail';
      videoSender
        .replaceTrack(newVideoTrack)
        .then(async () => {
          const fps = targetFpsRef.current === 60 ? 60 : 30;
          const params = buildVideoSenderParameters(videoSender.getParameters(), fps, simulcastRef.current);
          await videoSender.setParameters(params).catch(() => {});
        })
        .catch((err) => {
          console.warn('Erro ao substituir track de vídeo dinamicamente:', err);
        });
    }

    const newAudioTrack = stream.getAudioTracks()[0];
    const audioSender = senders.find((s) => s.track && s.track.kind === 'audio');
    if (audioSender && newAudioTrack && audioSender.track !== newAudioTrack) {
      audioSender.replaceTrack(newAudioTrack).catch((err) => {
        console.warn('Erro ao substituir track de áudio dinamicamente:', err);
      });
    }
  }, [stream]);

  // Atualização dinâmica de bitrate e framerate caso o targetFps mude durante a sessão
  useEffect(() => {
    if (!pcRef.current) return;
    const videoSender = pcRef.current.getSenders().find((s) => s.track && s.track.kind === 'video');
    if (videoSender) {
      const params = buildVideoSenderParameters(videoSender.getParameters(), targetFps, simulcastRef.current);
      videoSender.setParameters(params).catch((err) => {
        console.warn('[WebRTC Publisher] Erro ao atualizar parâmetros de vídeo para targetFps:', err);
      });
    }
  }, [targetFps]);

  useEffect(() => {
    return () => {
      stopPublishing();
    };
  }, [stopPublishing]);

  const sendChatMessage = useCallback((content: string, isPrivate: boolean = false, targetId?: string) => {
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      wsRef.current.send(
        JSON.stringify({
          type: 'chat-message',
          payload: { content, is_private: isPrivate, target_id: targetId },
        })
      );
    }
  }, []);

  const pinChatMessage = useCallback(
    (messageId: string, pinned: boolean, isPrivate: boolean = false, targetId?: string) => {
      if (!messageId) return;
      setMessages((prev) => {
        if (pinned) {
          const currentPinnedCount = prev.filter((m) => {
            if (!m.pinned) return false;
            if ((m.message_id || m.id) === messageId) return false;
            if (!isPrivate) return m.is_private !== true;
            return (
              m.is_private === true &&
              (!targetId || m.participant_id === targetId || m.target_id === targetId)
            );
          }).length;
          if (currentPinnedCount >= 3) {
            return prev;
          }
        }
        return prev.map((m) =>
          (m.message_id || m.id) === messageId ? { ...m, pinned } : m
        );
      });

      if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
        wsRef.current.send(
          JSON.stringify({
            type: 'pin-message',
            payload: {
              message_id: messageId,
              pinned,
              is_private: isPrivate,
              target_id: targetId,
            },
          })
        );
      }
    },
    []
  );

  const sendStreamPause = useCallback((paused: boolean) => {
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      wsRef.current.send(
        JSON.stringify({
          type: 'stream-pause',
          payload: { paused },
        })
      );
    }
  }, []);

  const lowerStudentHand = useCallback((participantId: string) => {
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      try {
        wsRef.current.send(
          JSON.stringify({
            type: 'lower-hand',
            payload: { participant_id: participantId },
          })
        );
        setParticipants((prev) =>
          prev.map((p) =>
            p.participant_id === participantId ? { ...p, hand_raised: false } : p
          )
        );
        // 031, RF-3104: o professor abaixou a mão do aluno do aviso.
        setLastHandRaised((prev) => clearHandToastOnLower(prev, participantId));
      } catch (err) {
        console.warn('Erro ao enviar sinal de lower-hand:', err);
      }
    }
  }, []);

  const dismissHandToast = useCallback(() => {
    setLastHandRaised(null);
  }, []);

  return {
    isPublishing,
    connectionState,
    error,
    messages,
    isStudentChatPaused,
    moderatorNotice,
    participants,
    lastHandRaised,
    dismissHandToast,
    lowerStudentHand,
    sendChatMessage,
    pinChatMessage,
    sendStreamPause,
    startPublishing,
    changeStream,
    stopPublishing,
    endSession,
  };
}
