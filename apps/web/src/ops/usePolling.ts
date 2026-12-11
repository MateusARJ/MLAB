import { useEffect, useRef } from 'react';

/** Intervalo de atualização do painel (RF-5819). */
export const POLL_MS = 2000;

/**
 * Chama `fn` agora e a cada `ms` enquanto a aba estiver visível; ao voltar a ficar visível, chama de novo na hora.
 * Uma chamada só começa depois da anterior terminar.
 */
export function usePolling(fn: () => Promise<void> | void, ms: number, deps: unknown[]): void {
  const fnRef = useRef(fn);
  fnRef.current = fn;

  useEffect(() => {
    let running = false;
    let cancelled = false;
    const tick = async () => {
      if (running || cancelled || document.visibilityState === 'hidden') return;
      running = true;
      try {
        await fnRef.current();
      } finally {
        running = false;
      }
    };
    void tick();
    const id = setInterval(tick, ms);
    const onVisible = () => {
      if (document.visibilityState === 'visible') void tick();
    };
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      cancelled = true;
      clearInterval(id);
      document.removeEventListener('visibilitychange', onVisible);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ms, ...deps]);
}
