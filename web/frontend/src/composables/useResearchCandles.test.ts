import { mount } from "@vue/test-utils";
import { ref } from "vue";
import { expect, it, vi } from "vitest";

import { useResearchCandles } from "./useResearchCandles";
import { dataApi } from "@/services/api/data";
import type { CandleResult } from "@/types/app";

it("silently follows new candles, preserves the chart after a failed tick, and pauses for history", async () => {
  vi.useFakeTimers();
  const visibility = vi.spyOn(document, "hidden", "get").mockReturnValue(false);
  const get = vi.spyOn(dataApi, "getCandles")
    .mockResolvedValueOnce(result(60))
    .mockRejectedValueOnce(new Error("temporary error"))
    .mockResolvedValue(result(120));
  const latest = ref(true);
  let panel!: ReturnType<typeof useResearchCandles>;
  const wrapper = mount({
    template: "<div />",
    setup() {
      panel = useResearchCandles({
        query: () => ({ exchange: "binance", symbol: "BTCUSDT", interval: "1m" }),
        shouldPoll: () => latest.value,
        t: (key) => key,
      });
    },
  });
  try {
    await panel.loadCandles();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(panel.candles.value.at(-1)?.time).toBe(60);
    expect(panel.candlesError.value).toBe("");
    await vi.advanceTimersByTimeAsync(10_000);
    expect(panel.candles.value.at(-1)?.time).toBe(120);
    expect(panel.candlesLoading.value).toBe(false);

    latest.value = false;
    await vi.advanceTimersByTimeAsync(20_000);
    expect(get).toHaveBeenCalledTimes(3);
    wrapper.unmount();
    latest.value = true;
    await vi.advanceTimersByTimeAsync(20_000);
    expect(get).toHaveBeenCalledTimes(3);
  } finally {
    get.mockRestore();
    visibility.mockRestore();
    vi.useRealTimers();
  }
});

it("prepends older pages once and keeps them when the newest window advances", async () => {
  vi.useFakeTimers();
  const visibility = vi.spyOn(document, "hidden", "get").mockReturnValue(false);
  const latest = result(180);
  latest.pagination = { hasPrevious: true, hasNext: false, previousCursor: "older-page" };
  const older = result(120);
  older.candles.push(latest.candles[0]);
  const get = vi.spyOn(dataApi, "getCandles")
    .mockResolvedValueOnce(latest)
    .mockResolvedValueOnce(older)
    .mockResolvedValueOnce(result(240));
  let panel!: ReturnType<typeof useResearchCandles>;
  const wrapper = mount({
    template: "<div />",
    setup() {
      panel = useResearchCandles({
        query: () => ({ exchange: "binance", symbol: "BTCUSDT", interval: "1m" }),
        shouldPoll: () => true,
        t: (key) => key,
      });
    },
  });
  try {
    await panel.loadCandles();
    await Promise.all([panel.loadEarlierCandles(), panel.loadEarlierCandles()]);
    expect(get).toHaveBeenNthCalledWith(2, { exchange: "binance", symbol: "BTCUSDT", interval: "1m", cursor: "older-page" });
    expect(panel.candles.value.map((candle) => candle.time)).toEqual([120, 180]);
    await panel.loadEarlierCandles();
    expect(get).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(panel.candles.value.map((candle) => candle.time)).toEqual([120, 180, 240]);
  } finally {
    wrapper.unmount();
    get.mockRestore();
    visibility.mockRestore();
    vi.useRealTimers();
  }
});

function result(time: number): CandleResult {
  return {
    candles: [{ time, open: 1, high: 1, low: 1, close: 1, volume: 1 }],
    source: "native", requestedInterval: "1m", health: "ok", gaps: [], issues: [],
    coverage: { requestedLimit: 1000, returnedCandles: 1, limitedByBaseWindow: false },
    window: { count: 1 }, pagination: { hasPrevious: false, hasNext: false },
  };
}
