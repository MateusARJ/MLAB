import React, { useMemo, useRef, useState } from 'react';
import type { OpsLogLine } from '@mlab/types';
import { Button } from '@mlab/ui';
import { downloadFile, opsApi } from './api';
import { POLL_MS, usePolling } from './usePolling';

type Source = 'backend' | 'app';

const MAX_LINES = 2000;

/** Log do backend e do app do professor, com filtro e download (RF-5816, RF-5836 a RF-5838). */
export const LogPanel: React.FC<{ token: string; onError: (err: unknown) => void }> = ({ token, onError }) => {
  const [source, setSource] = useState<Source>('backend');
  const [lines, setLines] = useState<OpsLogLine[]>([]);
  const [filter, setFilter] = useState('');
  const lastRef = useRef(0);
  const sourceRef = useRef<Source>(source);
  sourceRef.current = source;

  usePolling(
    async () => {
      try {
        const asked = source;
        const res = await opsApi.logs(token, asked, lastRef.current);
        // A fonte pode ter mudado durante a consulta: descarta a resposta antiga.
        if (asked !== sourceRef.current) return;
        if (res.lines.length) {
          lastRef.current = res.last;
          setLines((prev) => [...prev, ...res.lines].slice(-MAX_LINES));
        }
      } catch (err) {
        onError(err);
      }
    },
    POLL_MS,
    [token, source]
  );

  const changeSource = (s: Source) => {
    if (s === source) return;
    lastRef.current = 0;
    setLines([]);
    setSource(s);
  };

  const shown = useMemo(() => {
    const f = filter.trim().toLowerCase();
    return f ? lines.filter((l) => l.text.toLowerCase().includes(f)) : lines;
  }, [lines, filter]);

  const download = async () => {
    try {
      await downloadFile(token, `/api/logs/export?source=${source}`, `log-${source}.txt`);
    } catch (err) {
      onError(err);
    }
  };

  return (
    <section style={{ display: 'grid', gap: 8 }} aria-label="Log">
      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'center' }}>
        <div role="tablist" aria-label="Fonte do log" style={{ display: 'flex', gap: 4 }}>
          <Button size="sm" variant={source === 'backend' ? 'primary' : 'secondary'} role="tab" aria-selected={source === 'backend'} onClick={() => changeSource('backend')}>
            Backend
          </Button>
          <Button size="sm" variant={source === 'app' ? 'primary' : 'secondary'} role="tab" aria-selected={source === 'app'} onClick={() => changeSource('app')}>
            App do professor
          </Button>
        </div>
        <input
          aria-label="Filtrar log"
          placeholder="Filtrar…"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          style={{ flex: '1 1 160px', padding: '6px 8px', borderRadius: 6, border: '1px solid var(--border-subtle)', background: 'var(--surface-1)', color: 'var(--text-1)' }}
        />
        <Button size="sm" variant="secondary" onClick={download}>
          Baixar log
        </Button>
      </div>
      <pre
        data-testid="log-lines"
        style={{
          margin: 0,
          maxHeight: 420,
          overflow: 'auto',
          padding: 10,
          borderRadius: 8,
          background: 'var(--surface-2)',
          fontFamily: 'var(--font-mono)',
          fontSize: 12,
          whiteSpace: 'pre-wrap',
          overflowWrap: 'anywhere',
        }}
      >
        {shown.length ? shown.map((l) => l.text).join('\n') : 'Nenhuma linha.'}
      </pre>
    </section>
  );
};
