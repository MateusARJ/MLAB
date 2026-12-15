import { render, screen, fireEvent, waitFor, act, within } from '@testing-library/react';
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';

const apiMock = vi.hoisted(() => ({
  setup: vi.fn(),
  login: vi.fn(),
  pin: vi.fn(),
  rooms: vi.fn(),
  room: vi.fn(),
  audit: vi.fn(),
  logs: vi.fn(),
  kick: vi.fn(),
  mute: vi.fn(),
  unmute: vi.fn(),
  ban: vi.fn(),
  unban: vi.fn(),
  deleteMessage: vi.fn(),
  lock: vi.fn(),
  chatPause: vi.fn(),
  notice: vi.fn(),
}));
const downloadMock = vi.hoisted(() => vi.fn());

vi.mock('./api', async (orig) => {
  const real = await orig<typeof import('./api')>();
  return { ...real, opsApi: apiMock, downloadFile: downloadMock };
});

import { currentBase, OpsApiError } from './api';
import { Credentials } from './Credentials';
import { Setup } from './Setup';
import { SessionBar, formatRemaining } from './SessionBar';
import { RoomView, layerLabel, studentLog, studentKey } from './RoomView';
import { LogPanel } from './LogPanel';

const detail = {
  room: { room_id: 'sala', title: 'Algoritmos', professor_name: 'Prof', status: 'publishing', created_at: '2026-12-04T10:00:00Z', students_connected: 2, locked: false, chat_paused: false, notice: '' },
  participants: [
    { participant_id: 'prof', role: 'professor', name: 'Prof', student_id: '', ip: '127.0.0.1', user_agent: '', browser: 'Electron', os: 'Windows 10/11', connected_at: '2026-12-04T10:00:00Z', muted: false, muted_until: '', metrics: null },
    { participant_id: 'a1', role: 'aluno', name: 'Ana', student_id: '2025116TADS0001', ip: '10.0.0.5', user_agent: 'UA', browser: 'Chrome 131', os: 'Android 14', connected_at: '2026-12-04T10:01:00Z', muted: false, muted_until: '', metrics: { connection_state: 'connected', rtt_ms: 4, bitrate_kbps: 2800, packet_loss: 0.01, jitter_ms: 1.2, layer: 'h', layer_reason: 'loss' } },
    { participant_id: 'a2', role: 'aluno', name: 'Bia', student_id: '2025116TADS0002', ip: '10.0.0.5', user_agent: 'UA', browser: 'Firefox 133', os: 'Windows 10/11', connected_at: '2026-12-04T10:02:00Z', muted: true, muted_until: '', metrics: null },
  ],
  messages: [
    { message_id: 'm1', name: 'Ana', student_id: '2025116TADS0001', role: 'aluno', content: 'oi &amp; tchau', sent_at: '2026-12-04T10:03:00Z', pinned: false, deleted: false },
    { message_id: 'm2', name: 'Bia', student_id: '2025116TADS0002', role: 'aluno', content: '', sent_at: '2026-12-04T10:04:00Z', pinned: false, deleted: true },
  ],
  bans: { student_ids: ['2025116TADS0009'], ips: [] },
};

const events = [
  { at: '2026-12-04T10:05:00Z', kind: 'disconnect', actor: 'aluno', name: 'Ana', student_id: '2025116TADS0001', detail: 'sem resposta do navegador (provável queda de rede)' },
  { at: '2026-12-04T10:01:00Z', kind: 'join', actor: 'aluno', name: 'Ana', student_id: '2025116tads0001', ip: '10.0.0.5', detail: 'UA' },
  { at: '2026-12-04T10:00:30Z', kind: 'refused', actor: 'aluno', name: 'Bia', student_id: '2025116TADS0002', detail: 'sala trancada' },
  { at: '2026-12-04T10:06:00Z', kind: 'lock', actor: 'ops' },
  { at: '2026-12-04T10:07:00Z', kind: 'connect', actor: 'professor', name: 'Prof' },
] as any[];

beforeEach(() => {
  Object.values(apiMock).forEach((m) => m.mockReset());
  downloadMock.mockReset();
  downloadMock.mockResolvedValue(undefined);
  apiMock.room.mockResolvedValue(detail);
  apiMock.audit.mockResolvedValue({ events });
  apiMock.logs.mockResolvedValue({ lines: [], last: 0 });
  for (const k of ['kick', 'mute', 'unmute', 'ban', 'unban', 'deleteMessage', 'lock', 'chatPause', 'notice'] as const) {
    apiMock[k].mockResolvedValue(undefined);
  }
  vi.spyOn(window, 'confirm').mockReturnValue(true);
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe('base e modo do painel', () => {
  it('usa o primeiro segmento e reconhece o cadastro pelo tamanho do token', () => {
    expect(currentBase('/' + 'a'.repeat(43) + '/')).toEqual({ base: '/' + 'a'.repeat(43), mode: 'setup' });
    expect(currentBase('/' + 'b'.repeat(22) + '/')).toEqual({ base: '/' + 'b'.repeat(22), mode: 'panel' });
  });
});

describe('entrada em dois passos (RF-5806, RF-5807)', () => {
  it('pede nome e senha, depois o PIN, e entrega a sessão', async () => {
    apiMock.login.mockResolvedValue({ pre_token: 'pre', expires_in: 120 });
    apiMock.pin.mockResolvedValue({ token: 'jwt', expires_at: '2026-12-04T11:00:00Z' });
    const onSession = vi.fn();
    render(<Credentials onSession={onSession} />);
    fireEvent.change(screen.getByLabelText('Nome'), { target: { value: 'operador' } });
    fireEvent.change(screen.getByLabelText('Senha'), { target: { value: 'senha-muito-forte' } });
    fireEvent.click(screen.getByRole('button', { name: 'Continuar' }));
    const pin = await screen.findByLabelText('PIN');
    fireEvent.change(pin, { target: { value: '48a21' } });
    expect((pin as HTMLInputElement).value).toBe('4821');
    fireEvent.click(screen.getByRole('button', { name: 'Entrar' }));
    await waitFor(() => expect(onSession).toHaveBeenCalledWith({ token: 'jwt', expiresAt: '2026-12-04T11:00:00Z' }));
    expect(apiMock.pin).toHaveBeenCalledWith('pre', '4821');
  });

  it('volta ao primeiro passo depois do 3º PIN errado', async () => {
    apiMock.login.mockResolvedValue({ pre_token: 'pre', expires_in: 120 });
    apiMock.pin.mockRejectedValue(new OpsApiError(401, 'Acesso negado.'));
    render(<Credentials onSession={vi.fn()} />);
    fireEvent.change(screen.getByLabelText('Nome'), { target: { value: 'op' } });
    fireEvent.change(screen.getByLabelText('Senha'), { target: { value: 'x' } });
    fireEvent.click(screen.getByRole('button', { name: 'Continuar' }));
    for (let i = 0; i < 3; i++) {
      const pin = await screen.findByLabelText('PIN');
      fireEvent.change(pin, { target: { value: '0000' } });
      fireEvent.click(screen.getByRole('button', { name: 'Entrar' }));
      await waitFor(() => expect(apiMock.pin).toHaveBeenCalledTimes(i + 1));
    }
    await screen.findByLabelText('Senha');
    expect(screen.getByText('Acesso negado.')).toBeInTheDocument();
  });
});

describe('cadastro (RF-5804)', () => {
  it('confere a senha, mostra o erro do campo e depois o endereço do painel', async () => {
    apiMock.setup
      .mockRejectedValueOnce(new OpsApiError(400, 'O PIN deve ter exatamente 4 dígitos.', 'pin'))
      .mockResolvedValueOnce({ panel_path: '/abc/' });
    render(<Setup />);
    fireEvent.change(screen.getByLabelText('Nome'), { target: { value: 'operador' } });
    fireEvent.change(screen.getByLabelText('Senha'), { target: { value: 'senha-muito-forte' } });
    fireEvent.change(screen.getByLabelText('Confirmar senha'), { target: { value: 'outra' } });
    fireEvent.change(screen.getByLabelText('PIN'), { target: { value: '1234' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cadastrar' }));
    expect(await screen.findByText('As senhas não conferem.')).toBeInTheDocument();
    expect(apiMock.setup).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText('Confirmar senha'), { target: { value: 'senha-muito-forte' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cadastrar' }));
    expect(await screen.findByText('O PIN deve ter exatamente 4 dígitos.')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Cadastrar' }));
    expect(await screen.findByTestId('panel-url')).toHaveTextContent(`${window.location.origin}/abc/`);
  });
});

describe('sessão e renovação (RF-5834)', () => {
  it('formata o tempo restante', () => {
    expect(formatRemaining(5 * 60 * 1000)).toBe('5:00');
    expect(formatRemaining(61_000)).toBe('1:01');
    expect(formatRemaining(-5)).toBe('0:00');
  });

  it('avisa a 5 min, adia para 1 min e renova sem perder a tela', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const start = Date.now();
    const session = { token: 't1', expiresAt: new Date(start + 6 * 60_000).toISOString() };
    const onRenew = vi.fn();
    const onExpired = vi.fn();
    const { rerender } = render(<SessionBar session={session} onRenew={onRenew} onExpired={onExpired} onLogout={vi.fn()} />);
    expect(screen.queryByTestId('renew-alert')).not.toBeInTheDocument();

    await act(async () => {
      vi.advanceTimersByTime(61_000);
    });
    expect(screen.getByTestId('renew-alert')).toHaveTextContent('Sua sessão termina em');

    fireEvent.click(screen.getByRole('button', { name: 'Agora não' }));
    expect(screen.queryByTestId('renew-alert')).not.toBeInTheDocument();
    await act(async () => {
      vi.advanceTimersByTime(4 * 60_000);
    });
    expect(screen.getByTestId('renew-alert')).toBeInTheDocument();

    apiMock.login.mockResolvedValue({ pre_token: 'pre', expires_in: 120 });
    apiMock.pin.mockResolvedValue({ token: 't2', expires_at: new Date(Date.now() + 30 * 60_000).toISOString() });
    fireEvent.change(screen.getByLabelText('Nome'), { target: { value: 'op' } });
    fireEvent.change(screen.getByLabelText('Senha'), { target: { value: 'x' } });
    fireEvent.click(screen.getByRole('button', { name: 'Continuar' }));
    fireEvent.change(await screen.findByLabelText('PIN'), { target: { value: '1234' } });
    fireEvent.click(screen.getByRole('button', { name: 'Entrar' }));
    await waitFor(() => expect(onRenew).toHaveBeenCalled());
    const renewed = onRenew.mock.calls[0][0];
    rerender(<SessionBar session={renewed} onRenew={onRenew} onExpired={onExpired} onLogout={vi.fn()} />);
    expect(screen.queryByTestId('renew-alert')).not.toBeInTheDocument();
    expect(onExpired).not.toHaveBeenCalled();
  });

  it('abre a renovação pelo botão a qualquer momento e encerra ao vencer', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const onExpired = vi.fn();
    render(<SessionBar session={{ token: 't', expiresAt: new Date(Date.now() + 20 * 60_000).toISOString() }} onRenew={vi.fn()} onExpired={onExpired} onLogout={vi.fn()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Renovar sessão' }));
    expect(screen.getByTestId('renew-alert')).toHaveTextContent('Informe suas credenciais para renovar a sessão.');
    await act(async () => {
      vi.advanceTimersByTime(20 * 60_000 + 1000);
    });
    expect(onExpired).toHaveBeenCalled();
  });
});

describe('camada do aluno no painel (059/RF-5914)', () => {
  it('mostra a camada e o motivo da última troca', () => {
    expect(layerLabel('f', 'stable')).toBe('camada f (estável)');
    expect(layerLabel('q', 'decode')).toBe('camada q (decodificação)');
    expect(layerLabel('h', 'unavailable')).toBe('camada h (camada indisponível)');
    expect(layerLabel('h', '')).toBe('camada h');
    expect(layerLabel('', '')).toBe('sem vídeo');
    expect(layerLabel(undefined, undefined)).toBe('sem vídeo');
  });
});

describe('sala (RF-5814, RF-5820 a RF-5827)', () => {
  it('mostra IP, navegador e métricas e aplica as ações com confirmação', async () => {
    render(<RoomView token="jwt" roomId="sala" onError={vi.fn()} />);
    const row = await screen.findByTestId('participant-a1');
    expect(row).toHaveTextContent('10.0.0.5');
    expect(row).toHaveTextContent('2 alunos neste IP');
    expect(row).toHaveTextContent('Chrome 131');
    expect(row).toHaveTextContent('2800 kbps');
    expect(row).toHaveTextContent('camada h (perda)');

    fireEvent.click(within(row).getByRole('button', { name: 'Remover e banir' }));
    await waitFor(() => expect(apiMock.kick).toHaveBeenCalledWith('jwt', 'sala', 'a1', true));

    fireEvent.click(within(row).getByRole('button', { name: 'Banir IP' }));
    expect(window.confirm).toHaveBeenLastCalledWith(expect.stringContaining('2 aluno(s)'));
    await waitFor(() => expect(apiMock.ban).toHaveBeenCalledWith('jwt', 'sala', { ip: '10.0.0.5' }));

    fireEvent.change(within(row).getByLabelText('Silenciar Ana'), { target: { value: '15' } });
    await waitFor(() => expect(apiMock.mute).toHaveBeenCalledWith('jwt', 'sala', 'a1', 15));

    fireEvent.click(within(screen.getByTestId('participant-a2')).getByRole('button', { name: 'Desfazer silêncio' }));
    await waitFor(() => expect(apiMock.unmute).toHaveBeenCalledWith('jwt', 'sala', 'a2'));

    fireEvent.click(screen.getByRole('button', { name: 'Desbanir' }));
    await waitFor(() => expect(apiMock.unban).toHaveBeenCalledWith('jwt', 'sala', { student_id: '2025116TADS0009' }));

    fireEvent.click(screen.getByRole('button', { name: 'Trancar entradas' }));
    await waitFor(() => expect(apiMock.lock).toHaveBeenCalledWith('jwt', 'sala', true));
    fireEvent.click(screen.getByRole('button', { name: 'Pausar chat' }));
    await waitFor(() => expect(apiMock.chatPause).toHaveBeenCalledWith('jwt', 'sala', true));

    fireEvent.change(screen.getByLabelText('Texto do aviso'), { target: { value: 'Prova amanhã' } });
    fireEvent.click(screen.getByRole('button', { name: 'Publicar aviso' }));
    await waitFor(() => expect(apiMock.notice).toHaveBeenCalledWith('jwt', 'sala', 'Prova amanhã'));
  });

  it('não aplica a ação sem confirmação', async () => {
    vi.mocked(window.confirm).mockReturnValue(false);
    render(<RoomView token="jwt" roomId="sala" onError={vi.fn()} />);
    const row = await screen.findByTestId('participant-a1');
    fireEvent.click(within(row).getByRole('button', { name: 'Remover' }));
    expect(apiMock.kick).not.toHaveBeenCalled();
  });

  it('apaga mensagem do chat e mostra a apagada (RF-5824)', async () => {
    render(<RoomView token="jwt" roomId="sala" onError={vi.fn()} />);
    fireEvent.click(await screen.findByRole('tab', { name: 'Chat' }));
    expect(screen.getByTestId('message-m1')).toHaveTextContent('oi & tchau');
    expect(screen.getByTestId('message-m2')).toHaveTextContent('Mensagem apagada pelo moderador da transmissão');
    fireEvent.click(within(screen.getByTestId('message-m1')).getByRole('button', { name: 'Apagar' }));
    await waitFor(() => expect(apiMock.deleteMessage).toHaveBeenCalledWith('jwt', 'sala', 'm1'));
  });

  it('mostra o log dos alunos com o motivo e exporta (RF-5841)', async () => {
    render(<RoomView token="jwt" roomId="sala" onError={vi.fn()} />);
    fireEvent.click(await screen.findByRole('tab', { name: 'Log dos alunos' }));
    const table = screen.getByRole('table', { name: 'Log dos alunos' });
    expect(table).toHaveTextContent('sem resposta do navegador (provável queda de rede)');
    expect(table).toHaveTextContent('entrada recusada');
    expect(within(table).getAllByRole('row')).toHaveLength(3); // só eventos de aluno: sem a tranca nem o professor
    fireEvent.change(screen.getByLabelText('Filtrar aluno'), { target: { value: '2025116TADS0002' } });
    expect(table).not.toHaveTextContent('Ana');
    fireEvent.click(screen.getAllByRole('button', { name: 'Exportar CSV' })[0]);
    expect(downloadMock).toHaveBeenCalledWith('jwt', '/api/rooms/sala/export?kind=students&format=csv', 'students.csv');
  });

  it('ordena o log dos alunos por matrícula e hora, só com eventos de aluno', () => {
    const rows = studentLog(events);
    expect(rows.map((r) => `${r.student_id}:${r.kind}`)).toEqual([
      '2025116TADS0001:join',
      '2025116TADS0001:disconnect',
      '2025116TADS0002:refused',
    ]);
  });
});

// 062-entrada-sem-matricula (ADR 0016): aluno sem matrícula ao lado de quem tem, no mesmo painel.
describe('aluno sem matrícula no painel (062/RF-6209 a RF-6211)', () => {
  const convidada = { participant_id: 'c1', role: 'aluno', name: 'Carla Convidada', student_id: '', ip: '10.0.0.5', user_agent: 'UA', browser: 'Chrome 131', os: 'Windows 10/11', connected_at: '2026-12-15T10:00:00Z', muted: false, muted_until: '', metrics: null };
  const eventosMistos = [
    ...events,
    { at: '2026-12-15T10:00:00Z', kind: 'join', actor: 'aluno', name: 'Carla Convidada', student_id: '', ip: '10.0.0.5', detail: 'UA' },
    { at: '2026-12-15T10:02:00Z', kind: 'disconnect', actor: 'aluno', name: 'Carla Convidada', detail: 'saiu' },
    { at: '2026-12-15T10:03:00Z', kind: 'join', actor: 'aluno', name: 'carla convidada', ip: '10.0.0.6', detail: 'UA' },
  ] as any[];

  beforeEach(() => {
    apiMock.room.mockResolvedValue({ ...detail, participants: [...detail.participants, convidada] });
    apiMock.audit.mockResolvedValue({ events: eventosMistos });
  });

  it('mostra só o nome, sem linha da matrícula nem "()" nas confirmações, e bane pelo IP', async () => {
    render(<RoomView token="jwt" roomId="sala" onError={vi.fn()} />);
    const row = await screen.findByTestId('participant-c1');
    const celulaAluno = row.querySelector('td')!;
    expect(celulaAluno.textContent).toBe('Carla Convidada');
    expect(celulaAluno.querySelectorAll('div')).toHaveLength(0);
    expect(screen.getByTestId('participant-a1').querySelector('td')).toHaveTextContent('2025116TADS0001');

    fireEvent.click(within(row).getByRole('button', { name: 'Remover' }));
    expect(window.confirm).toHaveBeenLastCalledWith('Remover Carla Convidada da transmissão? Ele poderá entrar de novo pelo link.');
    await waitFor(() => expect(apiMock.kick).toHaveBeenCalledWith('jwt', 'sala', 'c1', false));

    fireEvent.click(within(row).getByRole('button', { name: 'Remover e banir' }));
    const texto = vi.mocked(window.confirm).mock.calls.at(-1)![0] as string;
    expect(texto).not.toContain('()');
    expect(texto).toContain('IP 10.0.0.5');
    expect(texto).toContain('3 aluno(s)');
    await waitFor(() => expect(apiMock.kick).toHaveBeenCalledWith('jwt', 'sala', 'c1', true));

    fireEvent.click(within(screen.getByTestId('participant-a1')).getByRole('button', { name: 'Remover e banir' }));
    expect(window.confirm).toHaveBeenLastCalledWith('Remover e banir Ana (2025116TADS0001) até o fim da aula?');
  });

  it('agrupa o log da convidada pelo nome e filtra por ela', async () => {
    expect(studentKey({ student_id: '', name: ' Carla Convidada ' })).toBe('nome:carla convidada');
    expect(studentKey({ student_id: '2025116tads0001', name: 'Ana' })).toBe('2025116TADS0001');
    expect(studentLog(eventosMistos).map((r) => `${r.name}:${r.kind}`)).toEqual([
      'Ana:join',
      'Ana:disconnect',
      'Bia:refused',
      'Carla Convidada:join',
      'Carla Convidada:disconnect',
      'carla convidada:join',
    ]);

    render(<RoomView token="jwt" roomId="sala" onError={vi.fn()} />);
    fireEvent.click(await screen.findByRole('tab', { name: 'Log dos alunos' }));
    const filtro = screen.getByLabelText('Filtrar aluno') as HTMLSelectElement;
    const opcoes = Array.from(filtro.options).map((o) => o.textContent);
    expect(opcoes).toContain('Carla Convidada');
    expect(opcoes).toContain('Ana (2025116TADS0001)');

    fireEvent.change(filtro, { target: { value: 'nome:carla convidada' } });
    const table = screen.getByRole('table', { name: 'Log dos alunos' });
    expect(within(table).getAllByRole('row')).toHaveLength(3);
    expect(table).not.toHaveTextContent('Ana');
  });
});

describe('log (RF-5836 a RF-5838)', () => {
  it('troca a fonte, filtra e baixa o log', async () => {
    apiMock.logs.mockImplementation(async (_t: string, source: string) =>
      source === 'app'
        ? { lines: [{ seq: 1, text: '[Janela] [WebRTC Publisher] conexão ICE: connected' }], last: 1 }
        : { lines: [{ seq: 1, text: 'hub[sala]: aluno registrado' }, { seq: 2, text: '[ops] sala x: kick' }], last: 2 }
    );
    render(<LogPanel token="jwt" onError={vi.fn()} />);
    expect(await screen.findByText(/hub\[sala\]/)).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Filtrar log'), { target: { value: 'kick' } });
    expect(screen.getByTestId('log-lines')).not.toHaveTextContent('registrado');

    fireEvent.click(screen.getByRole('tab', { name: 'App do professor' }));
    fireEvent.change(screen.getByLabelText('Filtrar log'), { target: { value: '' } });
    await waitFor(() => expect(screen.getByTestId('log-lines')).toHaveTextContent('WebRTC Publisher'));
    expect(apiMock.logs).toHaveBeenCalledWith('jwt', 'app', 0);

    fireEvent.click(screen.getByRole('button', { name: 'Baixar log' }));
    expect(downloadMock).toHaveBeenCalledWith('jwt', '/api/logs/export?source=app', 'log-app.txt');
  });
});

