import React, { useEffect, useState } from 'react';
import { Button } from '@mlab/ui';
import { Credentials } from './Credentials';
import type { Session } from './api';

/** Avisa a partir de 5 min; fechado o aviso, ele volta com 1 min (RF-5834). */
export const WARN_AT_MS = 5 * 60 * 1000;
export const SNOOZE_TO_MS = 60 * 1000;

export function formatRemaining(ms: number): string {
  const total = Math.max(0, Math.ceil(ms / 1000));
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${m}:${String(s).padStart(2, '0')}`;
}

/** Tempo restante da sessão, atualizado a cada segundo. */
export function useRemaining(expiresAt: string): number {
  const end = new Date(expiresAt).getTime();
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);
  return end - now;
}

/**
 * Cabeçalho da sessão: tempo restante, "Renovar sessão" e o alerta perto do fim, com o formulário de nome, senha e
 * PIN ali mesmo. Renovar troca só o JWT; a tela continua como estava (RF-5834).
 */
export const SessionBar: React.FC<{
  session: Session;
  onRenew: (s: Session) => void;
  onExpired: () => void;
  onLogout: () => void;
}> = ({ session, onRenew, onExpired, onLogout }) => {
  const remaining = useRemaining(session.expiresAt);
  const [renewing, setRenewing] = useState(false);
  const [snoozedUntil, setSnoozedUntil] = useState<number | null>(null);

  useEffect(() => {
    if (remaining <= 0) onExpired();
  }, [remaining, onExpired]);

  // Sessão nova: zera o adiamento do aviso.
  useEffect(() => {
    setSnoozedUntil(null);
    setRenewing(false);
  }, [session.token]);

  const nearEnd = remaining <= WARN_AT_MS;
  const snoozed = snoozedUntil !== null && remaining > snoozedUntil;
  const showAlert = renewing || (nearEnd && !snoozed);

  const renewed = (s: Session) => {
    setRenewing(false);
    onRenew(s);
  };

  return (
    <>
      <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
        <span
          data-testid="session-remaining"
          style={{ fontVariantNumeric: 'tabular-nums', color: nearEnd ? 'var(--attention)' : 'var(--text-2)' }}
          aria-label={`Sessão termina em ${formatRemaining(remaining)}`}
        >
          Sessão: {formatRemaining(remaining)}
        </span>
        <Button size="sm" variant="secondary" onClick={() => setRenewing(true)}>
          Renovar sessão
        </Button>
        <Button size="sm" variant="ghost" onClick={onLogout}>
          Sair
        </Button>
      </div>
      {showAlert && (
        <div
          role="alertdialog"
          aria-label="Renovar sessão"
          data-testid="renew-alert"
          style={{
            position: 'fixed',
            right: 16,
            bottom: 16,
            width: 'min(360px, calc(100vw - 32px))',
            padding: 16,
            borderRadius: 12,
            background: 'var(--surface-float, var(--surface-1))',
            border: '1px solid var(--attention)',
            boxShadow: 'var(--shadow-float)',
            zIndex: 50,
            display: 'grid',
            gap: 10,
          }}
        >
          <strong>
            {nearEnd
              ? `Sua sessão termina em ${formatRemaining(remaining)}. Informe suas credenciais para continuar.`
              : 'Informe suas credenciais para renovar a sessão.'}
          </strong>
          <Credentials key={session.token} onSession={renewed} submitLabel="Continuar" compact />
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              setRenewing(false);
              setSnoozedUntil(SNOOZE_TO_MS);
            }}
          >
            Agora não
          </Button>
        </div>
      )}
    </>
  );
};
