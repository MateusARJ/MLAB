import React, { useCallback, useState } from 'react';
import { Credentials } from './Credentials';
import { Setup } from './Setup';
import { Dashboard } from './Dashboard';
import { currentBase, type Session } from './api';

const centered: React.CSSProperties = {
  minHeight: '100vh',
  display: 'grid',
  placeItems: 'center',
  padding: 24,
  background: 'var(--bg)',
  color: 'var(--text-1)',
};

const card: React.CSSProperties = {
  width: 'min(380px, 100%)',
  padding: 24,
  borderRadius: 'var(--r-panel, 12px)',
  background: 'var(--surface-1)',
  border: '1px solid var(--border-subtle)',
};

/** Raiz do painel: cadastro (pelo token do app do professor) ou entrada e painel. O JWT fica só na memória da aba. */
export const OpsApp: React.FC = () => {
  const { mode } = currentBase();
  const [session, setSession] = useState<Session | null>(null);
  const endSession = useCallback(() => setSession(null), []);

  if (mode === 'setup') {
    return (
      <main style={centered}>
        <div style={card}>
          <Setup />
        </div>
      </main>
    );
  }

  if (!session) {
    return (
      <main style={centered}>
        <div style={card}>
          <h1 style={{ fontSize: 'var(--fs-title)', marginBottom: 16 }}>Acesso</h1>
          <Credentials onSession={setSession} />
        </div>
      </main>
    );
  }

  return <Dashboard session={session} onRenew={setSession} onExpired={endSession} />;
};
