import type { ChartCandle } from "@/types/app";

export type ResearchIndicators = {
  interval: string;
  fastEMA: number | null;
  slowEMA: number | null;
  rsi: number | null;
};

type IndicatorPoint = { time: number; value?: number };
type IndicatorKind = "ema" | "rsi";

const secondsPerUnit: Record<string, number> = { m: 60, h: 3600, d: 86400 };

export function calculateIndicator(
  candles: readonly ChartCandle[],
  interval: string,
  period: number,
  kind: IndicatorKind,
): IndicatorPoint[] {
  const step = Number(interval.slice(0, -1)) * secondsPerUnit[interval.slice(-1)];
  if (!Number.isInteger(period) || period < 2 || !step) return [];

  const weight = 2 / (period + 1);
  let previous: ChartCandle | undefined;
  let count = 0;
  let ema = 0;
  let gain = 0;
  let loss = 0;

  return candles.map((candle) => {
    if (!previous || candle.time - previous.time !== step) {
      count = 0;
      ema = gain = loss = 0;
      previous = undefined;
    }
    if (candle.isClosed === false) {
      previous = undefined;
      return { time: candle.time };
    }
    count++;
    const change = previous ? candle.close - previous.close : 0;
    previous = candle;
    if (kind === "ema") {
      ema = count <= period ? ema + candle.close / period : ema + (candle.close - ema) * weight;
      return count >= period ? { time: candle.time, value: ema } : { time: candle.time };
    }

    const up = Math.max(change, 0);
    const down = Math.max(-change, 0);
    if (count <= period + 1) {
      gain += up / period;
      loss += down / period;
    } else {
      gain += (up - gain) / period;
      loss += (down - loss) / period;
    }
    if (count <= period) return { time: candle.time };
    return { time: candle.time, value: gain + loss === 0 ? 50 : (100 * gain) / (gain + loss) };
  });
}
