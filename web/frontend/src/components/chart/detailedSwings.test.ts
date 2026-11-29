import { expect, it } from "vitest";

import type { ChartCandle } from "@/types/app";
import { calculateDetailedSwings } from "./detailedSwings";

function candle(index: number, close = 100, high = close + 0.1, low = close - 0.1, isClosed = true): ChartCandle {
  return { time: index * 60, open: close, high, low, close, volume: 1, isClosed };
}

const warmup = Array.from({ length: 14 }, (_, index) => candle(index));

it("confirms local highs and lows on a later close and keeps previously confirmed points", () => {
  const bars = [
    ...warmup, candle(14, 103), candle(15, 102), candle(16, 99), candle(17, 101),
    candle(18, 99), candle(19, 98), candle(20, 98.8), candle(21, 101),
  ];
  const early = calculateDetailedSwings(bars.slice(0, -1), "1m");
  const complete = calculateDetailedSwings(bars, "1m");
  expect(early).toHaveLength(1);
  expect(complete).toEqual([
    expect.objectContaining({ time: 14 * 60, position: "aboveBar", confirmedAt: 16 * 60 }),
    expect.objectContaining({ time: 19 * 60, position: "belowBar", confirmedAt: 22 * 60 }),
  ]);
  expect(complete[0]).toEqual(early[0]);
});

it("skips a swing four bars away and accepts one five bars away", () => {
  const bars = [
    ...warmup, candle(14, 103), candle(15, 102), candle(16, 99), candle(17, 102),
    candle(18, 97), candle(19, 99), candle(20, 102.5),
  ];
  const swings = calculateDetailedSwings(bars, "1m");
  expect(swings.map(({ time, position }) => [time, position])).toEqual([
    [14 * 60, "aboveBar"], [19 * 60, "belowBar"],
  ]);
});

it("leaves a new extreme unconfirmed on the same candle and resets on open bars or gaps", () => {
  const peak = candle(14, 103);
  const outsideBar = candle(15, 102, 104, 101);
  expect(calculateDetailedSwings([...warmup, peak, outsideBar], "1m")).toEqual([]);
  expect(calculateDetailedSwings([
    ...warmup, peak, outsideBar, candle(16, 98, 98.1, 97.9, false), candle(18, 97),
  ], "1m")).toEqual([]);
});
