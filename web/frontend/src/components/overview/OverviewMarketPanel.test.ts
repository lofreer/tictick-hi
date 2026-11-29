import { flushPromises, shallowMount } from "@vue/test-utils";
import { NSelect } from "naive-ui";
import { describe, expect, it, vi } from "vitest";

import TradingViewChart from "@/components/chart/TradingViewChart.vue";
import { i18n } from "@/i18n";
import { dataApi } from "@/services/api/data";
import type { CandleResult } from "@/types/app";
import OverviewMarketPanel from "./OverviewMarketPanel.vue";

describe("OverviewMarketPanel", () => {
  it("keeps the newly selected chart when an older candle request finishes last", async () => {
    const stored = { interval: "1m", count: 1, from: "2026-11-24T04:00:00Z", to: "2026-11-24T04:01:00Z", updatedAt: "2026-11-24T04:01:00Z" };
    const list = vi.spyOn(dataApi, "listCandleSeries").mockResolvedValue([
      { ...stored, exchange: "binance", symbol: "BTCUSDT" },
      { ...stored, exchange: "okx", symbol: "ETH-USDT", interval: "5m" },
    ]);
    let finishFirst!: (result: CandleResult) => void;
    const first = new Promise<CandleResult>((resolve) => { finishFirst = resolve; });
    const get = vi.spyOn(dataApi, "getCandles")
      .mockReturnValueOnce(first)
      .mockResolvedValue(candlesAt(3000));
    const wrapper = shallowMount(OverviewMarketPanel, {
      props: { refreshKey: 0 },
      global: { plugins: [i18n], stubs: { RouterLink: true } },
    });

    try {
      await flushPromises();
      expect(get).toHaveBeenCalledWith({ exchange: "binance", symbol: "BTCUSDT", interval: "1m", limit: 320, includeCurrent: true });

      wrapper.getComponent(NSelect).vm.$emit("update:value", "okx:ETH-USDT");
      await flushPromises();
      finishFirst(candlesAt(90000));
      await flushPromises();

      const chart = wrapper.getComponent(TradingViewChart);
      expect(chart.props("data")).toEqual(candlesAt(3000).candles);
      expect(chart.props("indicators")).toMatchObject({
        interval: "5m",
        ma20: 20,
        ma60: 60,
        ma120: 120,
        ma200: 200,
        macd: { fast: 12, slow: 26, signal: 9 },
        rsi: null,
      });

      wrapper.getComponent(NSelect).vm.$emit("update:value", "binance:BTCUSDT");
      await flushPromises();
      const periodSelect = wrapper.findAllComponents(NSelect)[1];
      expect(periodSelect.props("options")).toContainEqual(expect.objectContaining({ value: "1d" }));
      get.mockResolvedValueOnce({
        ...candlesAt(3000),
        pagination: { hasPrevious: true, previousCursor: "older-page", hasNext: false },
      });
      periodSelect.vm.$emit("update:value", "1d");
      await flushPromises();

      expect(get).toHaveBeenLastCalledWith({ exchange: "binance", symbol: "BTCUSDT", interval: "1d", limit: 320, includeCurrent: true });
      expect(wrapper.getComponent(TradingViewChart).props("indicators")).toMatchObject({ interval: "1d" });
      const dailyChart = wrapper.getComponent(TradingViewChart);
      expect(dailyChart.props("historyPaging")).toBe(true);
      expect(dailyChart.props("latestPaging")).toBe(true);

      const current = candlesAt(3000).candles[0];
      const older = { ...current, time: current.time - 86400 };
      get.mockResolvedValueOnce({ ...candlesAt(3000), candles: [older, current] });
      dailyChart.vm.$emit("load-earlier");
      await flushPromises();
      expect(get).toHaveBeenLastCalledWith({ exchange: "binance", symbol: "BTCUSDT", interval: "1d", cursor: "older-page" });
      expect(dailyChart.props("data")).toEqual([older, current]);

      const later = { ...current, time: current.time + 86400 };
      get.mockResolvedValueOnce({ ...candlesAt(3000), candles: [later] });
      dailyChart.vm.$emit("load-later");
      await flushPromises();
      expect(get).toHaveBeenLastCalledWith({
        exchange: "binance", symbol: "BTCUSDT", interval: "1d", includeCurrent: true,
        from: new Date(later.time * 1000).toISOString(), limit: 16,
      });
      expect(dailyChart.props("data")).toEqual([older, current, later]);
    } finally {
      wrapper.unmount();
      get.mockRestore();
      list.mockRestore();
    }
  });
});

function candlesAt(close: number): CandleResult {
  return {
    candles: [{ time: 1795492800, open: close, high: close, low: close, close, volume: 1 }],
    source: "native",
    requestedInterval: "1m",
    health: "ok",
    gaps: [],
    issues: [],
    coverage: { requestedLimit: 320, returnedCandles: 1, limitedByBaseWindow: false },
    window: { count: 1 },
    pagination: { hasPrevious: false, hasNext: false },
  };
}
