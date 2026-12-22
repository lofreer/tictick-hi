import { mount, flushPromises } from "@vue/test-utils";
import { createPinia, setActivePinia, type Pinia } from "pinia";
import { describe, expect, it, vi, beforeEach } from "vitest";

import { i18n } from "@/i18n";
import OverviewPage from "@/pages/OverviewPage.vue";
import { backtestsApi } from "@/services/api/backtests";
import { dataApi } from "@/services/api/data";
import { overviewApi } from "@/services/api/overview";
import { systemApi } from "@/services/api/system";
import { tradingApi } from "@/services/api/trading";
import { useAuthStore } from "@/stores/auth";
import { useOverviewWorkspace } from "@/composables/useOverviewWorkspace";

const apiMocks = vi.hoisted(() => ({
  listBacktests: vi.fn(),
  listDataTasks: vi.fn(),
  listNotifications: vi.fn(),
  listTradingTasks: vi.fn(),
  overviewRecentFacts: vi.fn(),
  overviewTrends: vi.fn(),
  systemHealth: vi.fn(),
}));

let pinia: Pinia;

vi.mock("@/services/api/backtests", () => ({
  backtestsApi: {
    listBacktests: apiMocks.listBacktests,
  },
}));

vi.mock("@/services/api/data", () => ({
  dataApi: {
    listTasks: apiMocks.listDataTasks,
  },
}));

vi.mock("@/services/api/system", () => ({
  systemApi: {
    health: apiMocks.systemHealth,
    listNotifications: apiMocks.listNotifications,
  },
}));

vi.mock("@/services/api/overview", () => ({
  overviewApi: {
    recentFacts: apiMocks.overviewRecentFacts,
    trends: apiMocks.overviewTrends,
  },
}));

vi.mock("@/services/api/trading", () => ({
  tradingApi: {
    listTasks: apiMocks.listTradingTasks,
  },
}));

describe("useOverviewWorkspace", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    pinia = createPinia();
    setActivePinia(pinia);
    useAuthStore().operator = operator("op_admin", "admin", "admin");
    apiMocks.overviewRecentFacts.mockResolvedValue({ orders: [], strategyIntents: [] });
  });

  it("loads real overview sources and derives summary state", async () => {
    apiMocks.systemHealth.mockResolvedValue({
      status: "warning",
      database: "ok",
      checkedAt: isoMinutesAgo(12),
      services: [
        {
          name: "sync",
          status: "warning",
          pendingCount: 2,
          runningCount: 1,
          lockedCount: 1,
          staleLeaseCount: 1,
        },
      ],
    });
    apiMocks.listDataTasks.mockResolvedValue([
      task("sync_1", "running", isoMinutesAgo(11), { dataHealth: "gap", realtimeEnabled: true }),
      task("sync_2", "failed", isoMinutesAgo(10), { symbol: "ETHUSDT" }),
      task("sync_3", "succeeded", isoMinutesAgo(9), { dataHealth: "invalid", interval: "1M" }),
      task("sync_legacy", "paused", isoMinutesAgo(13)),
      task("sync_running_duplicate", "running", isoMinutesAgo(14), { realtimeEnabled: true }),
    ]);
    apiMocks.listBacktests.mockResolvedValue([
      task("bt_1", "succeeded", isoMinutesAgo(8), { name: "Baseline" }),
      task("bt_2", "failed", isoMinutesAgo(7), { name: "Failed test" }),
    ]);
    apiMocks.listTradingTasks.mockResolvedValue([
      task("tt_1", "running", isoMinutesAgo(6), { name: "Paper", type: "paper" }),
      task("tt_2", "failed", isoMinutesAgo(5), { name: "Live", type: "live" }),
    ]);
    apiMocks.overviewRecentFacts.mockResolvedValue({
      orders: [
        overviewOrder("ord_1", "tt_1", "paper", "Paper", "sell", "66000", "0.2", "filled", isoMinutesAgo(1)),
        overviewOrder("bo_1", "bt_1", "backtest", "Baseline", "buy", "65000", "0.1", "filled", isoMinutesAgo(8)),
      ],
      strategyIntents: [
        overviewIntent("si_bt_1", "bt_1", "backtest", "Baseline", "accepted", "order", "simulate", isoMinutesAgo(2)),
        overviewIntent("si_tt_1", "tt_1", "paper", "Paper", "accepted", "order", "execute", isoMinutesAgo(3)),
      ],
    });
    apiMocks.listNotifications.mockResolvedValue([
      {
        id: "nt_1",
        channel: "ops",
        title: "failed alert",
        status: "failed",
        createdAt: isoMinutesAgo(4),
      },
    ]);

    const beforeMount = Date.now();
    const workspace = mountWorkspace();
    await flushPromises();

    expect(systemApi.health).toHaveBeenCalledTimes(1);
    expect(dataApi.listTasks).toHaveBeenCalledTimes(1);
    expect(dataApi.listTasks).toHaveBeenCalledWith("state");
    expect(backtestsApi.listBacktests).toHaveBeenCalledTimes(1);
    expect(tradingApi.listTasks).toHaveBeenCalledTimes(1);
    expect(overviewApi.recentFacts).toHaveBeenCalledTimes(1);
    expectRecentFactsWindowSince(beforeMount);
    expect(systemApi.listNotifications).toHaveBeenCalledTimes(1);
    expect(workspace.hasLoaded.value).toBe(true);
    expect(workspace.summaryCards.value.find((card) => card.key === "sync")?.value).toBe(3);
    expect(workspace.quality.value).toBe("idle");
    expect(workspace.depthMetrics.value.some((metric) => metric.key === "data-quality")).toBe(false);
    await workspace.inspectCandles();
    expect(workspace.quality.value).toBe("ready");
    expect(workspace.summaryCards.value.find((card) => card.key === "sync")?.detail).toBe("运行 1 / 失败 1 / 异常 1 / 实时 1");
    expect(workspace.summaryCards.value.find((card) => card.key === "workers")?.detail).toContain("过期锁 1");
    expect(workspace.summaryCards.value.map((card) => ({ key: card.key, to: card.to }))).toEqual([
      { key: "sync", to: { name: "data", query: { dataHealth: "failed" } } },
      { key: "backtests", to: { name: "backtests", query: { status: "failed" } } },
      { key: "trading", to: { name: "trading", query: { status: "failed" } } },
      { key: "notifications", to: { name: "system-notifications", query: { status: "failed" } } },
      { key: "workers", to: { name: "system-health", query: { focus: "stale" } } },
    ]);
    expect(workspace.depthMetrics.value.map((metric) => ({ key: metric.key, value: metric.value, statusType: metric.statusType, to: metric.to }))).toEqual([
      { key: "data-quality", value: "2/5", statusType: "error", to: { name: "data", query: { dataHealth: "failed" } } },
      { key: "automation", value: "2/5", statusType: "error", to: { name: "system-health", query: { focus: "stale" } } },
      { key: "execution", value: "1/4", statusType: "error", to: { name: "trading", query: { status: "failed" } } },
      { key: "delivery", value: "0/1", statusType: "error", to: { name: "system-notifications", query: { status: "failed" } } },
    ]);
    expect(workspace.depthMetrics.value.find((metric) => metric.key === "data-quality")?.detail).toContain("缺口 1");
    expect(workspace.depthMetrics.value.find((metric) => metric.key === "automation")?.detail).toContain("过期锁 1");
    expect(workspace.depthMetrics.value.find((metric) => metric.key === "execution")?.detail).toContain("交易失败 1");
    expect(workspace.depthMetrics.value.find((metric) => metric.key === "delivery")?.statusLabel).toBe("风险");
    expect(workspace.alerts.value.map((alert) => alert.key)).toEqual([
      "health",
      "sync-failed",
      "sync-gap",
      "sync-invalid",
      "backtests-failed",
      "trading-failed",
      "notifications-failed",
    ]);
    expect(workspace.alerts.value.find((alert) => alert.key === "health")?.to).toEqual({
      name: "system-health",
      query: { focus: "unhealthy" },
    });
    expect(workspace.alerts.value.find((alert) => alert.key === "sync-failed")?.to).toEqual({
      name: "data",
      query: { dataHealth: "failed" },
    });
    expect(workspace.alerts.value.find((alert) => alert.key === "sync-gap")?.to).toEqual({
      name: "data",
      query: { dataHealth: "gap" },
    });
    expect(workspace.alerts.value.find((alert) => alert.key === "sync-invalid")?.to).toEqual({
      name: "data",
      query: { dataHealth: "invalid" },
    });
    expect(workspace.alerts.value.find((alert) => alert.key === "notifications-failed")?.to).toEqual({
      name: "system-notifications",
      query: { status: "failed" },
    });
    expect(workspace.alerts.value.find((alert) => alert.key === "backtests-failed")?.to).toEqual({
      name: "backtests",
      query: { status: "failed" },
    });
    expect(workspace.alerts.value.find((alert) => alert.key === "trading-failed")?.to).toEqual({
      name: "trading",
      query: { status: "failed" },
    });
    expect(workspace.recentActivities.value.slice(0, 4).map((activity) => activity.key)).toEqual([
      "order-ord_1",
      "intent-si_bt_1",
      "intent-si_tt_1",
      "notification-nt_1",
    ]);
    expect(workspace.recentActivities.value[0]).toEqual(
      expect.objectContaining({
        title: "订单",
        detail: expect.stringContaining("Paper"),
        status: "filled",
        to: { name: "trading-detail", params: { id: "tt_1" } },
      }),
    );
    expect(workspace.recentActivities.value[1]).toEqual(
      expect.objectContaining({
        title: "策略意图",
        detail: expect.stringContaining("Baseline"),
        status: "accepted",
        to: { name: "backtests-detail", params: { id: "bt_1" } },
      }),
    );
    expect(workspace.recentActivities.value.find((activity) => activity.key === "notification-nt_1")?.to).toEqual({
      name: "system-notifications",
      query: { status: "failed" },
    });
  });

  it("shows each ready card without waiting for health, recent facts or a candle inspection", async () => {
    let finishHealth!: () => void;
    let finishFacts!: () => void;
    apiMocks.systemHealth.mockReturnValue(new Promise((resolve) => {
      finishHealth = () => resolve({ status: "ok", services: [] });
    }));
    apiMocks.overviewRecentFacts.mockReturnValueOnce(new Promise((resolve) => {
      finishFacts = () => resolve({
        orders: [overviewOrder("old", "tt_1", "paper", "Paper", "sell", "66000", "0.2", "filled", isoMinutesAgo(1))],
        strategyIntents: [],
      });
    }));
    apiMocks.listDataTasks.mockResolvedValue([task("sync", "running", isoMinutesAgo(1))]);
    apiMocks.listBacktests.mockResolvedValue([]);
    apiMocks.listTradingTasks.mockResolvedValue([]);
    apiMocks.listNotifications.mockResolvedValue([]);
    const workspace = mountWorkspace();
    await flushPromises();
    expect(workspace.ready.value.has("sync")).toBe(true);
    expect(workspace.ready.value.has("workers")).toBe(false);
    expect(workspace.summaryCards.value[0].detail).not.toContain("异常 0");
    expect(workspace.factsLoading.value).toBe(true);
    finishHealth();
    await flushPromises();
    expect(workspace.hasLoaded.value).toBe(true);
    expect(workspace.loading.value).toBe(false);
    expect(dataApi.listTasks).toHaveBeenCalledTimes(1);
    await workspace.setRecentActivityWindow("7d");
    finishFacts();
    await flushPromises();
    expect(workspace.factsLoading.value).toBe(false);
    expect(workspace.recentActivities.value.map((item) => item.key)).not.toContain("order-old");
  });

  it("defers the full scan to visible alerts, then loads trends only for open details", async () => {
    apiMocks.systemHealth.mockResolvedValue({ status: "ok", services: [] });
    apiMocks.listBacktests.mockResolvedValue([]);
    apiMocks.listTradingTasks.mockResolvedValue([]);
    apiMocks.listNotifications.mockResolvedValue([]);
    apiMocks.overviewTrends.mockResolvedValue({ buckets: [] });
    apiMocks.listDataTasks
      .mockResolvedValueOnce([task("sync", "running", isoMinutesAgo(1))])
      .mockResolvedValueOnce([task("sync", "running", isoMinutesAgo(1), { dataHealth: "gap" })]);
    let visibility!: (entries: { isIntersecting: boolean }[]) => void;
    const observe = vi.fn();
    vi.stubGlobal("IntersectionObserver", class {
      constructor(callback: typeof visibility) { visibility = callback; }
      observe = observe;
      disconnect = vi.fn();
    });
    const page = mount(OverviewPage, {
      global: {
        plugins: [i18n, pinia],
        stubs: { OverviewMarketPanel: true, RouterLink: { template: "<a><slot /></a>" } },
      },
    });
    try {
      await flushPromises();
      expect(observe).toHaveBeenCalledWith(page.get(".overview-quality").element);
      visibility([{ isIntersecting: false }]);
      expect(apiMocks.listDataTasks).toHaveBeenCalledTimes(1);
      expect(page.findAll(".overview-metric strong")).toHaveLength(5);
      expect(page.text()).not.toContain(i18n.global.t("overview.noAlerts"));
      visibility([{ isIntersecting: true }]);
      await flushPromises();
      expect(page.find(".overview-quality").exists()).toBe(false);
      expect(page.get(".overview-alert").text()).toContain(i18n.global.t("status.gap"));
      expect(apiMocks.overviewTrends).not.toHaveBeenCalled();
      (page.get("details").element as HTMLDetailsElement).open = true;
      await page.get("details").trigger("toggle");
      await flushPromises();
      expect(apiMocks.overviewTrends).toHaveBeenCalledWith({ days: 7 });
      expect(apiMocks.listDataTasks).toHaveBeenCalledTimes(2);
    } finally {
      page.unmount();
      vi.unstubAllGlobals();
    }
  });

  it("ignores obsolete scans, supports retry and retains the most recent task snapshot", async () => {
    apiMocks.systemHealth.mockResolvedValue({ status: "ok", services: [] });
    apiMocks.listDataTasks.mockResolvedValue([task("sync", "running", isoMinutesAgo(1))]);
    apiMocks.listBacktests.mockResolvedValue([]);
    apiMocks.listTradingTasks.mockResolvedValue([]);
    apiMocks.listNotifications.mockResolvedValue([]);
    const workspace = mountWorkspace();
    await flushPromises();
    let finish!: () => void;
    apiMocks.listDataTasks.mockReturnValueOnce(new Promise((resolve) => { finish = () => resolve([]); }));
    const first = workspace.inspectCandles();
    const signal = apiMocks.listDataTasks.mock.calls[1][1] as AbortSignal;
    await workspace.inspectCandles();
    expect(apiMocks.listDataTasks).toHaveBeenCalledTimes(2);
    expect(workspace.quality.value).toBe("checking");
    await workspace.loadOverview();
    expect(signal.aborted).toBe(true);
    finish();
    await first;
    expect(workspace.quality.value).toBe("idle");
    expect(workspace.summaryCards.value[0].value).toBe(1);
    apiMocks.listDataTasks.mockRejectedValueOnce(new Error("inspection failed"));
    await workspace.inspectCandles();
    expect(workspace.quality.value).toBe("failed");
    expect(workspace.error.value).toBe("");
    apiMocks.listDataTasks.mockResolvedValueOnce([task("sync", "running", isoMinutesAgo(1), { dataHealth: "gap" })]);
    await workspace.inspectCandles();
    expect(workspace.alerts.value.map((alert) => alert.key)).toContain("sync-gap");
  });

  it("surfaces load failures without marking the overview loaded", async () => {
    apiMocks.systemHealth.mockRejectedValue(new Error("health unavailable"));
    apiMocks.listDataTasks.mockResolvedValue([]);
    apiMocks.listBacktests.mockResolvedValue([]);
    apiMocks.listTradingTasks.mockResolvedValue([]);
    apiMocks.listNotifications.mockResolvedValue([]);

    const workspace = mountWorkspace();
    await flushPromises();

    expect(workspace.hasLoaded.value).toBe(false);
    expect(workspace.error.value).toBe("health unavailable");
  });

  it("skips admin-only system notifications for non-admin operators", async () => {
    useAuthStore().operator = operator("op_ops", "ops", "operator");
    apiMocks.systemHealth.mockResolvedValue({ status: "ok", database: "ok", checkedAt: isoMinutesAgo(1), services: [] });
    apiMocks.listDataTasks.mockResolvedValue([]);
    apiMocks.listBacktests.mockResolvedValue([]);
    apiMocks.listTradingTasks.mockResolvedValue([]);

    const workspace = mountWorkspace();
    await flushPromises();

    expect(systemApi.listNotifications).not.toHaveBeenCalled();
    expect(workspace.hasLoaded.value).toBe(true);
    expect(workspace.error.value).toBe("");
    expect(workspace.summaryCards.value.map((card) => card.key)).toEqual(["sync", "backtests", "trading", "workers"]);
    expect(workspace.depthMetrics.value.map((metric) => metric.key)).toEqual(["data-quality", "automation", "execution"]);
  });


  it("keeps the overview loaded when recent facts are degraded", async () => {
    apiMocks.systemHealth.mockResolvedValue({
      status: "ok",
      database: "ok",
      checkedAt: isoMinutesAgo(4),
      services: [],
    });
    apiMocks.listDataTasks.mockResolvedValue([
      task("sync_1", "running", isoMinutesAgo(4)),
    ]);
    apiMocks.listBacktests.mockResolvedValue([
      task("bt_1", "succeeded", isoMinutesAgo(3), { name: "Baseline" }),
    ]);
    apiMocks.listTradingTasks.mockResolvedValue([
      task("tt_1", "running", isoMinutesAgo(2), { name: "Paper", type: "paper" }),
    ]);
    apiMocks.listNotifications.mockResolvedValue([
      {
        id: "nt_1",
        channel: "ops",
        title: "filled alert",
        status: "sent",
        createdAt: isoMinutesAgo(1),
      },
    ]);
    apiMocks.overviewRecentFacts.mockRejectedValue(new Error("recent facts unavailable"));

    const workspace = mountWorkspace();
    await flushPromises();

    expect(overviewApi.recentFacts).toHaveBeenCalledTimes(1);
    expect(workspace.hasLoaded.value).toBe(true);
    expect(workspace.error.value).toBe("");
    expect(workspace.factsError.value).toBe("recent facts unavailable");
    expect(workspace.alerts.value).toEqual([
      expect.objectContaining({
        key: "recent-facts-degraded",
        label: "局部降级",
        detail: "recent facts unavailable",
      }),
    ]);
    expect(workspace.recentActivities.value.map((activity) => activity.key)).toEqual([
      "notification-nt_1",
      "交易任务-tt_1",
      "回测任务-bt_1",
      "数据同步-sync_1",
    ]);
    expect(workspace.recentActivities.value.some((activity) => activity.key.startsWith("intent-"))).toBe(false);
    expect(workspace.recentActivities.value.some((activity) => activity.key.startsWith("order-"))).toBe(false);
  });

  it("switches the recent activity window by reloading only recent facts", async () => {
    apiMocks.systemHealth.mockResolvedValue({ status: "ok", database: "ok", checkedAt: isoMinutesAgo(1), services: [] });
    apiMocks.listDataTasks.mockResolvedValue([task("sync_recent", "running", isoMinutesAgo(10))]);
    apiMocks.listBacktests.mockResolvedValue([]);
    apiMocks.listTradingTasks.mockResolvedValue([]);
    apiMocks.listNotifications.mockResolvedValue([
      { id: "nt_old", channel: "ops", title: "old alert", status: "sent", createdAt: isoDaysAgo(3) },
    ]);
    apiMocks.overviewRecentFacts
      .mockResolvedValueOnce({ orders: [], strategyIntents: [overviewIntent("si_recent", "bt_1", "backtest", "Recent", "accepted", "order", "simulate", isoMinutesAgo(5))] })
      .mockResolvedValueOnce({ orders: [], strategyIntents: [overviewIntent("si_old", "bt_2", "backtest", "Old", "accepted", "order", "simulate", isoDaysAgo(3))] });

    const workspace = mountWorkspace();
    await flushPromises();
    expect(workspace.recentActivityWindow.value).toBe("24h");
    expect(workspace.recentActivities.value.map((activity) => activity.key)).toEqual(["intent-si_recent", "数据同步-sync_recent"]);

    const beforeSwitch = Date.now();
    await workspace.setRecentActivityWindow("7d");
    await flushPromises();

    expect(systemApi.health).toHaveBeenCalledTimes(1);
    expect(dataApi.listTasks).toHaveBeenCalledTimes(1);
    expect(backtestsApi.listBacktests).toHaveBeenCalledTimes(1);
    expect(tradingApi.listTasks).toHaveBeenCalledTimes(1);
    expect(systemApi.listNotifications).toHaveBeenCalledTimes(1);
    expect(overviewApi.recentFacts).toHaveBeenCalledTimes(2);
    expect(workspace.recentActivityWindow.value).toBe("7d");
    expectRecentFactsWindowSince(beforeSwitch, 7 * 24 * 60 * 60 * 1000, 1);
    expect(workspace.recentActivities.value.map((activity) => activity.key)).toEqual(["数据同步-sync_recent", "intent-si_old", "notification-nt_old"]);
  });

  it("recalculates the recent facts window anchor on overview reload", async () => {
    const firstNow = Date.parse("2026-07-07T12:00:00Z");
    const secondNow = firstNow + 60 * 60 * 1000;
    const nowSpy = vi.spyOn(Date, "now").mockReturnValue(firstNow);

    try {
      apiMocks.systemHealth.mockResolvedValue({ status: "ok", database: "ok", checkedAt: "2026-07-07T12:00:00Z", services: [] });
      apiMocks.listDataTasks.mockResolvedValue([]);
      apiMocks.listBacktests.mockResolvedValue([]);
      apiMocks.listTradingTasks.mockResolvedValue([]);
      apiMocks.listNotifications.mockResolvedValue([]);
      apiMocks.overviewRecentFacts.mockResolvedValue({ orders: [], strategyIntents: [] });

      const workspace = mountWorkspace();
      await flushPromises();
      const firstSince = apiMocks.overviewRecentFacts.mock.calls[0]?.[0]?.since;

      nowSpy.mockReturnValue(secondNow);
      await workspace.loadOverview();
      await flushPromises();
      const secondSince = apiMocks.overviewRecentFacts.mock.calls[1]?.[0]?.since;

      expect(Date.parse(firstSince)).toBe(firstNow - 24 * 60 * 60 * 1000);
      expect(Date.parse(secondSince)).toBe(secondNow - 24 * 60 * 60 * 1000);
    } finally {
      nowSpy.mockRestore();
    }
  });
});

function mountWorkspace() {
  const holder: { workspace?: ReturnType<typeof useOverviewWorkspace> } = {};
  mount(
    {
      template: "<div />",
      setup() {
        holder.workspace = useOverviewWorkspace();
        return {};
      },
    },
    {
      global: {
        plugins: [i18n, pinia],
      },
    },
  );
  if (!holder.workspace) {
    throw new Error("overview workspace was not mounted");
  }
  return holder.workspace;
}

function expectRecentFactsWindowSince(beforeLoad: number, windowMs = 24 * 60 * 60 * 1000, callIndex = 0) {
  const options = apiMocks.overviewRecentFacts.mock.calls[callIndex]?.[0];
  expect(options).toEqual(expect.objectContaining({ limit: 8, since: expect.any(String) }));
  const since = Date.parse(options.since);
  expect(Number.isNaN(since)).toBe(false);
  expect(since).toBeGreaterThanOrEqual(beforeLoad - windowMs - 1000);
  expect(since).toBeLessThanOrEqual(Date.now() - windowMs + 1000);
}

function task(id: string, status: string, updatedAt: string, overrides: Record<string, unknown> = {}) {
  return {
    id,
    name: id,
    exchange: "binance",
    symbol: "BTCUSDT",
    interval: "1m",
    status,
    dataHealth: "ok",
    updatedAt,
    createdAt: updatedAt,
    realtimeEnabled: false,
    type: "paper",
    ...overrides,
  };
}

function overviewIntent(id: string, taskId: string, taskType: string, taskName: string, status: string, intentType: string, policy: string, createdAt: string) {
  return {
    id,
    taskId,
    taskType,
    taskName,
    exchange: "binance",
    symbol: "BTCUSDT",
    interval: "1m",
    strategyId: "ema-cross",
    intentType,
    policy,
    status,
    createdAt,
  };
}

function overviewOrder(id: string, taskId: string, taskType: string, taskName: string, side: string, price: string, quantity: string, status: string, occurredAt: string) {
  return {
    id,
    taskId,
    taskType,
    taskName,
    exchange: "binance",
    symbol: "BTCUSDT",
    interval: "1m",
    intentId: "si_bt_1",
    side,
    price,
    quantity,
    status,
    occurredAt,
  };
}

function operator(id: string, username: string, role: string) {
  return {
    id,
    username,
    role,
    enabled: true,
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-01-01T00:00:00Z",
  };
}

function isoMinutesAgo(minutes: number) {
  return new Date(Date.now() - minutes * 60 * 1000).toISOString();
}

function isoDaysAgo(days: number) {
  return new Date(Date.now() - days * 24 * 60 * 60 * 1000).toISOString();
}
