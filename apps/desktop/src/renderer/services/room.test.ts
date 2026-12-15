import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { setJoinPolicy } from './room';

// 062-entrada-sem-matricula (ADR 0016, RF-6202): rota do professor dono que liga ou desliga a entrada sem matrícula.
describe('setJoinPolicy', () => {
  const fetchMock = vi.fn();

  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal('fetch', fetchMock);
    sessionStorage.setItem('professor_token', 'jwt-prof');
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    sessionStorage.clear();
  });

  it('faz o PUT com o token do professor e o valor pedido', async () => {
    fetchMock.mockResolvedValue({ ok: true, json: async () => ({ student_id_required: false }) });

    await expect(setJoinPolicy('room-062', false)).resolves.toEqual({ student_id_required: false });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe('http://localhost:8080/rooms/room-062/join-policy');
    expect(init.method).toBe('PUT');
    expect(init.headers.Authorization).toBe('Bearer jwt-prof');
    expect(JSON.parse(init.body)).toEqual({ student_id_required: false });
  });

  it('lança erro quando o servidor recusa', async () => {
    fetchMock.mockResolvedValue({ ok: false, status: 403, json: async () => ({}) });
    await expect(setJoinPolicy('room-062', true)).rejects.toThrow(/403/);
  });
});
