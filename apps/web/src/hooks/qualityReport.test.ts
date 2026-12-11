import { describe, expect, it } from 'vitest';
import { buildQualityReport } from './qualityReport';

// quality-report do aluno (059/T5910, RF-5913, C-5910).

function report(entries: Record<string, unknown>[]) {
  return { forEach: (cb: (entry: Record<string, unknown>) => void) => entries.forEach(cb) };
}

const inbound = {
  type: 'inbound-rtp',
  kind: 'video',
  framesPerSecond: 57.4,
  framesReceived: 18234,
  framesDecoded: 18210,
  framesDropped: 12,
  freezeCount: 2,
  packetsLost: 31,
  packetsReceived: 120443,
  frameWidth: 1920,
  frameHeight: 1080,
};

describe('buildQualityReport', () => {
  it('lê os campos do inbound-rtp de vídeo, como inteiros', () => {
    expect(
      buildQualityReport(report([{ type: 'inbound-rtp', kind: 'audio', packetsLost: 999, framesDecoded: 5 }, inbound]))
    ).toEqual({
      fps: 57,
      frames_received: 18234,
      frames_decoded: 18210,
      frames_dropped: 12,
      freeze_count: 2,
      packets_lost: 31,
      packets_received: 120443,
      width: 1920,
      height: 1080,
    });
  });

  it('mantém cada valor na faixa que o servidor aceita', () => {
    const out = buildQualityReport(
      report([{ ...inbound, framesPerSecond: 240, packetsLost: -3, frameWidth: 10_000, framesDropped: 2 ** 40 }])
    );
    expect(out).toMatchObject({ fps: 120, packets_lost: 0, width: 7680, frames_dropped: 2 ** 31 });
  });

  it('campo que o navegador não informa vai como zero', () => {
    const { freezeCount: _f, framesPerSecond: _p, ...rest } = inbound;
    expect(buildQualityReport(report([rest]))).toMatchObject({ freeze_count: 0, fps: 0 });
  });

  it('sem vídeo, ou antes do primeiro quadro decodificado, não há relatório', () => {
    expect(buildQualityReport(report([{ type: 'inbound-rtp', kind: 'audio', framesDecoded: 1 }]))).toBeNull();
    expect(buildQualityReport(report([{ ...inbound, framesDecoded: 0 }]))).toBeNull();
  });
});
