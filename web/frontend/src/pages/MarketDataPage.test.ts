// Covers the dataset list's handoff into the existing research route.
import { flushPromises, mount } from "@vue/test-utils";
import { NDialogProvider, NMessageProvider } from "naive-ui";
import { h } from "vue";
import { describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { i18n } from "@/i18n";
import MarketDataPage from "@/pages/MarketDataPage.vue";
import { dataApi } from "@/services/api/data";

describe("MarketDataPage", () => {
  it("opens research with the selected stored series and only fetches inventory on the list", async () => {
    const dataset = { exchange: "okx", symbol: "BTC-USDT", interval: "4h", count: 42,
      from: "2026-11-17T04:00:00Z", to: "2026-11-24T04:00:00Z", updatedAt: "2026-11-24T04:05:00Z" };
    const list = vi.spyOn(dataApi, "listCandleSeries").mockResolvedValueOnce([dataset]);
    const tasks = vi.spyOn(dataApi, "listTasks").mockResolvedValue([{
      id: "pending-1m",
      exchange: "binance",
      symbol: "ETHUSDT",
      interval: "1m",
      status: "pending",
      dataHealth: "syncing",
      attemptCount: 0,
      marketStatus: "active",
      realtimeEnabled: false,
      syncEnabled: false,
      createdAt: "2026-11-24T04:05:00Z",
      updatedAt: "2026-11-24T04:05:00Z",
    }]);
    const realtime = vi.spyOn(dataApi, "setRealtime").mockResolvedValue((await dataApi.listTasks())[0]);
    const candles = vi.spyOn(dataApi, "getCandles");
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: "/data", name: "data", component: MarketDataPage },
        { path: "/research", name: "research", component: { template: "<div />" } },
      ],
    });
    await router.push("/data");
    const wrapper = mount({
      render: () => h(NDialogProvider, null, () => h(NMessageProvider, null, () => h(MarketDataPage))),
    }, { global: { plugins: [i18n, router] } });
    try {
      await flushPromises();
      expect(wrapper.text()).toContain("BTC-USDT");
      expect(wrapper.text()).toContain("42");
      expect(wrapper.text()).toContain("ETHUSDT");
      expect(candles).not.toHaveBeenCalled();
      const realtimeLabel = i18n.global.t("research.startRealtime");
      const deleteLabel = i18n.global.t("research.deleteTask");
      expect(wrapper.find(`button[aria-label="${deleteLabel}"]`).exists()).toBe(true);
      await wrapper.get(`button[aria-label="${realtimeLabel}"]`).trigger("click");
      await flushPromises();
      expect(realtime).toHaveBeenCalledWith("pending-1m", true);
      await wrapper.get("a.market-data-detail[href*='BTC-USDT']").trigger("click");
      await flushPromises();
      expect(router.currentRoute.value).toMatchObject({
        name: "research",
        query: { exchange: "okx", symbol: "BTC-USDT", interval: "4h" },
      });
    } finally {
      wrapper.unmount();
      list.mockRestore();
      tasks.mockRestore();
      realtime.mockRestore();
      candles.mockRestore();
    }
  });
});
