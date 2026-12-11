import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useWebRTCPublisher } from './useWebRTCPublisher';

// Testes do hook do professor (059). Usa os mocks globais de WebSocket e RTCPeerConnection de src/test/setup.ts e
// guarda cada WebSocket criado, para simular mensagens do servidor.

const sockets: any[] = [];
const OriginalWebSocket = globalThis.WebSocket;

beforeEach(() => {
  sockets.length = 0;
  // @ts-ignore
  globalThis.WebSocket = class RecordingWebSocket extends (OriginalWebSocket as any) {
    url: string;
    constructor(url: string) {
      super();
      this.url = url;
      sockets.push(this);
    }
  };
  // @ts-ignore
  globalThis.WebSocket.OPEN = 1;
});

afterEach(() => {
  globalThis.WebSocket = OriginalWebSocket;
  vi.restoreAllMocks();
});

async function serverSends(ws: any, message: unknown) {
  await act(async () => {
    await ws.onmessage?.({ data: JSON.stringify(message) });
  });
}

describe('useWebRTCPublisher — renegociação pedida pelo servidor (059/RF-5905)', () => {
  it('refaz a publicação com a mesma captura e registra no log', async () => {
    const info = vi.spyOn(console, 'info').mockImplementation(() => {});
    const stream = new MediaStream();
    const { result } = renderHook(() =>
      useWebRTCPublisher({ roomId: 'sala-1', stream, token: 'tok', wsUrl: 'ws://127.0.0.1:8080/ws/rooms/sala-1/signal' })
    );

    await act(async () => {
      await result.current.startPublishing(stream);
    });
    expect(sockets).toHaveLength(1);

    await serverSends(sockets[0], { type: 'publisher-renegotiate', payload: { attempt: 1, reason: 'no-video' } });

    expect(sockets).toHaveLength(2);
    expect(sockets[0].close).toHaveBeenCalled();
    expect(info).toHaveBeenCalledWith(
      '[WebRTC Publisher] renegociação pedida pelo servidor: vídeo não chegou (tentativa 1)'
    );
  });

  it('aceita o pedido sem número de tentativa', async () => {
    const info = vi.spyOn(console, 'info').mockImplementation(() => {});
    const stream = new MediaStream();
    const { result } = renderHook(() =>
      useWebRTCPublisher({ roomId: 'sala-2', stream, token: 'tok', wsUrl: 'ws://127.0.0.1:8080/x' })
    );
    await act(async () => {
      await result.current.startPublishing(stream);
    });

    await serverSends(sockets[0], { type: 'publisher-renegotiate', payload: {} });

    expect(info).toHaveBeenCalledWith(
      '[WebRTC Publisher] renegociação pedida pelo servidor: vídeo não chegou (tentativa ?)'
    );
    expect(sockets).toHaveLength(2);
  });
});
