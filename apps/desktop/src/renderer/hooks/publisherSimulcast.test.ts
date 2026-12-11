import { act, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  addPublisherVideo,
  buildVideoSenderParameters,
  enforceHighBitrateSDP,
  simulcastLayers,
  useWebRTCPublisher,
} from './useWebRTCPublisher';
import { collectSourceFps, CPU_FALLBACK_SAMPLES, nextCpuStrikes, type SenderVideoStats } from './publisherStats';

// Professor publica 3 camadas (059/T5909, RF-5910, C-5901, C-5902).

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

const SDP =
  'v=0\r\n' +
  'm=video 9 UDP/TLS/RTP/SAVPF 96\r\n' +
  'a=rtpmap:96 VP8/90000\r\n' +
  'a=rid:q send\r\na=rid:h send\r\na=rid:f send\r\na=simulcast:send q;h;f\r\n';

describe('perfis das camadas (C-5901)', () => {
  it('60 FPS: f igual à publicação de antes (1080p, 60 FPS, 6 Mbps), h 720p60 e q 360p30', () => {
    expect(simulcastLayers(60)).toEqual([
      { rid: 'q', scaleResolutionDownBy: 3, maxBitrate: 600_000, maxFramerate: 30 },
      { rid: 'h', scaleResolutionDownBy: 1.5, maxBitrate: 2_500_000, maxFramerate: 60 },
      { rid: 'f', scaleResolutionDownBy: 1, maxBitrate: 6_000_000, maxFramerate: 60 },
    ]);
  });

  it('30 FPS: f igual à publicação de antes (1080p, 30 FPS, 4 Mbps)', () => {
    expect(simulcastLayers(30)).toEqual([
      { rid: 'q', scaleResolutionDownBy: 3, maxBitrate: 500_000, maxFramerate: 30 },
      { rid: 'h', scaleResolutionDownBy: 1.5, maxBitrate: 1_500_000, maxFramerate: 30 },
      { rid: 'f', scaleResolutionDownBy: 1, maxBitrate: 4_000_000, maxFramerate: 30 },
    ]);
  });
});

describe('buildVideoSenderParameters', () => {
  it('em simulcast aplica o perfil de cada camada e mantém a camada desligada', () => {
    const params = {
      encodings: [{ rid: 'q' }, { rid: 'h', active: false }, { rid: 'f' }],
    } as unknown as RTCRtpSendParameters;
    const out = buildVideoSenderParameters(params, 60, true);
    expect(out.encodings[2]).toMatchObject({ rid: 'f', maxBitrate: 6_000_000, maxFramerate: 60, scaleResolutionDownBy: 1 });
    expect(out.encodings[1]).toMatchObject({ rid: 'h', active: false, maxBitrate: 2_500_000, scaleResolutionDownBy: 1.5 });
    expect(out.encodings[0]).toMatchObject({ rid: 'q', maxBitrate: 600_000, maxFramerate: 30, scaleResolutionDownBy: 3 });
    expect((out as any).degradationPreference).toBe('maintain-resolution');

    // A troca 60 → 30 FPS reaplica as 3 camadas.
    const at30 = buildVideoSenderParameters(out, 30, true);
    expect(at30.encodings.map((e) => e.maxBitrate)).toEqual([500_000, 1_500_000, 4_000_000]);
    expect(at30.encodings[1].active).toBe(false);
  });

  it('numa camada só, é a publicação de antes do simulcast', () => {
    const out = buildVideoSenderParameters({ encodings: [] } as unknown as RTCRtpSendParameters, 60, false);
    expect(out.encodings).toHaveLength(1);
    expect(out.encodings[0]).toMatchObject({ maxBitrate: 6_000_000, maxFramerate: 60, scaleResolutionDownBy: 1 });
  });
});

describe('enforceHighBitrateSDP em simulcast', () => {
  it('soma as camadas no b=AS/TIAS e deixa no fmtp só a taxa inicial da f', () => {
    const out = enforceHighBitrateSDP(SDP, 6000, 60, true);
    expect(out).toContain('b=AS:9100\r\nb=TIAS:9100000\r\n');
    expect(out).toContain('a=fmtp:96 x-google-start-bitrate=6000\r\n');
    expect(out).not.toContain('x-google-min-bitrate');
    expect(out).not.toContain('x-google-max-bitrate');
    expect(out).not.toContain('max-fr');
    expect(out).toContain('a=simulcast:send q;h;f');

    expect(enforceHighBitrateSDP(SDP, 4000, 30, true)).toContain('b=AS:6000\r\nb=TIAS:6000000\r\n');
  });

  it('sem simulcast, continua como antes', () => {
    const out = enforceHighBitrateSDP(SDP, 6000, 60);
    expect(out).toContain('b=AS:6000\r\n');
    expect(out).toContain('x-google-min-bitrate=4500;x-google-start-bitrate=6000;x-google-max-bitrate=7500;max-fr=60');
  });
});

function fakePeerConnection(encodingsCount: number | 'throw') {
  const addTrack = vi.fn();
  const addTransceiver = vi.fn().mockImplementation((_track, init) => {
    if (encodingsCount === 'throw') throw new Error('sem simulcast');
    return {
      sender: { getParameters: () => ({ encodings: init.sendEncodings.slice(0, encodingsCount) }) },
    };
  });
  return { pc: { addTrack, addTransceiver } as unknown as RTCPeerConnection, addTrack, addTransceiver };
}

describe('addPublisherVideo (RF-5910)', () => {
  const track = { kind: 'video' } as MediaStreamTrack;
  const stream = new MediaStream();

  it('publica as 3 camadas, da menor para a maior', () => {
    vi.spyOn(console, 'info').mockImplementation(() => {});
    const { pc, addTrack, addTransceiver } = fakePeerConnection(3);
    expect(addPublisherVideo(pc, track, stream, 60)).toBe(true);
    const init = addTransceiver.mock.calls[0][1];
    expect(init.direction).toBe('sendonly');
    expect(init.streams).toEqual([stream]);
    expect(init.sendEncodings.map((e: RTCRtpEncodingParameters) => e.rid)).toEqual(['q', 'h', 'f']);
    expect(addTrack).not.toHaveBeenCalled();
  });

  it('com o simulcast recusado, publica numa camada só pelo addTrack', () => {
    vi.spyOn(console, 'warn').mockImplementation(() => {});
    const { pc, addTrack } = fakePeerConnection('throw');
    expect(addPublisherVideo(pc, track, stream, 60)).toBe(false);
    expect(addTrack).toHaveBeenCalledWith(track, stream);
  });

  it('com menos de 3 camadas aceitas, segue como camada única', () => {
    vi.spyOn(console, 'info').mockImplementation(() => {});
    const { pc, addTrack } = fakePeerConnection(1);
    expect(addPublisherVideo(pc, track, stream, 30)).toBe(false);
    expect(addTrack).not.toHaveBeenCalled();
  });
});

function sample(rid: string, fps: number | null, limit = 'none'): SenderVideoStats {
  return { rid, width: 1920, height: 1080, fps, framesEncoded: 0, bitrateBps: 0, limit, encoder: 'libvpx' };
}

describe('fallback de CPU (C-5902)', () => {
  it('conta amostras seguidas com a f limitada pela CPU ou lenta com a tela em movimento', () => {
    expect(nextCpuStrikes(0, [sample('f', 60, 'cpu')], 60, 60)).toBe(1);
    expect(nextCpuStrikes(1, [sample('f', 50)], 60, 60)).toBe(2);
    expect(nextCpuStrikes(2, [sample('f', 59)], 60, 60)).toBe(0);
  });

  it('não conta o FPS baixo com a tela parada nem sem a camada f', () => {
    expect(nextCpuStrikes(2, [sample('f', 3)], 60, 4)).toBe(0);
    expect(nextCpuStrikes(2, [sample('f', 3)], 60, null)).toBe(0);
    expect(nextCpuStrikes(2, [sample('-', 3, 'cpu')], 60, 60)).toBe(0);
  });

  it('lê o FPS da captura no media-source de vídeo', () => {
    const report = {
      forEach: (cb: (entry: Record<string, unknown>) => void) =>
        [
          { type: 'media-source', kind: 'audio', framesPerSecond: 99 },
          { type: 'media-source', kind: 'video', framesPerSecond: 58 },
        ].forEach(cb),
    };
    expect(collectSourceFps(report)).toBe(58);
  });

  it('desliga a camada h depois de 3 amostras seguidas com a CPU no limite', async () => {
    vi.useFakeTimers();
    vi.spyOn(console, 'info').mockImplementation(() => {});
    vi.spyOn(console, 'log').mockImplementation(() => {});

    const encodings = [{ rid: 'q' }, { rid: 'h' }, { rid: 'f' }] as RTCRtpEncodingParameters[];
    const setParameters = vi.fn().mockResolvedValue(undefined);
    const sender = {
      track: { kind: 'video' },
      getParameters: () => ({ encodings: encodings.map((e) => ({ ...e })) }),
      setParameters,
    };
    const stats = new Map<string, Record<string, unknown>>([
      ['f', { type: 'outbound-rtp', kind: 'video', rid: 'f', framesPerSecond: 45, qualityLimitationReason: 'cpu', timestamp: 1, bytesSent: 1 }],
      ['src', { type: 'media-source', kind: 'video', framesPerSecond: 60 }],
    ]);
    const OriginalPC = globalThis.RTCPeerConnection;
    let created: any = null;
    // @ts-ignore
    globalThis.RTCPeerConnection = class extends (OriginalPC as any) {
      iceConnectionState = 'connected';
      addTransceiver = vi.fn().mockReturnValue({ sender: { getParameters: () => ({ encodings }) } });
      getSenders = vi.fn().mockReturnValue([sender]);
      getStats = vi.fn().mockResolvedValue(stats);
      constructor() {
        super();
        created = this;
      }
    };
    try {
      const stream = new MediaStream();
      const { result } = renderHook(() =>
        useWebRTCPublisher({ roomId: 'sala-cpu', stream, token: 'tok', wsUrl: 'ws://127.0.0.1:8080/x', targetFps: 60 })
      );
      await act(async () => {
        await result.current.startPublishing(stream);
      });
      expect(created.addTransceiver).toHaveBeenCalled();
      setParameters.mockClear();

      // A conexão fica connected e as amostras de 10 s começam.
      await act(async () => {
        created.oniceconnectionstatechange?.();
      });
      for (let i = 0; i < CPU_FALLBACK_SAMPLES - 1; i++) {
        await act(async () => {
          await vi.advanceTimersByTimeAsync(10_000);
        });
      }
      expect(setParameters).not.toHaveBeenCalled();
      await act(async () => {
        await vi.advanceTimersByTimeAsync(10_000);
      });

      expect(setParameters).toHaveBeenCalledTimes(1);
      const [params] = setParameters.mock.calls[0];
      expect(params.encodings.find((e: RTCRtpEncodingParameters) => e.rid === 'h').active).toBe(false);
      expect(params.encodings.find((e: RTCRtpEncodingParameters) => e.rid === 'f').active).not.toBe(false);
      expect(console.info).toHaveBeenCalledWith('[WebRTC Publisher] CPU no limite: camada h desligada até a próxima publicação');

      // Não desliga de novo nas amostras seguintes.
      await act(async () => {
        await vi.advanceTimersByTimeAsync(30_000);
      });
      expect(setParameters).toHaveBeenCalledTimes(1);
    } finally {
      globalThis.RTCPeerConnection = OriginalPC;
    }
  });
});
