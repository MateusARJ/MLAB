import { describe, expect, it } from 'vitest';
import { collectSenderStats, formatSenderStats, type SenderStatsHistory } from './publisherStats';

function report(entries: Record<string, unknown>[]) {
  return { forEach: (cb: (entry: Record<string, unknown>) => void) => entries.forEach(cb) };
}

describe('publisherStats (059/RF-5903)', () => {
  it('extrai uma linha por camada de vídeo e ignora áudio e outros tipos', () => {
    const history: SenderStatsHistory = new Map();
    const stats = collectSenderStats(
      report([
        { type: 'outbound-rtp', kind: 'audio', bytesSent: 10, timestamp: 1000 },
        { type: 'candidate-pair', bytesSent: 99, timestamp: 1000 },
        { type: 'outbound-rtp', kind: 'video', rid: 'q', frameWidth: 640, frameHeight: 360, framesPerSecond: 30, timestamp: 1000, bytesSent: 0 },
        { type: 'outbound-rtp', kind: 'video', rid: 'f', frameWidth: 1920, frameHeight: 1080, framesPerSecond: 59.6, framesEncoded: 1200, qualityLimitationReason: 'none', encoderImplementation: 'libvpx', timestamp: 1000, bytesSent: 0 },
      ]),
      history
    );

    expect(stats.map((s) => s.rid)).toEqual(['f', 'q']);
    expect(stats[0]).toMatchObject({ width: 1920, height: 1080, fps: 59.6, framesEncoded: 1200, limit: 'none', encoder: 'libvpx', bitrateBps: null });
  });

  it('calcula a taxa pela diferença de bytes entre amostras', () => {
    const history: SenderStatsHistory = new Map();
    collectSenderStats(report([{ type: 'outbound-rtp', kind: 'video', bytesSent: 1_000_000, timestamp: 10_000 }]), history);
    const [second] = collectSenderStats(
      report([{ type: 'outbound-rtp', kind: 'video', bytesSent: 8_500_000, timestamp: 20_000 }]),
      history
    );

    expect(second.rid).toBe('-');
    expect(second.bitrateBps).toBe(6_000_000);
  });

  it('não inventa taxa quando o contador recua (conexão nova)', () => {
    const history: SenderStatsHistory = new Map([['-', { bytesSent: 5_000, timestamp: 1_000 }]]);
    const [stats] = collectSenderStats(report([{ type: 'outbound-rtp', kind: 'video', bytesSent: 100, timestamp: 2_000 }]), history);
    expect(stats.bitrateBps).toBeNull();
  });

  it('formata a linha com o prefixo gravado no log do app', () => {
    expect(
      formatSenderStats({ rid: 'f', width: 1920, height: 1080, fps: 59.6, framesEncoded: 1200, bitrateBps: 5_800_000, limit: 'cpu', encoder: 'libvpx' })
    ).toBe('[WebRTC Publisher] envio rid=f 1920x1080 60fps 5,8Mbps limit=cpu enc=libvpx quadros=1200');
    expect(
      formatSenderStats({ rid: '-', width: null, height: null, fps: null, framesEncoded: null, bitrateBps: null, limit: 'none', encoder: '?' })
    ).toBe('[WebRTC Publisher] envio rid=- ?x? ?fps ?Mbps limit=none enc=?');
  });
});
