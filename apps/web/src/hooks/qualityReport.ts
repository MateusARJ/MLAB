import type { QualityReportPayload } from '@mlab/types';

/**
 * quality-report do aluno (059/RF-5913): o que o navegador recebe e decodifica, lido do `inbound-rtp` de vídeo. A SFU
 * usa o relatório para escolher a camada só deste aluno (RF-5912). Os valores vão como inteiros não negativos nas
 * faixas que o servidor aceita (C-5910): FPS em 0–120, resolução em 0–7680 e contadores até 2³¹.
 */

/** Intervalo entre relatórios, em ms. */
export const QUALITY_REPORT_INTERVAL_MS = 2_000;

const MAX_FPS = 120;
const MAX_DIMENSION = 7680;
const MAX_COUNTER = 2 ** 31;

type StatsEntry = Record<string, unknown>;

function clampInt(value: unknown, max: number): number {
  if (typeof value !== 'number' || !Number.isFinite(value) || value < 0) return 0;
  return Math.min(Math.round(value), max);
}

/**
 * Monta o relatório a partir de um `RTCStatsReport`. Sem vídeo recebido, ou antes do primeiro quadro decodificado,
 * devolve null: um FPS zero antes de o vídeo começar faria a SFU descer o aluno à toa.
 */
export function buildQualityReport(report: {
  forEach: (cb: (entry: StatsEntry) => void) => void;
}): QualityReportPayload | null {
  let video: StatsEntry | null = null;
  report.forEach((entry) => {
    if (entry.type === 'inbound-rtp' && (entry.kind ?? entry.mediaType) === 'video') {
      video = entry;
    }
  });
  const inbound = video as StatsEntry | null;
  if (!inbound || !(typeof inbound.framesDecoded === 'number' && inbound.framesDecoded > 0)) return null;
  return {
    fps: clampInt(inbound.framesPerSecond, MAX_FPS),
    frames_received: clampInt(inbound.framesReceived, MAX_COUNTER),
    frames_decoded: clampInt(inbound.framesDecoded, MAX_COUNTER),
    frames_dropped: clampInt(inbound.framesDropped, MAX_COUNTER),
    freeze_count: clampInt(inbound.freezeCount, MAX_COUNTER),
    packets_lost: clampInt(inbound.packetsLost, MAX_COUNTER),
    packets_received: clampInt(inbound.packetsReceived, MAX_COUNTER),
    width: clampInt(inbound.frameWidth, MAX_DIMENSION),
    height: clampInt(inbound.frameHeight, MAX_DIMENSION),
  };
}
