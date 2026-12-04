import React, { useCallback, useState } from 'react';
import type { OpsRoom } from '@mlab/types';
import { Alert } from '@mlab/ui';
import { OpsApiError, opsApi, type Session } from './api';
import { LogPanel } from './LogPanel';
import { RoomView } from './RoomView';
import { SessionBar } from './SessionBar';
import { POLL_MS, usePolling } from './usePolling';

/** Painel: salas ativas, a sala escolhida e o log, com a sessão no cabeçalho (RF-5813 a RF-5819, RF-5834). */
export const Dashboard: React.FC<{ session: Session; onRenew: (s: Session) => void; onExpired: () => void }> = ({
  session,
  onRenew,
  onExpired,
}) => {
  const [rooms, setRooms] = useState<OpsRoom[]>([]);
  const [roomId, setRoomId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const onError = useCallback(
    (err: unknown) => {
      if (err instanceof OpsApiError && err.session) {
        onExpired();
        return;
      }
      setError(err instanceof Error ? err.message : 'Não foi possível concluir a ação.');
    },
    [onExpired]
  );

  usePolling(
    async () => {
      try {
        const res = await opsApi.rooms(session.token);
        setRooms(res.rooms);
        setRoomId((cur) => (cur && res.rooms.some((r) => r.room_id === cur) ? cur : res.rooms[0]?.room_id ?? null));
      } catch (err) {
        onError(err);
      }
    },
    POLL_MS,
    [session.token]
  );

  return (
    <div style={{ minHeight: '100vh', background: 'var(--bg)', color: 'var(--text-1)' }}>
      <header
        style={{
          display: 'flex',
          flexWrap: 'wrap',
          gap: 12,
          alignItems: 'center',
          justifyContent: 'space-between',
          padding: '12px 20px',
          borderBottom: '1px solid var(--border-subtle)',
          background: 'var(--surface-1)',
        }}
      >
        <h1 style={{ fontSize: 'var(--fs-lead)' }}>Diagnóstico</h1>
        <SessionBar session={session} onRenew={onRenew} onExpired={onExpired} onLogout={onExpired} />
      </header>

      <main style={{ display: 'grid', gridTemplateColumns: 'minmax(200px, 260px) 1fr', gap: 20, padding: 20, alignItems: 'start' }}>
        <nav aria-label="Salas ativas" style={{ display: 'grid', gap: 6 }}>
          <strong style={{ fontSize: 13, color: 'var(--text-3)' }}>Salas ativas ({rooms.length})</strong>
          {rooms.length === 0 && <span style={{ color: 'var(--text-3)', fontSize: 13 }}>Nenhuma sala aberta.</span>}
          {rooms.map((r) => (
            <button
              key={r.room_id}
              type="button"
              onClick={() => setRoomId(r.room_id)}
              aria-current={r.room_id === roomId ? 'true' : undefined}
              style={{
                textAlign: 'left',
                padding: 10,
                borderRadius: 8,
                border: `1px solid ${r.room_id === roomId ? 'var(--accent)' : 'var(--border-subtle)'}`,
                background: r.room_id === roomId ? 'var(--accent-soft)' : 'var(--surface-1)',
                color: 'var(--text-1)',
                cursor: 'pointer',
              }}
            >
              <div style={{ fontWeight: 600 }}>{r.title || 'Sala sem título'}</div>
              <div style={{ fontSize: 12, color: 'var(--text-3)' }}>
                {r.professor_name} · {r.students_connected} aluno(s) · {r.status}
                {r.locked && ' · trancada'}
                {r.chat_paused && ' · chat pausado'}
              </div>
            </button>
          ))}
        </nav>

        <div style={{ display: 'grid', gap: 20, minWidth: 0 }}>
          {error && <Alert variant="error" message={error} onClose={() => setError(null)} />}
          {roomId ? (
            <RoomView key={roomId} token={session.token} roomId={roomId} onError={onError} />
          ) : (
            <p style={{ color: 'var(--text-3)' }}>Abra uma sala no app do professor para acompanhá-la aqui.</p>
          )}
          <LogPanel token={session.token} onError={onError} />
        </div>
      </main>
    </div>
  );
};
