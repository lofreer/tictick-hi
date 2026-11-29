import type { ChartCandle } from "@/types/app";
import { nextMarketCandleTime } from "@/utils/marketIntervals";

export const movingAveragePresets = [
  { key: "ma20", period: 20, color: "#0284c7" },
  { key: "ma60", period: 60, color: "#0d9488" },
  { key: "ma120", period: 120, color: "#db2777" },
  { key: "ma200", period: 200, color: "#ca8a04" },
] as const;

type MovingAverageKey = (typeof movingAveragePresets)[number]["key"];

export type ResearchIndicators = Partial<Record<MovingAverageKey, number | null>> & {
  interval: string;
  macd?: MACDPeriods | null;
  highLow?: boolean;
  rsi: number | null;
  previewLast?: boolean;
};

export type MACDPeriods = { fast: number; slow: number; signal: number };
export const defaultMACDPeriods: MACDPeriods = { fast: 12, slow: 26, signal: 9 };

export type IndicatorPoint = { time: number; value?: number };
type IndicatorKind = "ma" | "ema" | "rsi";

export function calculateIndicator(
  candles: readonly ChartCandle[],
  interval: string,
  period: number,
  kind: IndicatorKind,
  previewLast = false,
): IndicatorPoint[] {
  if (!Number.isInteger(period) || period < 2 || !(nextMarketCandleTime(0, interval) > 0)) return [];

  const weight = 2 / (period + 1);
  let previous: ChartCandle | undefined;
  let count = 0;
  let sum = 0;
  let ema = 0;
  let gain = 0;
  let loss = 0;

  return candles.map((candle, index) => {
    if (!previous || candle.time !== nextMarketCandleTime(previous.time, interval)) {
      count = 0;
      sum = ema = gain = loss = 0;
      previous = undefined;
    }
    if (candle.isClosed === false && !(previewLast && index === candles.length - 1)) {
      previous = undefined;
      return { time: candle.time };
    }
    count++;
    const change = previous ? candle.close - previous.close : 0;
    previous = candle;
    if (kind === "ma") {
      sum += candle.close;
      if (count > period) sum -= candles[index - period].close;
      return count >= period ? { time: candle.time, value: sum / period } : { time: candle.time };
    }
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

export function calculateMACD(candles: readonly ChartCandle[], interval: string, { fast, slow, signal }: MACDPeriods, previewLast = false) {
  if (fast >= slow || ![fast, slow, signal].every((period) => Number.isInteger(period) && period >= 2)) return [];
  const fastLine = calculateIndicator(candles, interval, fast, "ema", previewLast);
  const slowLine = calculateIndicator(candles, interval, slow, "ema", previewLast);
  const weight = 2 / (signal + 1);
  let count = 0;
  let average = 0;

  return slowLine.map(({ time, value: slowValue }, index) => {
    const fastValue = fastLine[index].value;
    if (fastValue === undefined || slowValue === undefined) {
      count = average = 0;
      return { time };
    }

    const macd = fastValue - slowValue;
    count++;
    average = count <= signal ? average + macd / signal : average + (macd - average) * weight;
    return count < signal ? { time, macd } : { time, macd, signal: average, histogram: macd - average };
  });
}
