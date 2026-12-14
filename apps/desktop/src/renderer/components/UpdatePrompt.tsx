import React, { useEffect, useId, useRef, useState } from 'react';
import type { UpdateState } from '@mlab/types';
import { Button, colors, radii, typography } from '@mlab/ui';
import { dismissUpdatePrompt, isUpdatePromptDismissed } from '../hooks/useUpdateState';

interface UpdatePromptProps {
  state: UpdateState | null;
  /** `true` com outro diálogo aberto (o "Sobre"): o popup espera ele fechar (C-6010). */
  blocked: boolean;
  onInstall: () => void;
  onDownload: () => void;
}

/** Popup a mostrar, ou `null` (060/RF-6015, C-6010). */
function promptKind(state: UpdateState | null): 'install' | 'download' | null {
  if (!state || state.mode === 'off' || state.roomActive || !state.version) return null;
  if (state.mode === 'auto' && state.status === 'ready') return 'install';
  if (state.mode === 'notify' && state.status === 'available') return 'download';
  return null;
}

/**
 * Popup dentro da janela do MLab quando a atualização fica pronta (Windows/AppImage) ou disponível (macOS/.deb)
 * (060/RF-6015, C-6010). Nunca aparece com sala ativa; "Depois" e Esc fecham e a mesma versão não volta nesta
 * execução. O rodapé continua oferecendo a ação. O foco inicial fica em "Depois", para um Enter ou espaço por engano
 * não reiniciar o app (C-6010 revista).
 */
export const UpdatePrompt: React.FC<UpdatePromptProps> = ({ state, blocked, onInstall, onDownload }) => {
  const [, setDismissals] = useState(0);
  const titleId = useId();
  const textId = useId();
  const dialogRef = useRef<HTMLDivElement>(null);

  const kind = promptKind(state);
  const version = state?.version ?? '';
  const visible = kind !== null && !blocked && !isUpdatePromptDismissed(version);

  const dismiss = () => {
    dismissUpdatePrompt(version);
    setDismissals((n) => n + 1);
  };

  useEffect(() => {
    if (!visible) return;
    dialogRef.current?.querySelector<HTMLButtonElement>('[data-update-later]')?.focus();
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') dismiss();
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [visible, version]);

  if (!visible) return null;

  const install = kind === 'install';
  const title = install ? 'Atualização pronta' : 'Nova versão disponível';
  const text = install
    ? `A versão ${version} do MLab foi baixada. Reinicie agora para instalar, ou ela será instalada quando você fechar o MLab.`
    : `A versão ${version} do MLab está disponível para download.`;

  const primary = () => {
    dismissUpdatePrompt(version);
    setDismissals((n) => n + 1);
    if (install) onInstall();
    else onDownload();
  };

  return (
    <div style={styles.backdrop}>
      <div
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={textId}
        style={styles.dialog}
      >
        <h2 id={titleId} style={styles.title}>
          {title}
        </h2>
        <p id={textId} style={styles.text}>
          {text}
        </p>
        <div style={styles.actions}>
          <Button variant="primary" size="md" fullWidth onClick={primary}>
            {install ? 'Reiniciar e atualizar' : 'Baixar'}
          </Button>
          <Button data-update-later variant="secondary" size="md" fullWidth onClick={dismiss}>
            Depois
          </Button>
        </div>
      </div>
    </div>
  );
};

const styles: { [key: string]: React.CSSProperties } = {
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
    maxWidth: '400px',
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
    margin: '0 0 12px 0',
  },
  text: {
    ...typography.bodyStandard,
    color: colors.textSecondary,
    margin: '0 0 24px 0',
  },
  actions: {
    display: 'flex',
    flexDirection: 'column',
    gap: '8px',
  },
};
