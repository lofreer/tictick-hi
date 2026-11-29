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
    await vi.advanceTimersByTimeAsync(5_000);
    expect(panel.candles.value.at(-1)?.time).toBe(60);
    expect(panel.candlesError.value).toBe("");
    await vi.advanceTimersByTimeAsync(5_000);
    expect(panel.candles.value.at(-1)?.time).toBe(120);
    expect(panel.candlesLoading.value).toBe(false);

    latest.value = false;
    await vi.advanceTimersByTimeAsync(10_000);
    expect(get).toHaveBeenCalledTimes(3);
    wrapper.unmount();
    latest.value = true;
    await vi.advanceTimersByTimeAsync(10_000);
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
  older.candles.push({ ...latest.candles[0], close: 99 });
  let resolveOlder!: (value: CandleResult) => void;
  const pendingOlder = new Promise<CandleResult>((resolve) => { resolveOlder = resolve; });
  const get = vi.spyOn(dataApi, "getCandles")
    .mockResolvedValueOnce(latest)
    .mockReturnValueOnce(pendingOlder)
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
    const loadingOlder = Promise.all([panel.loadEarlierCandles(), panel.loadEarlierCandles()]);
    await vi.advanceTimersByTimeAsync(5_000);
    resolveOlder(older);
    await loadingOlder;
    expect(get).toHaveBeenNthCalledWith(2, { exchange: "binance", symbol: "BTCUSDT", interval: "1m", cursor: "older-page" });
    expect(panel.candles.value.map(({ time }) => time)).toEqual([120, 180, 240]);
    expect(panel.candles.value.find(({ time }) => time === 180)?.close).toBe(1);
    await panel.loadEarlierCandles();
    expect(get).toHaveBeenCalledTimes(3);
  } finally {
    wrapper.unmount();
    get.mockRestore();
    visibility.mockRestore();
    vi.useRealTimers();
  }
});

it("fills a skipped polling window, retains revisions once, and skips identical updates", async () => {
  vi.useFakeTimers();
  const visibility = vi.spyOn(document, "hidden", "get").mockReturnValue(false);
  const latest = result(300);
  latest.pagination = { hasPrevious: true, hasNext: false, previousCursor: "300-prev" };
  const bridge = result(180);
  bridge.candles.push(result(240).candles[0]);
  bridge.pagination = { hasPrevious: true, hasNext: false, previousCursor: "180-prev" };
  const corrected = result(300);
  corrected.candles[0].close = 2;
  const get = vi.spyOn(dataApi, "getCandles")
    .mockResolvedValueOnce(result(60))
    .mockResolvedValueOnce(latest)
    .mockResolvedValueOnce(bridge)
    .mockResolvedValueOnce(result(120))
    .mockResolvedValue(corrected);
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
    await vi.advanceTimersByTimeAsync(5_000);
    expect(get.mock.calls.map(([query]) => query.cursor)).toEqual([undefined, undefined, "300-prev", "180-prev"]);
    expect(panel.candles.value.map(({ time }) => time)).toEqual([60, 120, 180, 240, 300]);
    await vi.advanceTimersByTimeAsync(5_000);
    const updated = panel.candles.value;
    expect(updated.filter(({ time }) => time === 300)).toEqual(corrected.candles);
    await vi.advanceTimersByTimeAsync(5_000);
    expect(panel.candles.value).toBe(updated);
  } finally {
    wrapper.unmount();
    get.mockRestore();
    visibility.mockRestore();
    vi.useRealTimers();
  }
});

it("updates a forming candle in place, then keeps its final value and starts the next candle", async () => {
  vi.useFakeTimers();
  const visibility = vi.spyOn(document, "hidden", "get").mockReturnValue(false);
  const initial = result(60);
  const forming = { ...result(120).candles[0], isClosed: false };
  initial.candles.push(forming);
  const nextTick = { ...forming, close: 2 };
  const final = { ...nextTick, isClosed: true, close: 3 };
  const nextCandle = { ...result(180).candles[0], isClosed: false };
  const get = vi.spyOn(dataApi, "getCandles")
    .mockResolvedValueOnce(initial)
    .mockResolvedValueOnce({ ...initial, candles: [nextTick] })
    .mockResolvedValueOnce({ ...initial, candles: [final, nextCandle] });
  let panel!: ReturnType<typeof useResearchCandles>;
  const wrapper = mount({
    template: "<div />",
    setup() {
      panel = useResearchCandles({
        query: () => ({ exchange: "binance", symbol: "BTCUSDT", interval: "1m", includeCurrent: true }),
        shouldPoll: () => true,
        t: (key) => key,
      });
    },
  });
  try {
    await panel.loadCandles();
    await vi.advanceTimersByTimeAsync(5_000);
    expect(get).toHaveBeenNthCalledWith(2, { exchange: "binance", symbol: "BTCUSDT", interval: "1m",
      includeCurrent: true, from: "1970-01-01T00:02:00.000Z", limit: 16 });
    expect(panel.candleResult.value?.coverage.requestedLimit).toBe(1000);
    expect(panel.candles.value).toEqual([initial.candles[0], nextTick]);
    await vi.advanceTimersByTimeAsync(5_000);
    expect(panel.candles.value).toEqual([initial.candles[0], final, nextCandle]);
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

it("restores a previously opened daily window and replaces its tail without a full request", async () => {
  const period = ref("1d");
  const before = "2026-11-29T00:00:00Z";
  const current = Date.parse(before) / 1000;
  const older = current - 86400;
  const initial = {
    ...result(current),
    source: "aggregated" as const,
    historyBefore: before,
    historyRevision: "history-v1",
    candles: [result(older).candles[0], result(current).candles[0]],
  };
  const tail = { ...result(current), resumed: true };
  tail.candles[0].close = 42;
  const get = vi.spyOn(dataApi, "getCandles").mockResolvedValueOnce(initial)
    .mockResolvedValueOnce(result(60)).mockResolvedValueOnce(tail);
  let panel!: ReturnType<typeof useResearchCandles>;
  const wrapper = mount({
    template: "<div />",
    setup() {
      panel = useResearchCandles({
        query: () => ({ exchange: "binance", symbol: "BTCUSDT", interval: period.value, includeCurrent: true }),
        shouldPoll: () => false,
        t: (key) => key,
      });
    },
  });
  try {
    await panel.loadCandles();
    period.value = "1m";
    await panel.loadCandles();
    period.value = "1d";
    await panel.loadCandles();
    expect(get).toHaveBeenLastCalledWith(expect.objectContaining({
      interval: "1d", resumeFrom: before, historyRevision: "history-v1",
    }));
    expect(panel.candles.value.map(({ time }) => time)).toEqual([older, current]);
    expect(panel.candles.value.at(-1)?.close).toBe(42);
  } finally {
    wrapper.unmount();
    get.mockRestore();
  }
});
