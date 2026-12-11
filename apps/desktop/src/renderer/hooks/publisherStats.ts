/**
 * Estatísticas de envio de vídeo do professor no log do app (059/RF-5903). A cada amostra, uma linha por camada
 * (`rid`) com resolução, FPS enviado, taxa, motivo de limitação de qualidade e encoder. O prefixo
 * `[WebRTC Publisher]` faz a linha ir para o `mlab-main.log` (windowLog, 058/RF-5835), que o painel mostra.
 */

/** Intervalo entre amostras de envio, em ms. */
export const SENDER_STATS_INTERVAL_MS = 10_000;

export interface SenderVideoStats {
  rid: string;
  width: number | null;
  height: number | null;
  fps: number | null;
  framesEncoded: number | null;
  bitrateBps: number | null;
  limit: string;
  encoder: string;
}

/** Bytes enviados e instante da amostra anterior, por camada, para calcular a taxa. */
export type SenderStatsHistory = Map<string, { bytesSent: number; timestamp: number }>;

type StatsEntry = Record<string, unknown>;

function num(value: unknown): number | null {
  return typeof value === 'number' && Number.isFinite(value) ? value : null;
}

function text(value: unknown, fallback: string): string {
  return typeof value === 'string' && value ? value : fallback;
}

/**
 * Extrai as estatísticas de envio de vídeo de um `RTCStatsReport` (`outbound-rtp`, `kind=video`), uma por camada.
 * Atualiza `history` para a próxima amostra calcular a taxa.
 */
export function collectSenderStats(
  report: { forEach: (cb: (entry: StatsEntry) => void) => void },
  history: SenderStatsHistory
): SenderVideoStats[] {
  const result: SenderVideoStats[] = [];
  report.forEach((entry) => {
    if (entry.type !== 'outbound-rtp' || (entry.kind ?? entry.mediaType) !== 'video') return;
    const rid = text(entry.rid, '-');
    const bytesSent = num(entry.bytesSent);
    const timestamp = num(entry.timestamp);

    let bitrateBps: number | null = null;
    const previous = history.get(rid);
    if (previous && bytesSent !== null && timestamp !== null && timestamp > previous.timestamp) {
      const deltaBytes = bytesSent - previous.bytesSent;
      if (deltaBytes >= 0) {
        bitrateBps = Math.round((deltaBytes * 8 * 1000) / (timestamp - previous.timestamp));
      }
    }
    if (bytesSent !== null && timestamp !== null) {
      history.set(rid, { bytesSent, timestamp });
    }

    result.push({
      rid,
      width: num(entry.frameWidth),
      height: num(entry.frameHeight),
      fps: num(entry.framesPerSecond),
      framesEncoded: num(entry.framesEncoded),
      bitrateBps,
      limit: text(entry.qualityLimitationReason, 'none'),
      encoder: text(entry.encoderImplementation, '?'),
    });
  });
  // Ordem estável: camada maior primeiro (f, h, q), depois sem rid.
  const order = ['f', 'h', 'q', '-'];
  return result.sort((a, b) => order.indexOf(a.rid) - order.indexOf(b.rid));
}

/** Formata uma amostra numa linha do log. */
export function formatSenderStats(stats: SenderVideoStats): string {
  const resolution = stats.width !== null && stats.height !== null ? `${stats.width}x${stats.height}` : '?x?';
  const fps = stats.fps !== null ? `${Math.round(stats.fps)}fps` : '?fps';
  const rate = stats.bitrateBps !== null ? `${(stats.bitrateBps / 1_000_000).toFixed(1).replace('.', ',')}Mbps` : '?Mbps';
  const frames = stats.framesEncoded !== null ? ` quadros=${stats.framesEncoded}` : '';
  return `[WebRTC Publisher] envio rid=${stats.rid} ${resolution} ${fps} ${rate} limit=${stats.limit} enc=${stats.encoder}${frames}`;
}

/** Amostras seguidas (10 s cada) com a camada f sem dar conta para desligar a camada h (059/C-5902). */
export const CPU_FALLBACK_SAMPLES = 3;

/** FPS que a captura entrega ao encoder (`media-source` de vídeo), ou null sem a estatística. */
export function collectSourceFps(report: { forEach: (cb: (entry: StatsEntry) => void) => void }): number | null {
  let fps: number | null = null;
  report.forEach((entry) => {
    if (entry.type === 'media-source' && (entry.kind ?? entry.mediaType) === 'video') {
      fps = num(entry.framesPerSecond) ?? fps;
    }
  });
  return fps;
}

/**
 * Conta as amostras seguidas em que a camada f não dá conta (059/C-5902): o Chrome limita a qualidade pela CPU, ou
 * envia menos de 90% do FPS escolhido enquanto a captura entrega pelo menos 90% dele. Com a tela parada a captura
 * entrega poucos quadros, e o FPS enviado baixo não conta. Qualquer amostra boa zera a contagem.
 */
export function nextCpuStrikes(
  strikes: number,
  stats: SenderVideoStats[],
  targetFps: number,
  sourceFps: number | null
): number {
  const top = stats.find((s) => s.rid === 'f');
  if (!top) return 0;
  const limitedByCpu = top.limit === 'cpu';
  const sourceMoving = sourceFps !== null && sourceFps >= 0.9 * targetFps;
  const slow = sourceMoving && top.fps !== null && top.fps < 0.9 * targetFps;
  return limitedByCpu || slow ? strikes + 1 : 0;
}
