import { expect, it } from "vitest";

import type { ChartCandle } from "@/types/app";
import { calculateHighLow } from "./highLowIndicator";

function candle(index: number, close = 100, high = close, low = close, isClosed = true): ChartCandle {
  return { time: index * 60, open: close, high, low, close, volume: 0, isClosed };
}

it("marks the extreme when a move leaves the MA100 deviation band", () => {
  const candles = Array.from({ length: 100 }, (_, index) => candle(index));
  candles.push(candle(100, 104, 105), candle(101, 106, 108), candle(102, 100));
  candles.push(candle(103, 95, 95, 94), candle(104, 100));
  const { line, markers } = calculateHighLow(candles, "1m");
  expect(line[99].value).toBeUndefined();
  expect(line[100].value).toBe(100.04);
  expect(markers.map(({ time, position }) => [time, position])).toEqual([
    [101 * 60, "aboveBar"], [103 * 60, "belowBar"],
  ]);
});

it("does not confirm an unfinished swing across a gap or an unclosed candle", () => {
  const candles = Array.from({ length: 100 }, (_, index) => candle(index));
  candles.push(candle(100, 108), candle(101, 100, 100, 100, false), candle(103));
  expect(calculateHighLow(candles, "1m").markers).toEqual([]);
});
