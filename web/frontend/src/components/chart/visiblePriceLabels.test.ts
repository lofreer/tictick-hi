import type { CandlestickData, IChartApi, IPrimitivePaneRenderer, ISeriesApi, ISeriesPrimitive } from "lightweight-charts";
import { describe, expect, it, vi } from "vitest";

import { attachVisiblePriceLabels, visibleExtremes } from "./visiblePriceLabels";

describe("visible candle extremes", () => {
  const bars = [
    { high: 120, low: 1 },
    { high: 115, low: 60 },
    { high: 106, low: 20 },
    { high: 110, low: 50 },
    { high: 130, low: 2 },
  ];

  it("excludes off-screen wicks even when their candle bodies touch the edges", () => {
    expect(visibleExtremes(bars, { from: 0.9, to: 3.1 }, i => i > 0 && i < 4)).toEqual([
      { index: 1, price: 115, high: true },
      { index: 2, price: 20, high: false },
    ]);
    expect(visibleExtremes(bars, { from: 0.1, to: 3.9 }, () => true)).toEqual([
      { index: 4, price: 130, high: true },
      { index: 0, price: 1, high: false },
    ]);
  });

  it("uses the most recent occurrence for ties and supports a single candle", () => {
    const points = [{ index: 1, price: 120, high: true }, { index: 1, price: 1, high: false }];
    expect(visibleExtremes([bars[0], bars[0]], { from: -5, to: 25 }, () => true)).toEqual(points);
    expect(visibleExtremes([bars[3], bars[0]], { from: 1, to: 1 }, () => true)).toEqual(points);
    expect(visibleExtremes([{ high: 7, low: 7 }], { from: 0, to: 0 }, () => true)).toHaveLength(1);
  });

  it("draws nothing for an empty series, missing range or empty viewport", () => {
    expect(visibleExtremes([], { from: 0, to: 1 }, () => true)).toEqual([]);
    expect(visibleExtremes(bars, null, () => true)).toEqual([]);
    expect(visibleExtremes(bars, { from: 10, to: 14 }, () => true)).toEqual([]);
    expect(visibleExtremes(bars, { from: 1, to: 2 }, () => false)).toEqual([]);
  });
});

it("repositions and updates the two labels on a pan and a live wick change in the same pane", () => {
  const root = document.createElement("div");
  let bars: CandlestickData[] = [0.0568, 0.0567, 0.0569].map((high, i) => ({
    time: ("2026-01-0" + (i + 1)), open: 0.0565, close: 0.0566, high, low: [0.0564, 0.0563, 0.0562][i],
  }));
  const range = { from: 0, to: 1 };
  const scale = { getVisibleLogicalRange: () => range, logicalToCoordinate: (i: number) => 1 + (i - range.from) * 198 };
  const chart = { timeScale: () => scale } as unknown as IChartApi;
  const attachPrimitive = vi.fn<(p: ISeriesPrimitive) => void>();
  const priceToCoordinate = (value: number) => value > 0.0565 ? 3 : 197;
  attachVisiblePriceLabels(chart, { attachPrimitive, priceToCoordinate } as unknown as ISeriesApi<"Candlestick">, root, () => bars);
  const renderer = attachPrimitive.mock.calls[0][0].paneViews!()[0].renderer()!;
  const ctx = {
    measureText: () => ({ width: 58 }), beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(),
    stroke: vi.fn(), strokeText: vi.fn(), fillText: vi.fn(),
  };
  function paint() {
    ctx.fillText.mockClear();
    ctx.moveTo.mockClear();
    renderer.draw({
      useMediaCoordinateSpace: (draw: (scope: unknown) => void) => draw({ context: ctx, mediaSize: { width: 200, height: 200 } }),
    } as unknown as Parameters<IPrimitivePaneRenderer["draw"]>[0]);
    for (const [, x, y, width] of ctx.fillText.mock.calls) {
      expect(x).toBeGreaterThan(0);
      expect(x + width).toBeLessThan(200);
      expect(y).toBeGreaterThan(3);
      expect(y).toBeLessThan(197);
    }
    return ctx.fillText.mock.calls.map(([text]) => text);
  }

  expect(paint()).toEqual(["0.0568", "0.0563"]);
  expect(ctx.moveTo.mock.calls).toEqual([[1, 3], [199, 197]]);
  range.from++;
  range.to++;
  expect(paint()).toEqual(["0.0569", "0.0562"]);
  bars = [...bars.slice(0, 2), { ...bars[2], high: 0.05699 }];
  expect(paint()).toEqual(["0.05699", "0.0562"]);
  expect(ctx.moveTo.mock.calls).toEqual([[199, 3], [199, 197]]);
});
