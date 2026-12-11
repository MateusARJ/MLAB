import type { OpsAuditEvent, OpsLogLine, OpsRoom, OpsRoomDetail } from '@mlab/types';

/**
 * Cliente da API do painel de diagnóstico (contracts/ops-api.md). O painel roda sob um caminho aleatório: o primeiro
 * segmento da URL é a base de todas as chamadas. O token de cadastro tem 43 caracteres e o caminho do painel, 22
 * (RF-5802, RF-5804): é assim que a página sabe se está no cadastro ou no painel.
 */

export type OpsMode = 'setup' | 'panel';

export function currentBase(pathname: string = window.location.pathname): { base: string; mode: OpsMode } {
  const seg = pathname.split('/')[1] ?? '';
  return { base: `/${seg}`, mode: seg.length === 43 ? 'setup' : 'panel' };
}

/** Erro da API; `session` indica que a sessão não vale mais (a resposta não veio da API do painel). */
export class OpsApiError extends Error {
  constructor(
    public status: number,
    message: string,
    public field?: string,
    public session = false
  ) {
    super(message);
  }
}

interface RequestOptions {
  method?: string;
  body?: unknown;
  token?: string;
}

async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const { base } = currentBase();
  const headers: Record<string, string> = {};
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json';
  if (opts.token) headers.Authorization = `Bearer ${opts.token}`;
  const res = await fetch(`${base}${path}`, {
    method: opts.method ?? 'GET',
    headers,
    body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
    cache: 'no-store',
  });
  if (res.status === 204) return undefined as T;
  const isJson = (res.headers.get('Content-Type') || '').includes('application/json');
  if (!isJson) {
    // Sem sessão válida, o servidor responde como uma página inexistente (RF-5810).
    throw new OpsApiError(res.status, 'Sua sessão terminou. Entre de novo.', undefined, true);
  }
  const data = await res.json();
  if (!res.ok) {
    throw new OpsApiError(res.status, data?.error || 'Não foi possível concluir a ação.', data?.field);
  }
  return data as T;
}

export interface Session {
  token: string;
  expiresAt: string;
}

export const opsApi = {
  setup: (name: string, password: string, pin: string) =>
    request<{ panel_path: string }>('/api/setup', { method: 'POST', body: { name, password, pin } }),
  login: (name: string, password: string) =>
    request<{ pre_token: string; expires_in: number }>('/api/login', { method: 'POST', body: { name, password } }),
  pin: (preToken: string, pin: string) =>
    request<{ token: string; expires_at: string }>('/api/pin', { method: 'POST', body: { pre_token: preToken, pin } }),

  rooms: (token: string) => request<{ rooms: OpsRoom[] }>('/api/rooms', { token }),
  room: (token: string, roomId: string) => request<OpsRoomDetail>(`/api/rooms/${encodeURIComponent(roomId)}`, { token }),
  audit: (token: string, roomId: string) =>
    request<{ events: OpsAuditEvent[] }>(`/api/rooms/${encodeURIComponent(roomId)}/audit`, { token }),
  logs: (token: string, source: 'backend' | 'app', after: number) =>
    request<{ lines: OpsLogLine[]; last: number }>(`/api/logs?source=${source}&after=${after}`, { token }),

  kick: (token: string, roomId: string, pid: string, ban: boolean) =>
    request<void>(`/api/rooms/${encodeURIComponent(roomId)}/participants/${encodeURIComponent(pid)}/kick`, {
      method: 'POST',
      body: { ban },
      token,
    }),
  mute: (token: string, roomId: string, pid: string, minutes: number) =>
    request<void>(`/api/rooms/${encodeURIComponent(roomId)}/participants/${encodeURIComponent(pid)}/mute`, {
      method: 'POST',
      body: { minutes },
      token,
    }),
  unmute: (token: string, roomId: string, pid: string) =>
    request<void>(`/api/rooms/${encodeURIComponent(roomId)}/participants/${encodeURIComponent(pid)}/mute`, {
      method: 'DELETE',
      token,
    }),
  ban: (token: string, roomId: string, target: { student_id?: string; ip?: string }) =>
    request<void>(`/api/rooms/${encodeURIComponent(roomId)}/bans`, { method: 'POST', body: target, token }),
  unban: (token: string, roomId: string, target: { student_id?: string; ip?: string }) =>
    request<void>(`/api/rooms/${encodeURIComponent(roomId)}/bans`, { method: 'DELETE', body: target, token }),
  deleteMessage: (token: string, roomId: string, messageId: string) =>
    request<void>(`/api/rooms/${encodeURIComponent(roomId)}/messages/${encodeURIComponent(messageId)}`, {
      method: 'DELETE',
      token,
    }),
  lock: (token: string, roomId: string, locked: boolean) =>
    request<void>(`/api/rooms/${encodeURIComponent(roomId)}/lock`, { method: 'POST', body: { locked }, token }),
  chatPause: (token: string, roomId: string, paused: boolean) =>
    request<void>(`/api/rooms/${encodeURIComponent(roomId)}/chat-pause`, { method: 'POST', body: { paused }, token }),
  notice: (token: string, roomId: string, text: string) =>
    request<void>(`/api/rooms/${encodeURIComponent(roomId)}/notice`, { method: 'POST', body: { text }, token }),
};

/** Baixa um arquivo da API (exportação e log) com o JWT no header e salva na máquina (RF-5818, RF-5838). */
export async function downloadFile(token: string, path: string, fallbackName: string): Promise<void> {
  const { base } = currentBase();
  const res = await fetch(`${base}${path}`, { headers: { Authorization: `Bearer ${token}` }, cache: 'no-store' });
  const disposition = res.headers.get('Content-Disposition') || '';
  if (!res.ok || !disposition.includes('attachment')) {
    throw new OpsApiError(res.status, 'Não foi possível baixar o arquivo.', undefined, !disposition);
  }
  const name = /filename="([^"]+)"/.exec(disposition)?.[1] || fallbackName;
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
