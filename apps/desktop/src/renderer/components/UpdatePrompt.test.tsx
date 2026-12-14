import { render, screen, fireEvent } from '@testing-library/react';
import { describe, it, expect, vi, afterEach } from 'vitest';
import type { UpdateState } from '@mlab/types';
import { UpdatePrompt } from './UpdatePrompt';
import { resetUpdatePromptDismissals } from '../hooks/useUpdateState';

const ready: UpdateState = { mode: 'auto', status: 'ready', version: '2.7.0', autoCheck: true, roomActive: false };
const available: UpdateState = {
  mode: 'notify',
  status: 'available',
  version: '2.7.0',
  autoCheck: true,
  roomActive: false,
};

function renderPrompt(state: UpdateState | null, blocked = false) {
  const onInstall = vi.fn();
  const onDownload = vi.fn();
  const utils = render(<UpdatePrompt state={state} blocked={blocked} onInstall={onInstall} onDownload={onDownload} />);
  return { ...utils, onInstall, onDownload };
}

describe('UpdatePrompt (060/RF-6015, C-6010)', () => {
  afterEach(() => resetUpdatePromptDismissals());

  it('versão pronta: popup com "Reiniciar e atualizar" e "Depois"', () => {
    const { onInstall } = renderPrompt(ready);
    const dialog = screen.getByRole('dialog', { name: 'Atualização pronta' });
    expect(dialog).toHaveAttribute('aria-modal', 'true');
    expect(dialog).toHaveTextContent(
      'A versão 2.7.0 do MLab foi baixada. Reinicie agora para instalar, ou ela será instalada quando você fechar o MLab.'
    );
    const primary = screen.getByRole('button', { name: 'Reiniciar e atualizar' });
    fireEvent.click(primary);
    expect(onInstall).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('macOS/.deb: popup com "Baixar"', () => {
    const { onDownload } = renderPrompt(available);
    expect(screen.getByRole('dialog', { name: 'Nova versão disponível' })).toHaveTextContent(
      'A versão 2.7.0 do MLab está disponível para download.'
    );
    fireEvent.click(screen.getByRole('button', { name: 'Baixar' }));
    expect(onDownload).toHaveBeenCalledTimes(1);
  });

  it.each([
    ['sala ativa', { ...ready, roomActive: true }],
    ['modo off', { ...ready, mode: 'off' as const }],
    ['baixando', { ...ready, status: 'downloading' as const, percent: 50 }],
    ['ocioso', { mode: 'auto' as const, status: 'idle' as const, autoCheck: true, roomActive: false }],
    ['auto com available', { ...available, mode: 'auto' as const }],
    ['sem versão', { ...ready, version: undefined }],
  ])('não aparece: %s', (_caso, state) => {
    renderPrompt(state as UpdateState);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('não aparece sem estado nem com o "Sobre" aberto', () => {
    const { rerender } = renderPrompt(null);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    const fns = { onInstall: vi.fn(), onDownload: vi.fn() };
    rerender(<UpdatePrompt state={ready} blocked {...fns} />);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    rerender(<UpdatePrompt state={ready} blocked={false} {...fns} />);
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('some quando a sala abre com ele visível', () => {
    const fns = { onInstall: vi.fn(), onDownload: vi.fn() };
    const { rerender } = render(<UpdatePrompt state={ready} blocked={false} {...fns} />);
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    rerender(<UpdatePrompt state={{ ...ready, roomActive: true }} blocked={false} {...fns} />);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('"Depois" fecha sem ação e a mesma versão não volta, nem depois de remontar (troca de tela)', () => {
    const { onInstall, unmount } = renderPrompt(ready);
    fireEvent.click(screen.getByRole('button', { name: 'Depois' }));
    expect(onInstall).not.toHaveBeenCalled();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    unmount();
    renderPrompt(ready);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('foco inicial em "Depois": Enter nele só fecha, sem instalar (C-6010 revista)', () => {
    const { onInstall } = renderPrompt(ready);
    const later = screen.getByRole('button', { name: 'Depois' });
    expect(later).toHaveFocus();
    // Enter num botão focado vira clique no navegador; o jsdom não simula isso, então o clique representa o Enter.
    fireEvent.click(document.activeElement as HTMLElement);
    expect(onInstall).not.toHaveBeenCalled();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('Esc vale como "Depois"', () => {
    renderPrompt(ready);
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('uma versão mais nova volta a mostrar o popup', () => {
    const fns = { onInstall: vi.fn(), onDownload: vi.fn() };
    const { rerender } = render(<UpdatePrompt state={ready} blocked={false} {...fns} />);
    fireEvent.click(screen.getByRole('button', { name: 'Depois' }));
    rerender(<UpdatePrompt state={{ ...ready, version: '2.8.0' }} blocked={false} {...fns} />);
    expect(screen.getByRole('dialog')).toHaveTextContent('2.8.0');
  });
});
