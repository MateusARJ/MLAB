import { useCallback, useEffect, useState } from 'react';
import type { UpdateState } from '@mlab/types';

/**
 * Versões cujo popup o professor fechou com "Depois" nesta execução do app (060/C-6010). Fica no escopo do módulo:
 * sobrevive à troca entre as telas de identificação e de dashboard e some quando o app reabre.
 */
const dismissedPromptVersions = new Set<string>();

export function dismissUpdatePrompt(version: string): void {
  dismissedPromptVersions.add(version);
}

export function isUpdatePromptDismissed(version: string): boolean {
  return dismissedPromptVersions.has(version);
}

/** Só para testes: esquece os "Depois" desta execução. */
export function resetUpdatePromptDismissals(): void {
  dismissedPromptVersions.clear();
}

export interface UpdateControls {
  /** Estado da atualização (060); `null` enquanto não chegou ou se o IPC falhou. */
  state: UpdateState | null;
  /** "Verificar agora" (RF-6010); o resultado chega pelo estado (`lastManualResult`). */
  checkNow: () => void;
  /** "Reiniciar e atualizar" (RF-6006). */
  installNow: () => void;
  /** "Baixar" no macOS e no .deb (RF-6008). */
  openDownload: () => void;
  /** Liga/desliga a verificação automática (RF-6009). */
  setAutoCheck: (enabled: boolean) => void;
}

/**
 * Estado e ações da atualização automática do app (060, contrato ipc-update.md). Inscreve-se no `update:state` antes
 * de pedir o estado inicial, para não perder uma mudança no meio; uma falha do IPC deixa `state` em `null` e a tela
 * segue como na 021.
 */
export function useUpdateState(): UpdateControls {
  const [state, setState] = useState<UpdateState | null>(null);

  useEffect(() => {
    let active = true;
    let receivedEvent = false;
    let unsubscribe: (() => void) | undefined;
    try {
      unsubscribe = window.electronAPI.onUpdateState((next) => {
        receivedEvent = true;
        if (active) setState(next);
      });
    } catch {
      unsubscribe = undefined;
    }
    Promise.resolve()
      .then(() => window.electronAPI.getUpdateState())
      .then((initial) => {
        if (active && !receivedEvent && initial?.mode) setState(initial);
      })
      .catch(() => {
        /* sem estado: nada muda na tela */
      });
    return () => {
      active = false;
      unsubscribe?.();
    };
  }, []);

  const checkNow = useCallback(() => {
    Promise.resolve()
      .then(() => window.electronAPI.checkForUpdatesNow())
      .catch(() => undefined);
  }, []);

  const installNow = useCallback(() => {
    Promise.resolve()
      .then(() => window.electronAPI.installUpdateNow())
      .catch(() => undefined);
  }, []);

  const openDownload = useCallback(() => {
    Promise.resolve()
      .then(() => window.electronAPI.openUpdateDownload())
      .catch(() => undefined);
  }, []);

  const setAutoCheck = useCallback((enabled: boolean) => {
    Promise.resolve()
      .then(() => window.electronAPI.setUpdateAutoCheck(enabled))
      .then((next) => {
        if (next?.mode) setState(next);
      })
      .catch(() => undefined);
  }, []);

  return { state, checkNow, installNow, openDownload, setAutoCheck };
}
