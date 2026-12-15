import React, { useMemo, useState } from 'react';
import type { OpsAuditEvent, OpsParticipant, OpsRoomDetail } from '@mlab/types';
import { Button } from '@mlab/ui';
import { decodeChatEntities } from '@mlab/ui';
import { downloadFile, opsApi } from './api';
import { POLL_MS, usePolling } from './usePolling';

type Tab = 'participants' | 'chat' | 'students' | 'audit';

const MUTE_OPTIONS: { minutes: number; label: string }[] = [
  { minutes: 5, label: '5 min' },
  { minutes: 15, label: '15 min' },
  { minutes: 60, label: '60 min' },
  { minutes: 0, label: 'Até o fim da aula' },
];

/** Rótulos dos eventos da auditoria. */
export const EVENT_LABELS: Record<string, string> = {
  join: 'entrou pelo link',
  connect: 'conectou',
  disconnect: 'saiu',
  refused: 'entrada recusada',
  kick: 'removido pelo moderador',
  ban: 'banido pelo moderador',
  unban: 'banimento desfeito',
  mute: 'silenciado pelo moderador',
  unmute: 'silêncio desfeito',
  delete: 'mensagem apagada',
  lock: 'sala trancada',
  unlock: 'sala destrancada',
  pause: 'chat pausado',
  resume: 'chat retomado',
  notice: 'aviso',
};

const STUDENT_KINDS = new Set(['join', 'connect', 'disconnect', 'refused', 'kick', 'ban', 'unban', 'mute', 'unmute', 'delete']);

/**
 * Chave do aluno no log: a matrícula em maiúsculas ou, para quem entrou sem matrícula, o nome normalizado (ADR 0016,
 * 062/RF-6210). Vazia quando não há nenhum dos dois.
 */
export function studentKey(e: Pick<OpsAuditEvent, 'student_id' | 'name'>): string {
  const sid = (e.student_id || '').trim().toUpperCase();
  if (sid) return sid;
  const name = (e.name || '').trim().toLowerCase();
  return name ? `nome:${name}` : '';
}

/** Eventos de cada aluno e as ações do painel sobre ele, por aluno (matrícula ou nome) e hora (RF-5841, 062/RF-6210). */
export function studentLog(events: OpsAuditEvent[]): OpsAuditEvent[] {
  return events
    .filter((e) => studentKey(e) && STUDENT_KINDS.has(e.kind) && (e.actor === 'aluno' || e.actor === 'ops'))
    .map((e) => ({ ...e, student_id: (e.student_id || '').trim().toUpperCase() }))
    .sort((a, b) => {
      const ka = studentKey(a);
      const kb = studentKey(b);
      return ka < kb ? -1 : ka > kb ? 1 : a.at < b.at ? -1 : a.at > b.at ? 1 : 0;
    });
}

function timeOf(iso: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleTimeString('pt-BR');
}

function since(iso: string, now: number): string {
  const d = new Date(iso).getTime();
  if (!d) return '';
  const min = Math.max(0, Math.floor((now - d) / 60000));
  return min < 60 ? `${min} min` : `${Math.floor(min / 60)} h ${min % 60} min`;
}

const cell: React.CSSProperties = { padding: '6px 8px', borderBottom: '1px solid var(--border-subtle)', verticalAlign: 'top', textAlign: 'left' };
const muted: React.CSSProperties = { color: 'var(--text-3)', fontSize: 12 };

/** Motivos da última troca de camada do aluno (059/RF-5914), em português. */
const LAYER_REASON: Record<string, string> = {
  bandwidth: 'banda',
  loss: 'perda',
  decode: 'decodificação',
  freeze: 'congelamento',
  stable: 'estável',
  unavailable: 'camada indisponível',
};

/** Camada de vídeo entregue ao aluno e o motivo da última troca, como "camada h (perda)". */
export function layerLabel(layer: string | undefined, reason: string | undefined): string {
  if (!layer) return 'sem vídeo';
  const why = reason ? LAYER_REASON[reason] ?? reason : '';
  return why ? `camada ${layer} (${why})` : `camada ${layer}`;
}

export const RoomView: React.FC<{ token: string; roomId: string; onError: (err: unknown) => void }> = ({ token, roomId, onError }) => {
  const [detail, setDetail] = useState<OpsRoomDetail | null>(null);
  const [events, setEvents] = useState<OpsAuditEvent[]>([]);
  const [tab, setTab] = useState<Tab>('participants');
  const [notice, setNotice] = useState('');
  const [studentFilter, setStudentFilter] = useState('');
  const [banTarget, setBanTarget] = useState({ student_id: '', ip: '' });
  const [message, setMessage] = useState<string | null>(null);

  const refresh = async () => {
    try {
      const [d, a] = await Promise.all([opsApi.room(token, roomId), opsApi.audit(token, roomId)]);
      setDetail(d);
      setEvents(a.events);
    } catch (err) {
      onError(err);
    }
  };
  usePolling(refresh, POLL_MS, [token, roomId]);

  const act = async (label: string, fn: () => Promise<void>) => {
    try {
      await fn();
      setMessage(label);
      await refresh();
    } catch (err) {
      onError(err);
    }
  };

  const students = useMemo(() => (detail?.participants ?? []).filter((p) => p.role === 'aluno'), [detail]);
  const ipCount = useMemo(() => {
    const m = new Map<string, number>();
    for (const p of students) if (p.ip) m.set(p.ip, (m.get(p.ip) ?? 0) + 1);
    return m;
  }, [students]);
  const studentEvents = useMemo(() => studentLog(events), [events]);
  const studentKeys = useMemo(() => Array.from(new Set(studentEvents.map((e) => studentKey(e)))), [studentEvents]);

  if (!detail) return <p style={muted}>Carregando sala…</p>;
  const { room } = detail;
  const now = Date.now();

  const kick = (p: OpsParticipant, ban: boolean) => {
    // Sem matrícula, o nome vai sem "()" e o banimento é pelo IP (ADR 0016, 062/RF-6209, RF-6211).
    const who = p.student_id ? `${p.name} (${p.student_id})` : p.name;
    const sameIp = ipCount.get(p.ip) ?? 0;
    const text = ban
      ? p.student_id
        ? `Remover e banir ${who} até o fim da aula?`
        : `Remover e banir ${who} até o fim da aula? Sem matrícula, o banimento é pelo IP ${p.ip}: ${sameIp} aluno(s) conectado(s) usam esse IP e serão removidos.`
      : `Remover ${who} da transmissão? Ele poderá entrar de novo pelo link.`;
    if (!window.confirm(text)) return;
    void act(ban ? 'Aluno removido e banido.' : 'Aluno removido.', () => opsApi.kick(token, roomId, p.participant_id, ban));
  };
  const banIp = (p: OpsParticipant) => {
    const n = ipCount.get(p.ip) ?? 0;
    if (!window.confirm(`Banir o IP ${p.ip}? ${n} aluno(s) conectado(s) usam esse IP e serão removidos.`)) return;
    void act('IP banido.', () => opsApi.ban(token, roomId, { ip: p.ip }));
  };
  const exportFile = (kind: string, format: string) =>
    downloadFile(token, `/api/rooms/${encodeURIComponent(roomId)}/export?kind=${kind}&format=${format}`, `${kind}.${format}`).catch(onError);

  const tabs: { id: Tab; label: string }[] = [
    { id: 'participants', label: `Participantes (${students.length})` },
    { id: 'chat', label: 'Chat' },
    { id: 'students', label: 'Log dos alunos' },
    { id: 'audit', label: 'Auditoria' },
  ];

  return (
    <section style={{ display: 'grid', gap: 12 }} aria-label={`Sala ${room.title || room.room_id}`}>
      <header style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'baseline', justifyContent: 'space-between' }}>
        <div>
          <h2 style={{ fontSize: 'var(--fs-lead)' }}>{room.title || 'Sala sem título'}</h2>
          <span style={muted}>
            {room.professor_name} · {room.status} · criada às {timeOf(room.created_at)}
          </span>
        </div>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
          <Button size="sm" variant={room.locked ? 'primary' : 'secondary'} onClick={() => act(room.locked ? 'Sala destrancada.' : 'Sala trancada.', () => opsApi.lock(token, roomId, !room.locked))}>
            {room.locked ? 'Destrancar entradas' : 'Trancar entradas'}
          </Button>
          <Button size="sm" variant={room.chat_paused ? 'primary' : 'secondary'} onClick={() => act(room.chat_paused ? 'Chat retomado.' : 'Chat pausado.', () => opsApi.chatPause(token, roomId, !room.chat_paused))}>
            {room.chat_paused ? 'Retomar chat' : 'Pausar chat'}
          </Button>
        </div>
      </header>

      {message && (
        <div role="status" style={{ ...muted, color: 'var(--text-2)' }}>
          {message}
        </div>
      )}

      <form
        onSubmit={(e) => {
          e.preventDefault();
          void act('Aviso publicado.', () => opsApi.notice(token, roomId, notice));
        }}
        style={{ display: 'flex', flexWrap: 'wrap', gap: 6, alignItems: 'center' }}
        aria-label="Aviso do moderador"
      >
        <input
          aria-label="Texto do aviso"
          placeholder={room.notice ? `Aviso atual: ${decodeChatEntities(room.notice)}` : 'Aviso fixado no chat de todos'}
          value={notice}
          maxLength={300}
          onChange={(e) => setNotice(e.target.value)}
          style={{ flex: '1 1 240px', padding: '6px 8px', borderRadius: 6, border: '1px solid var(--border-subtle)', background: 'var(--surface-1)', color: 'var(--text-1)' }}
        />
        <Button size="sm" type="submit" disabled={!notice.trim()}>
          Publicar aviso
        </Button>
        {room.notice && (
          <Button size="sm" variant="ghost" type="button" onClick={() => act('Aviso removido.', () => opsApi.notice(token, roomId, ''))}>
            Remover aviso
          </Button>
        )}
      </form>

      <div role="tablist" aria-label="Seções da sala" style={{ display: 'flex', flexWrap: 'wrap', gap: 4 }}>
        {tabs.map((t) => (
          <Button key={t.id} size="sm" role="tab" aria-selected={tab === t.id} variant={tab === t.id ? 'primary' : 'ghost'} onClick={() => setTab(t.id)}>
            {t.label}
          </Button>
        ))}
      </div>

      {tab === 'participants' && (
        <div style={{ overflowX: 'auto' }}>
          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13 }}>
            <thead>
              <tr>
                {['Aluno', 'IP', 'Navegador', 'Conectado', 'Conexão', 'Ações'].map((h) => (
                  <th key={h} style={{ ...cell, ...muted }}>
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {detail.participants.map((p) => (
                <tr key={p.participant_id} data-testid={`participant-${p.participant_id}`}>
                  <td style={cell}>
                    <strong>{p.name}</strong>
                    {p.role !== 'aluno' ? <div style={muted}>professor</div> : p.student_id && <div style={muted}>{p.student_id}</div>}
                    {p.muted && <div style={{ ...muted, color: 'var(--attention)' }}>silenciado{p.muted_until ? ` até ${timeOf(p.muted_until)}` : ' até o fim'}</div>}
                  </td>
                  <td style={cell}>
                    {p.ip}
                    {(ipCount.get(p.ip) ?? 0) > 1 && <div style={muted}>{ipCount.get(p.ip)} alunos neste IP</div>}
                  </td>
                  <td style={cell} title={p.user_agent}>
                    {p.browser}
                    <div style={muted}>{p.os}</div>
                  </td>
                  <td style={cell}>
                    {timeOf(p.connected_at)}
                    <div style={muted}>{since(p.connected_at, now)}</div>
                  </td>
                  <td style={cell}>
                    {p.metrics ? (
                      <>
                        {p.metrics.connection_state}
                        <div style={muted}>
                          RTT {p.metrics.rtt_ms.toFixed(0)} ms · {Math.round(p.metrics.bitrate_kbps)} kbps · perda {(p.metrics.packet_loss * 100).toFixed(1)}% · jitter{' '}
                          {p.metrics.jitter_ms.toFixed(1)} ms
                        </div>
                        <div style={muted}>{layerLabel(p.metrics.layer, p.metrics.layer_reason)}</div>
                      </>
                    ) : (
                      <span style={muted}>—</span>
                    )}
                  </td>
                  <td style={cell}>
                    {p.role === 'aluno' && (
                      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 4 }}>
                        <Button size="sm" variant="secondary" onClick={() => kick(p, false)}>
                          Remover
                        </Button>
                        <Button size="sm" variant="danger-ghost" onClick={() => kick(p, true)}>
                          Remover e banir
                        </Button>
                        {p.ip && (
                          <Button size="sm" variant="danger-ghost" onClick={() => banIp(p)}>
                            Banir IP
                          </Button>
                        )}
                        {p.muted ? (
                          <Button size="sm" variant="ghost" onClick={() => act('Silêncio desfeito.', () => opsApi.unmute(token, roomId, p.participant_id))}>
                            Desfazer silêncio
                          </Button>
                        ) : (
                          <select
                            aria-label={`Silenciar ${p.name}`}
                            value=""
                            onChange={(e) => {
                              const minutes = Number(e.target.value);
                              void act('Aluno silenciado.', () => opsApi.mute(token, roomId, p.participant_id, minutes));
                            }}
                            style={{ padding: '4px 6px', borderRadius: 6, background: 'var(--surface-1)', color: 'var(--text-1)', border: '1px solid var(--border-subtle)' }}
                          >
                            <option value="" disabled>
                              Silenciar…
                            </option>
                            {MUTE_OPTIONS.map((o) => (
                              <option key={o.minutes} value={o.minutes}>
                                {o.label}
                              </option>
                            ))}
                          </select>
                        )}
                      </div>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>

          <div style={{ marginTop: 12, display: 'grid', gap: 6 }}>
            <strong style={{ fontSize: 13 }}>Banimentos</strong>
            {detail.bans.student_ids.length + detail.bans.ips.length === 0 && <span style={muted}>Nenhum.</span>}
            {detail.bans.student_ids.map((sid) => (
              <div key={`sid-${sid}`} style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
                <span>Matrícula {sid}</span>
                <Button size="sm" variant="ghost" onClick={() => act('Banimento desfeito.', () => opsApi.unban(token, roomId, { student_id: sid }))}>
                  Desbanir
                </Button>
              </div>
            ))}
            {detail.bans.ips.map((ip) => (
              <div key={`ip-${ip}`} style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
                <span>IP {ip}</span>
                <Button size="sm" variant="ghost" onClick={() => act('Banimento desfeito.', () => opsApi.unban(token, roomId, { ip }))}>
                  Desbanir
                </Button>
              </div>
            ))}
            <form
              onSubmit={(e) => {
                e.preventDefault();
                const target = { student_id: banTarget.student_id.trim() || undefined, ip: banTarget.ip.trim() || undefined };
                if (!target.student_id && !target.ip) return;
                if (!window.confirm('Banir até o fim da aula? Quem estiver conectado com essa matrícula ou IP será removido.')) return;
                void act('Banimento aplicado.', () => opsApi.ban(token, roomId, target));
                setBanTarget({ student_id: '', ip: '' });
              }}
              style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}
            >
              <input aria-label="Matrícula a banir" placeholder="Matrícula" value={banTarget.student_id} onChange={(e) => setBanTarget({ ...banTarget, student_id: e.target.value })} />
              <input aria-label="IP a banir" placeholder="IP" value={banTarget.ip} onChange={(e) => setBanTarget({ ...banTarget, ip: e.target.value })} />
              <Button size="sm" variant="danger-ghost" type="submit">
                Banir
              </Button>
            </form>
          </div>
        </div>
      )}

      {tab === 'chat' && (
        <ul style={{ listStyle: 'none', display: 'grid', gap: 6, maxHeight: 480, overflow: 'auto' }} aria-label="Chat público">
          {detail.messages.length === 0 && <li style={muted}>Nenhuma mensagem pública.</li>}
          {detail.messages.map((m) => (
            <li key={m.message_id} data-testid={`message-${m.message_id}`} style={{ padding: 8, borderRadius: 8, background: 'var(--surface-2)', display: 'flex', gap: 8, justifyContent: 'space-between' }}>
              <div>
                <div style={muted}>
                  {m.name} {m.student_id && `(${m.student_id})`} · {timeOf(m.sent_at)} {m.pinned && '· fixada'}
                </div>
                {m.deleted ? <em style={muted}>Mensagem apagada pelo moderador da transmissão</em> : <span>{decodeChatEntities(m.content)}</span>}
              </div>
              {!m.deleted && (
                <Button
                  size="sm"
                  variant="danger-ghost"
                  onClick={() => {
                    if (!window.confirm('Apagar esta mensagem para todos?')) return;
                    void act('Mensagem apagada.', () => opsApi.deleteMessage(token, roomId, m.message_id));
                  }}
                >
                  Apagar
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}

      {tab === 'students' && (
        <div style={{ display: 'grid', gap: 8 }}>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, alignItems: 'center' }}>
            <select aria-label="Filtrar aluno" value={studentFilter} onChange={(e) => setStudentFilter(e.target.value)}>
              <option value="">Todos os alunos</option>
              {studentKeys.map((key) => {
                const ev = studentEvents.find((e) => studentKey(e) === key);
                return (
                  <option key={key} value={key}>
                    {ev?.name || ev?.student_id}
                    {ev?.student_id ? ` (${ev.student_id})` : ''}
                  </option>
                );
              })}
            </select>
            <Button size="sm" variant="secondary" onClick={() => exportFile('students', 'csv')}>
              Exportar CSV
            </Button>
            <Button size="sm" variant="ghost" onClick={() => exportFile('students', 'json')}>
              Exportar JSON
            </Button>
          </div>
          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13 }} aria-label="Log dos alunos">
            <tbody>
              {studentEvents
                .filter((e) => !studentFilter || studentKey(e) === studentFilter)
                .map((e, i) => (
                  <tr key={`${e.at}-${i}`}>
                    <td style={cell}>{timeOf(e.at)}</td>
                    <td style={cell}>
                      {e.name} {e.student_id && <span style={muted}>{e.student_id}</span>}
                    </td>
                    <td style={cell}>{EVENT_LABELS[e.kind] ?? e.kind}</td>
                    <td style={cell}>{e.kind === 'join' ? <span style={muted}>{e.detail}</span> : e.detail}</td>
                    <td style={{ ...cell, ...muted }}>{e.ip}</td>
                  </tr>
                ))}
            </tbody>
          </table>
          {studentEvents.length === 0 && <span style={muted}>Nenhum evento de aluno ainda.</span>}
        </div>
      )}

      {tab === 'audit' && (
        <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13 }} aria-label="Auditoria">
          <tbody>
            {[...events].reverse().map((e, i) => (
              <tr key={`${e.at}-${i}`}>
                <td style={cell}>{timeOf(e.at)}</td>
                <td style={cell}>{e.actor}</td>
                <td style={cell}>{EVENT_LABELS[e.kind] ?? e.kind}</td>
                <td style={cell}>
                  {e.name} {e.student_id && <span style={muted}>{e.student_id}</span>}
                </td>
                <td style={cell}>{e.detail}</td>
                <td style={{ ...cell, ...muted }}>{e.ip}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, alignItems: 'center' }} aria-label="Exportar">
        <span style={muted}>Exportar:</span>
        {[
          ['presence', 'Presença'],
          ['chat', 'Chat'],
          ['audit', 'Auditoria'],
          ['students', 'Log dos alunos'],
        ].map(([kind, label]) => (
          <React.Fragment key={kind}>
            <Button size="sm" variant="ghost" onClick={() => exportFile(kind, 'csv')}>
              {label} CSV
            </Button>
            <Button size="sm" variant="ghost" onClick={() => exportFile(kind, 'json')}>
              {label} JSON
            </Button>
          </React.Fragment>
        ))}
      </div>
    </section>
  );
};
