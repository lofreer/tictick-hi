import { describe, expect, it } from "vitest";

import type { ChartCandle } from "@/types/app";
import { calculateIndicator } from "./researchIndicators";

function candle(minute: number, close: number, isClosed = true): ChartCandle {
  return { time: minute * 60, open: close, high: close, low: close, close, volume: 0, isClosed };
}

describe("research indicators", () => {
  it("seeds EMA from its initial average and starts a fresh warmup after a gap or open candle", () => {
    const candles = [
      candle(0, 3), candle(1, 6), candle(2, 9), candle(4, 12),
      candle(5, 15, false), candle(6, 18), candle(7, 21),
    ];
    expect(calculateIndicator(candles, "1m", 2, "ema")).toEqual([
      { time: 0 }, { time: 60, value: 4.5 }, { time: 120, value: 7.5 }, { time: 240 },
      { time: 300 }, { time: 360 }, { time: 420, value: 19.5 },
    ]);
  });

  it("uses Wilder smoothing and treats a flat series as neutral", () => {
    const rising = [candle(0, 10), candle(1, 12), candle(2, 14), candle(3, 12)];
    expect(calculateIndicator(rising, "1m", 2, "rsi")).toEqual([
      { time: 0 }, { time: 60 }, { time: 120, value: 100 }, { time: 180, value: 50 },
    ]);
    expect(calculateIndicator([candle(0, 10), candle(1, 10), candle(2, 10)], "1m", 2, "rsi").at(-1)?.value).toBe(50);
  });
});
