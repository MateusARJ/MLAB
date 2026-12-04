import React from 'react';
import { Button } from '@mlab/ui';
import type { Session } from './api';

/** Painel (preenchido na T5815). */
export const Dashboard: React.FC<{ session: Session; onRenew: (s: Session) => void; onExpired: () => void }> = ({ onExpired }) => (
  <main style={{ padding: 24 }}>
    <h1 style={{ fontSize: 'var(--fs-title)' }}>Painel</h1>
    <Button variant="ghost" onClick={onExpired}>
      Sair
    </Button>
  </main>
);
