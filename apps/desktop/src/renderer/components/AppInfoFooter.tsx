import React, { useEffect, useId, useRef, useState } from 'react';
import type { UpdateState } from '@mlab/types';
import { Button, colors, radii, typography } from '@mlab/ui';
import { useAppInfo } from '../hooks/useAppInfo';
import { useUpdateState } from '../hooks/useUpdateState';
import { UpdatePrompt } from './UpdatePrompt';

/** Texto do resultado de "Verificar agora" no "Sobre" (060/RF-6010). */
function manualResultText(state: UpdateState): string | null {
  if (state.status === 'checking') return 'Verificando…';
  switch (state.lastManualResult) {
    case 'latest':
      return 'Você está na versão mais recente';
    case 'available':
      return state.version ? `Versão ${state.version} disponível` : 'Versão nova disponível';
    case 'failed':
      return 'Não foi possível verificar';
    default:
      return null;
  }
}

/**
 * Rodapé com a versão do MLab e o diálogo "Sobre" (021, RF-2101 a RF-2103, RF-2107).
 * Sem informações do main, nada é renderizado.
 *
 * Atualização automática (060/C-6001): o rodapé mostra o download, a versão pronta ("Reiniciar e atualizar") ou a
 * versão disponível ("Baixar"); o "Sobre" traz "Verificar agora" e a preferência. Com o recurso desligado (`off`) ou
 * com sala ativa, nada disso aparece.
 */
export const AppInfoFooter: React.FC = () => {
  const info = useAppInfo();
  const update = useUpdateState();
  const [open, setOpen] = useState(false);
  const titleId = useId();
  const autoCheckId = useId();
  const dialogRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    // Foco no "Fechar" ao abrir, mesmo com "Verificar agora" antes dele (021/RNF-2104).
    dialogRef.current?.querySelector<HTMLButtonElement>('[data-dialog-close]')?.focus();
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [open]);

  // Popup de versão pronta/disponível (060/C-6010); espera o "Sobre" fechar.
  const prompt = (
    <UpdatePrompt
      state={update.state}
      blocked={open}
      onInstall={update.installNow}
      onDownload={update.openDownload}
    />
  );

  if (!info) return prompt;

  const state = update.state;
  const updateOn = state !== null && state.mode !== 'off';
  const showUpdateInFooter = updateOn && !state.roomActive;
  const resultText = updateOn ? manualResultText(state) : null;

  return (
    <>
      <footer style={styles.footer}>
        <span>{`${info.name} v${info.version}`}</span>
        <span aria-hidden="true" style={styles.separator}>
          ·
        </span>
        <button type="button" style={styles.link} onClick={() => setOpen(true)}>
          Sobre
        </button>
        {showUpdateInFooter && state.status === 'downloading' && state.version && (
          <>
            <span aria-hidden="true" style={styles.separator}>
              ·
            </span>
            <span role="status">{`Baixando a versão ${state.version}… ${state.percent ?? 0}%`}</span>
          </>
        )}
        {showUpdateInFooter && state.status === 'ready' && state.version && (
          <>
            <span aria-hidden="true" style={styles.separator}>
              ·
            </span>
            <span>{`Versão ${state.version} pronta`}</span>
            <span aria-hidden="true" style={styles.separator}>
              ·
            </span>
            <button type="button" style={styles.link} onClick={update.installNow}>
              Reiniciar e atualizar
            </button>
          </>
        )}
        {showUpdateInFooter && state.status === 'available' && state.version && (
          <>
            <span aria-hidden="true" style={styles.separator}>
              ·
            </span>
            <span>{`Versão ${state.version} disponível`}</span>
            <span aria-hidden="true" style={styles.separator}>
              ·
            </span>
            <button type="button" style={styles.link} onClick={update.openDownload}>
              Baixar
            </button>
          </>
        )}
      </footer>

      {prompt}

      {open && (
        <div style={styles.backdrop} onClick={() => setOpen(false)}>
          <div
            ref={dialogRef}
            role="dialog"
            aria-modal="true"
            aria-labelledby={titleId}
            style={styles.dialog}
            onClick={(e) => e.stopPropagation()}
          >
            <h2 id={titleId} style={styles.title}>
              {info.name}
            </h2>
            <p style={styles.version}>{`Versão ${info.version}`}</p>
            <p style={styles.description}>{info.description}</p>
            <p style={styles.copyright}>{info.copyright}</p>
            {updateOn && (
              <div style={styles.updateBox}>
                <Button
                  variant="secondary"
                  size="md"
                  fullWidth
                  onClick={update.checkNow}
                  disabled={state.status === 'checking' || state.roomActive}
                >
                  Verificar agora
                </Button>
                <p role="status" aria-live="polite" style={styles.updateResult}>
                  {resultText ?? ''}
                </p>
                <label htmlFor={autoCheckId} style={styles.checkboxLabel}>
                  <input
                    id={autoCheckId}
                    type="checkbox"
                    checked={state.autoCheck}
                    onChange={(e) => update.setAutoCheck(e.target.checked)}
                  />
                  Verificar atualizações automaticamente
                </label>
              </div>
            )}
            <Button data-dialog-close variant="secondary" size="md" fullWidth onClick={() => setOpen(false)}>
              Fechar
            </Button>
          </div>
        </div>
      )}
    </>
  );
};

const styles: { [key: string]: React.CSSProperties } = {
  footer: {
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    gap: '8px',
    padding: '16px',
    fontFamily: typography.fontFamily,
    fontSize: typography.caption.fontSize,
    color: colors.textMuted,
  },
  separator: {
    color: colors.textMuted,
  },
  link: {
    background: 'none',
    border: 'none',
    padding: 0,
    font: 'inherit',
    color: colors.accent,
    cursor: 'pointer',
    textDecoration: 'underline',
  },
  backdrop: {
    position: 'fixed',
    inset: 0,
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: 'var(--scrim)',
    zIndex: 1000,
    padding: '20px',
  },
  dialog: {
    width: '100%',
    maxWidth: '380px',
    backgroundColor: colors.surfaceFloat,
    borderRadius: radii.lg,
    padding: '28px 24px',
    textAlign: 'center',
    fontFamily: typography.fontFamily,
    color: colors.textPrimary,
    boxShadow: 'var(--shadow-float)',
  },
  title: {
    ...typography.headingDisplay,
    color: colors.textPrimary,
    margin: '0 0 4px 0',
  },
  version: {
    ...typography.bodyMedium,
    color: colors.textSecondary,
    margin: '0 0 16px 0',
  },
  description: {
    ...typography.bodyStandard,
    color: colors.textPrimary,
    margin: '0 0 16px 0',
  },
  copyright: {
    ...typography.caption,
    color: colors.textMuted,
    margin: '0 0 24px 0',
  },
  updateBox: {
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'stretch',
    gap: '8px',
    margin: '0 0 16px 0',
  },
  updateResult: {
    ...typography.caption,
    color: colors.textSecondary,
    minHeight: '1.2em',
    margin: 0,
  },
  checkboxLabel: {
    ...typography.caption,
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    gap: '8px',
    color: colors.textPrimary,
    cursor: 'pointer',
  },
};
