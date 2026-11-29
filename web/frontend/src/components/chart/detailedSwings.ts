import type { ChartCandle, ChartMarker } from "@/types/app";
import { nextMarketCandleTime } from "@/utils/marketIntervals";

const atrPeriod = 14;
const reversalMultiple = 2.25;
const minimumReversal = 0.0075;
const minimumBarsBetweenSwings = 4;

type Candidate = { candle: ChartCandle; threshold: number; index: number };
type ConfirmedSwing = ChartMarker & { confirmedAt: number };

export function calculateDetailedSwings(candles: readonly ChartCandle[], interval: string): ConfirmedSwing[] {
  const swings: ConfirmedSwing[] = [];
  let previous: ChartCandle | undefined;
  let candidate: Candidate | undefined;
  let seekingHigh = true;
  let count = 0;
  let lastSwingIndex = -Infinity;
  let atr = 0;

  for (const candle of candles) {
    if (candle.isClosed === false || (previous && candle.time !== nextMarketCandleTime(previous.time, interval))) {
      previous = candidate = undefined;
      count = atr = 0;
      lastSwingIndex = -Infinity;
      if (candle.isClosed === false) continue;
    }

    const range = previous
      ? Math.max(candle.high - candle.low, Math.abs(candle.high - previous.close), Math.abs(candle.low - previous.close))
      : candle.high - candle.low;
    count++;
    atr += count <= atrPeriod ? range / atrPeriod : (range - atr) / atrPeriod;

    if (count >= atrPeriod && previous && count - lastSwingIndex >= minimumBarsBetweenSwings) {
      const threshold = Math.max(atr * reversalMultiple, candle.close * minimumReversal);
      if (!candidate) {
        if (lastSwingIndex === -Infinity) seekingHigh = candle.close >= previous.close;
        candidate = { candle, threshold, index: count };
      } else {
        const extreme = seekingHigh ? candidate.candle.high : candidate.candle.low;
        const extendsSwing = seekingHigh ? candle.high > extreme : candle.low < extreme;
        const reversal = seekingHigh ? extreme - candle.close : candle.close - extreme;
        if (extendsSwing) {
          // An OHLC bar cannot establish whether its new extreme or reversal occurred first.
          candidate = { candle, threshold, index: count };
        } else if (reversal >= candidate.threshold) {
          swings.push({
            time: candidate.candle.time,
            confirmedAt: nextMarketCandleTime(candle.time, interval),
            position: seekingHigh ? "aboveBar" : "belowBar",
            shape: seekingHigh ? "arrowDown" : "arrowUp",
            color: seekingHigh ? "#f6465d" : "#0ecb81",
            size: 1,
          });
          lastSwingIndex = candidate.index;
          seekingHigh = !seekingHigh;
          candidate = count - lastSwingIndex >= minimumBarsBetweenSwings
            ? { candle, threshold, index: count }
            : undefined;
        }
      }
    }
    previous = candle;
  }

  return swings;
}
