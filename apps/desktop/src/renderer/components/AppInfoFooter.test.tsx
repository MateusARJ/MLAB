import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { describe, it, expect, vi, afterEach } from 'vitest';
import type { UpdateState } from '@mlab/types';
import { AppInfoFooter } from './AppInfoFooter';
import { resetUpdatePromptDismissals } from '../hooks/useUpdateState';

const offState: UpdateState = { mode: 'off', status: 'idle', autoCheck: true, roomActive: false };

function withUpdate(state: Partial<UpdateState>) {
  vi.mocked(window.electronAPI.getUpdateState).mockResolvedValue({
    mode: 'auto',
    status: 'idle',
    autoCheck: true,
    roomActive: false,
    ...state,
  });
}

const info = {
  name: 'MLab',
  version: '9.8.7',
  description: 'Plataforma de transmissão de tela e interação para aulas ao vivo',
  copyright: 'Copyright © 2026 MLab',
};

describe('AppInfoFooter', () => {
  afterEach(() => {
    vi.mocked(window.electronAPI.getAppInfo).mockReset().mockResolvedValue(info);
    vi.mocked(window.electronAPI.getUpdateState).mockReset().mockResolvedValue(offState);
    resetUpdatePromptDismissals();
  });

  it('mostra a versão no rodapé (RF-2101)', async () => {
    render(<AppInfoFooter />);
    expect(await screen.findByText('MLab v9.8.7')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sobre' })).toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('abre o diálogo Sobre com nome, versão, descrição e copyright (RF-2102, RNF-2104)', async () => {
    render(<AppInfoFooter />);
    fireEvent.click(await screen.findByRole('button', { name: 'Sobre' }));

    const dialog = screen.getByRole('dialog', { name: 'MLab' });
    expect(dialog).toHaveAttribute('aria-modal', 'true');
    expect(screen.getByText('Versão 9.8.7')).toBeInTheDocument();
    expect(screen.getByText(info.description)).toBeInTheDocument();
    expect(screen.getByText(info.copyright)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Fechar' })).toHaveFocus();
  });

  it('fecha pelo botão Fechar (RF-2103)', async () => {
    render(<AppInfoFooter />);
    fireEvent.click(await screen.findByRole('button', { name: 'Sobre' }));
    fireEvent.click(screen.getByRole('button', { name: 'Fechar' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('fecha pela tecla Esc (RF-2103)', async () => {
    render(<AppInfoFooter />);
    fireEvent.click(await screen.findByRole('button', { name: 'Sobre' }));
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('não renderiza nada quando o IPC falha (RF-2107)', async () => {
    vi.mocked(window.electronAPI.getAppInfo).mockRejectedValueOnce(new Error('canal indisponível'));
    const { container } = render(<AppInfoFooter />);
    await waitFor(() => expect(window.electronAPI.getAppInfo).toHaveBeenCalled());
    await Promise.resolve();
    expect(container).toBeEmptyDOMElement();
  });

  describe('atualização automática (060/C-6001)', () => {
    it('com o recurso desligado o rodapé e o Sobre ficam como na 021 (RF-6013)', async () => {
      render(<AppInfoFooter />);
      fireEvent.click(await screen.findByRole('button', { name: 'Sobre' }));
      await waitFor(() => expect(window.electronAPI.getUpdateState).toHaveBeenCalled());
      expect(screen.queryByRole('button', { name: 'Verificar agora' })).not.toBeInTheDocument();
      expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    });

    it('mostra o progresso do download no rodapé (RF-6014)', async () => {
      withUpdate({ status: 'downloading', version: '2.7.0', percent: 42 });
      render(<AppInfoFooter />);
      expect(await screen.findByText('Baixando a versão 2.7.0… 42%')).toBeInTheDocument();
      expect(screen.getByText('MLab v9.8.7')).toBeInTheDocument();
    });

    it('versão pronta: "Reiniciar e atualizar" pede a instalação (RF-6006)', async () => {
      withUpdate({ status: 'ready', version: '2.7.0' });
      render(<AppInfoFooter />);
      expect(await screen.findByText('Versão 2.7.0 pronta')).toBeInTheDocument();
      // O popup (C-6010) aparece junto; "Depois" fecha e o rodapé continua oferecendo a ação.
      fireEvent.click(await screen.findByRole('button', { name: 'Depois' }));
      fireEvent.click(screen.getByRole('button', { name: 'Reiniciar e atualizar' }));
      await waitFor(() => expect(window.electronAPI.installUpdateNow).toHaveBeenCalled());
    });

    it('macOS/.deb: "Baixar" abre a página da release (RF-6008)', async () => {
      withUpdate({ mode: 'notify', status: 'available', version: '2.7.0' });
      render(<AppInfoFooter />);
      expect(await screen.findByText('Versão 2.7.0 disponível')).toBeInTheDocument();
      fireEvent.click(await screen.findByRole('button', { name: 'Depois' }));
      fireEvent.click(screen.getByRole('button', { name: 'Baixar' }));
      await waitFor(() => expect(window.electronAPI.openUpdateDownload).toHaveBeenCalled());
    });

    it('com sala ativa o rodapé não oferece ações (RF-6004)', async () => {
      withUpdate({ status: 'ready', version: '2.7.0', roomActive: true });
      render(<AppInfoFooter />);
      await screen.findByText('MLab v9.8.7');
      await waitFor(() => expect(window.electronAPI.getUpdateState).toHaveBeenCalled());
      expect(screen.queryByRole('button', { name: 'Reiniciar e atualizar' })).not.toBeInTheDocument();
    });

    it('Sobre: "Verificar agora", resultado e preferência (RF-6009, RF-6010)', async () => {
      withUpdate({ lastManualResult: 'latest' });
      render(<AppInfoFooter />);
      fireEvent.click(await screen.findByRole('button', { name: 'Sobre' }));
      const check = await screen.findByRole('button', { name: 'Verificar agora' });
      expect(screen.getByRole('button', { name: 'Fechar' })).toHaveFocus();
      expect(screen.getByText('Você está na versão mais recente')).toBeInTheDocument();
      fireEvent.click(check);
      await waitFor(() => expect(window.electronAPI.checkForUpdatesNow).toHaveBeenCalled());

      const box = screen.getByRole('checkbox', { name: 'Verificar atualizações automaticamente' });
      expect(box).toBeChecked();
      fireEvent.click(box);
      await waitFor(() => expect(window.electronAPI.setUpdateAutoCheck).toHaveBeenCalledWith(false));
    });

    it.each([
      [{ lastManualResult: 'failed' as const }, 'Não foi possível verificar'],
      [{ mode: 'notify' as const, status: 'available' as const, version: '2.7.0', lastManualResult: 'available' as const }, 'Versão 2.7.0 disponível'],
      [{ status: 'checking' as const }, 'Verificando…'],
    ])('Sobre mostra o resultado %o', async (state, text) => {
      withUpdate(state);
      render(<AppInfoFooter />);
      fireEvent.click(await screen.findByRole('button', { name: 'Sobre' }));
      const dialog = await screen.findByRole('dialog');
      await waitFor(() => expect(dialog).toHaveTextContent(text));
    });

    it('"Verificar agora" fica desabilitado durante a verificação', async () => {
      withUpdate({ status: 'checking' });
      render(<AppInfoFooter />);
      fireEvent.click(await screen.findByRole('button', { name: 'Sobre' }));
      expect(await screen.findByRole('button', { name: 'Verificar agora' })).toBeDisabled();
    });
  });
});
