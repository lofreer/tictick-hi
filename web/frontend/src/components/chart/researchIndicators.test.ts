import { describe, expect, it } from "vitest";

import type { ChartCandle } from "@/types/app";
import { calculateIndicator, calculateMACD, movingAveragePresets } from "./researchIndicators";

function candle(minute: number, close: number, isClosed = true): ChartCandle {
  return { time: minute * 60, open: close, high: close, low: close, close, volume: 0, isClosed };
}

describe("research indicators", () => {
  it.each(movingAveragePresets)("uses a rolling closing-price average for MA $period", ({ period }) => {
    const candles = Array.from({ length: period + 1 }, (_, index) => candle(index, index + 1));
    candles.push(candle(period + 2, 10), candle(period + 3, 99, false), candle(period + 4, 20));
    const points = calculateIndicator(candles, "1m", period, "ma");
    expect(points[period - 2].value).toBeUndefined();
    expect(points[period - 1].value).toBe((period + 1) / 2);
    expect(points[period].value).toBe((period + 3) / 2);
    expect(points.slice(period + 1).map(({ value }) => value)).toEqual([undefined, undefined, undefined]);
  });

  it("previews the current daily candle without including it twice", () => {
    const bars = [candle(0, 10), candle(1440, 20), candle(2880, 30, false)];
    expect(calculateIndicator(bars, "1d", 2, "ma").at(-1)?.value).toBeUndefined();
    expect(calculateIndicator(bars, "1d", 2, "ma", true).at(-1)?.value).toBe(25);
    bars[2] = candle(2880, 40, false);
    expect(calculateIndicator(bars, "1d", 2, "ma", true).at(-1)?.value).toBe(30);
    expect(calculateIndicator(bars, "1d", 2, "rsi", true).at(-1)?.value).toBe(100);
    expect(calculateMACD([...bars.slice(0, 2), candle(2880, 30), candle(4320, 40, false)], "1d",
      { fast: 2, slow: 3, signal: 2 }, true).at(-1)?.histogram).toBeCloseTo(0);
  });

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

  it("computes MACD and its signal and resets after a gap", () => {
    const candles = [1, 2, 3, 4, 7].map((close, index) => candle(index, close));
    candles.push(candle(6, 10), candle(7, 11), candle(8, 12), candle(9, 13));
    const result = calculateMACD(candles, "1m", { fast: 2, slow: 3, signal: 2 });
    expect(result.slice(0, 4)).toEqual([
      { time: 0 }, { time: 60 }, { time: 120, macd: 0.5 },
      { time: 180, macd: 0.5, signal: 0.5, histogram: 0 },
    ]);
    expect(result[4].macd).toBeCloseTo(5 / 6);
    expect(result[4].signal).toBeCloseTo(13 / 18);
    expect(result[4].histogram).toBeCloseTo(1 / 9);
    expect(result.slice(5)).toEqual([
      { time: 360 }, { time: 420 }, { time: 480, macd: 0.5 },
      { time: 540, macd: 0.5, signal: 0.5, histogram: 0 },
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
