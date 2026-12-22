// Covers the dataset list's handoff into the existing research route.
import { flushPromises, mount } from "@vue/test-utils";
import { NDataTable, NDialogProvider, NMessageProvider } from "naive-ui";
import { h } from "vue";
import { describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { i18n } from "@/i18n";
import MarketDataPage from "@/pages/MarketDataPage.vue";
import { dataApi } from "@/services/api/data";
import type { DataSyncTask } from "@/types/app";

describe("MarketDataPage", () => {
  it("deduplicates task windows by market and interval and links to the selected series", async () => {
    const dataset = { exchange: "okx", symbol: "BTC-USDT", interval: "4h", count: 42,
      from: "2026-11-17T04:00:00Z", to: "2026-11-24T04:00:00Z", updatedAt: "2026-11-24T04:05:00Z" };
    const list = vi.spyOn(dataApi, "listCandleSeries").mockResolvedValueOnce([dataset]);
    const task: DataSyncTask = {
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
      latestSyncedAt: "2026-11-24T04:04:00Z",
    };
    const tasks = vi.spyOn(dataApi, "listTasks").mockResolvedValue([
      { ...task, id: "duplicate-1m", startTime: "2026-11-24T03:00:00Z", latestSyncedAt: undefined },
      task,
    ]);
    const realtime = vi.spyOn(dataApi, "setRealtime").mockResolvedValue(task);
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
      expect(wrapper.findAll("a.market-data-detail[href*=ETHUSDT]")).toHaveLength(1);
      const actions = wrapper.getComponent(NDataTable).props("columns")?.at(-1);
      expect(actions).toMatchObject({ key: "actions", align: "center", width: 204 });
      const groups = wrapper.findAll<HTMLElement>("tbody td:last-child .n-space");
      expect(groups.map((group) => group.findAll(".n-button").length)).toEqual([2, 4]);
      expect(groups.every((group) => group.element.style.justifyContent === "center")).toBe(true);
      expect(wrapper.find(".n-data-table-expand-trigger").exists()).toBe(false);
      const tasksLabel = i18n.global.t("research.syncTasks");
      expect(wrapper.find(`button[aria-label="${tasksLabel}"]`).exists()).toBe(false);
      expect(candles).not.toHaveBeenCalled();
      expect(tasks).toHaveBeenCalledWith("state");
      const realtimeLabel = i18n.global.t("research.startRealtime");
      const deleteLabel = i18n.global.t("research.deleteTask");
      expect(wrapper.find(`button[aria-label="${deleteLabel}"]`).exists()).toBe(true);
      tasks.mockResolvedValueOnce([{ ...task, syncEnabled: true, realtimeEnabled: true }]);
      await wrapper.get(`button[aria-label="${realtimeLabel}"]`).trigger("click");
      await flushPromises();
      expect(realtime).toHaveBeenCalledWith("pending-1m", true);
      const stopSyncLabel = i18n.global.t("research.stopSync");
      const stopRealtimeLabel = i18n.global.t("research.stopRealtime");
      const stopSyncIcon = wrapper.get(`button[aria-label="${stopSyncLabel}"] svg`);
      const stopRealtimeIcon = wrapper.get(`button[aria-label="${stopRealtimeLabel}"] svg`);
      expect(stopSyncIcon.html()).not.toBe(stopRealtimeIcon.html());
      expect(wrapper.text()).toContain(i18n.global.t("research.dataHealth.syncing"));

      list.mockResolvedValueOnce([dataset]);
      tasks.mockResolvedValueOnce([{ ...task, status: "failed", lastError: "invalid candle close time" }]);
      await wrapper.get(`button[aria-label="${i18n.global.t("marketData.refresh")}"]`).trigger("click");
      await flushPromises();
      expect(wrapper.find('[title="invalid candle close time"]').exists()).toBe(true);
      expect(wrapper.get(`button[aria-label="${realtimeLabel}"]`).attributes("disabled")).toBeDefined();
      expect(wrapper.get(`button[aria-label="${i18n.global.t("common.retry")}"]`).attributes("disabled")).toBeUndefined();

      const details = wrapper.get("a.market-data-detail[href*='BTC-USDT']");
      expect(details.attributes("aria-label")).toBe(i18n.global.t("marketData.details"));
      expect(details.find("svg").exists()).toBe(true);
      await details.trigger("click");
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
