import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { Room } from './Room';
import * as publisherModule from '../hooks/useWebRTCPublisher';

// Efeitos da moderação pelo painel de diagnóstico no chat do professor (058/T5812).
describe('Room (professor): efeitos da moderação', () => {
  const sala = { id: 'room-058', slug: 'sala-058', link: 'http://localhost:3000/sala/sala-058/entrar' };

  beforeEach(() => {
    vi.clearAllMocks();
  });

  function mockPublisher(overrides: Record<string, unknown>) {
    vi.spyOn(publisherModule, 'useWebRTCPublisher').mockReturnValue({
      isPublishing: true,
      connectionState: 'connected',
      error: null,
      messages: [],
      isStudentChatPaused: false,
      moderatorNotice: '',
      participants: [],
      lastHandRaised: null,
      dismissHandToast: vi.fn(),
      lowerStudentHand: vi.fn(),
      sendChatMessage: vi.fn(),
      pinChatMessage: vi.fn(),
      sendStreamPause: vi.fn(),
      startPublishing: vi.fn(),
      changeStream: vi.fn(),
      stopPublishing: vi.fn(),
      endSession: vi.fn(),
      ...overrides,
    } as any);
  }

  async function openChat() {
    render(<Room room={sala} onCloseRoom={vi.fn()} />);
    const advanceBtn = screen.getByRole('button', { name: /Começar transmissão/i });
    await waitFor(() => expect(advanceBtn).toBeEnabled());
    fireEvent.click(advanceBtn);
    await waitFor(() => expect(screen.getByRole('button', { name: /^Painel/i })).toBeInTheDocument());
    fireEvent.click(screen.getByRole('button', { name: /^Painel/i }));
  }

  it('mostra a mensagem apagada sem o conteúdo e sem o botão de fixar (RF-5830)', async () => {
    mockPublisher({
      messages: [
        { message_id: 'm1', name: 'Ana', role: 'aluno', content: '', deleted: true, is_private: false },
        { message_id: 'm2', name: 'Bia', role: 'aluno', content: 'continua', is_private: false },
      ],
    });
    await openChat();
    expect(screen.getByTestId('deleted-message')).toHaveTextContent('Mensagem apagada pelo moderador da transmissão');
    expect(screen.queryByTestId('pin-msg-btn-m1')).not.toBeInTheDocument();
    expect(screen.getByTestId('pin-msg-btn-m2')).toBeInTheDocument();
  });

  it('avisa que o chat dos alunos está pausado sem bloquear o professor (RF-5832)', async () => {
    mockPublisher({ isStudentChatPaused: true });
    await openChat();
    expect(screen.getByTestId('student-chat-paused')).toHaveTextContent('O chat dos alunos está pausado');
    expect(screen.getByPlaceholderText('Mensagem pública para toda a turma...')).toBeEnabled();
  });

  it('fixa o aviso do moderador no topo do chat (RF-5832)', async () => {
    mockPublisher({ moderatorNotice: 'Intervalo &amp; volta às 10h' });
    await openChat();
    const notice = screen.getByTestId('moderator-notice');
    expect(notice).toHaveTextContent('Aviso do moderador da transmissão');
    expect(notice).toHaveTextContent('Intervalo & volta às 10h');
  });
});
