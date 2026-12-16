import { expect, it } from "vitest";

import { liveChartRange } from "./liveChartRange";

const candles = (times: number[]) =>
  times.map((time) => ({ time, open: 1, high: 1, low: 1, close: 1, volume: 1 }));
const range = (from: number, to: number) => ({ from, to }) as Parameters<typeof liveChartRange>[0];

it("follows the live edge without changing zoom", () => {
  expect(liveChartRange(range(1, 5), candles([1, 2, 3, 4, 5]), candles([1, 2, 3, 4, 5, 6]))).toEqual({
    from: 2, to: 6,
  });
});

it("keeps the same historical candles visible when the oldest candle leaves the window", () => {
  expect(liveChartRange(range(2, 3), candles([1, 2, 3, 4, 5, 6]), candles([2, 3, 4, 5, 6, 7]))).toEqual({
    from: 1, to: 2,
  });
});

it("keeps a backtest viewport at the seam when dragging past the current right edge", () => {
  const visible = range(1.25, 5.5);
  expect(liveChartRange(visible, candles([1, 2, 3, 4, 5]), candles([1, 2, 3, 4, 5, 6, 7]), false)).toEqual(visible);
  expect(liveChartRange(visible, candles([1, 2, 3, 4, 5]), candles([0, 1, 2, 3, 4, 5]), false)).toEqual({
    from: 2.25, to: 6.5,
  });
});
