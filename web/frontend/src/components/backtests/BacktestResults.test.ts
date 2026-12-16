// 验证回测结果的精度、分页、补线标记和参数快照。
import { flushPromises, mount } from "@vue/test-utils";
import { NPagination } from "naive-ui";
import { afterEach, describe, expect, it, vi } from "vitest";

import { i18n } from "@/i18n";
import { backtestsApi } from "@/services/api/backtests";
import type { BacktestTask, StrategyIntent } from "@/types/app";
import { groupedAmount, netProfit } from "@/utils/formatDecimal";
import BacktestResults from "./BacktestResults.vue";

const time = "2026-01-01T12:34:56Z";
const task: BacktestTask = {
  id: "bt-1", name: "cross", startTime: time, endTime: "2026-02-01T12:34:56Z",
  createdAt: time, updatedAt: time, status: "succeeded", attemptCount: 1,
  exchange: "binance", symbol: "BTCUSDT", interval: "5m", triggerMode: "minute_replay",
  feeBps: "1", slippageBps: "0", initialBalance: "10000", strategyId: "ema-cross",
  strategyParams: { fastPeriod: 12, slowPeriod: 26, orderSize: 0.01, signalMode: "order" },
  resultSummary: {
    returnPct: "-77.5792", finalEquity: "2242.0800", totalOrders: 176154, totalIntents: 176159,
    filledMinuteCount: 8216, filledExecutionCandleCount: 8200, candleSource: "native", executionInterval: "1m",
  },
};
const intent: StrategyIntent = {
  id: "si", taskId: task.id, taskType: "backtest", strategyId: task.strategyId, idempotencyKey: "key",
  createdAt: task.endTime!, intentType: "order", status: "accepted", policy: "simulate",
  payload: { occurredAt: time, side: "sell", price: "9000", quantity: "0.0004", filledMinutes: 2 },
};
const order = {
  id: "o", backtestId: task.id, occurredAt: time, side: "buy", price: "9940", quantity: "0.0100", status: "filled",
};

function setup(overrides: Partial<BacktestTask> = {}) {
  const orders = vi.spyOn(backtestsApi, "listOrders").mockResolvedValue([order]);
  const intents = vi.spyOn(backtestsApi, "listIntents").mockResolvedValue([intent]);
  const wrapper = mount(BacktestResults, {
    props: { task: { ...task, ...overrides } }, global: { plugins: [i18n] },
  });
  const tab = async (name: string) => {
    await wrapper.get(`.n-tabs-tab[data-name="${name}"] button`).trigger("click");
    await flushPromises();
  };
  return { wrapper, tab, orders, intents };
}

afterEach(() => {
  vi.restoreAllMocks();
  i18n.global.locale.value = "zh-CN";
});

describe("backtest results", () => {
  it("rounds only the difference and preserves signs, large balances and zero", () => {
    expect(netProfit("9007199254740993.005", "9007199254740992.0049")).toBe("1.00");
    expect(netProfit("-0.005", "10.000")).toBe("-10.01");
    expect(netProfit("1.001", "1.005")).toBe("0.00");
    expect(netProfit(undefined, "100")).toBe("—");
    expect(netProfit("", "10")).toBe("—");
    expect(groupedAmount("999999.9999")).toBe("1,000,000.00");
    expect(groupedAmount(0)).toBe("0.00");
  });

  it("shows signed outcomes, distinct gap counts and the first 50 orders before requesting intents", async () => {
    const { wrapper, orders, intents } = setup();
    await flushPromises();
    expect(wrapper.findAll(".result-metrics dd").map(node => node.text())).toEqual([
      "-77.58%", "-7,757.92", "2,242.08", "10,000.00",
    ]);
    expect(wrapper.findAll(".loss")).toHaveLength(2);
    expect(wrapper.get(".gap-note summary").text()).toMatch(/8,216.*8,200/);
    expect(wrapper.get(".gap-note p").text()).toContain("前收盘价");
    expect(wrapper.get(".result-context").text()).toContain("EMA 交叉 · 12 / 26");
    expect(wrapper.findAll(".fact-tab small").map(el => el.text())).toEqual(["176,154", "176,159"]);
    expect(wrapper.get('button[aria-pressed="true"]').text()).toContain("订单");
    expect(orders).toHaveBeenCalledWith(task.id, { offset: 0, limit: 50 });
    expect(intents).not.toHaveBeenCalled();
    expect(wrapper.get("tbody tr").text()).toContain("9,940.00");
    wrapper.unmount();
  });

  it("keeps page state between tabs and distinguishes an accepted intent from a simulated fill", async () => {
    const { wrapper, orders, intents, tab } = setup();
    await flushPromises();
    wrapper.getComponent(NPagination).vm.$emit("update:page", 2);
    await flushPromises();
    expect(orders).toHaveBeenLastCalledWith(task.id, { limit: 50, offset: 50 });
    await tab("intents");
    expect(intents).toHaveBeenCalledWith(task.id, { limit: 50, offset: 0 });
    const table = wrapper.get('table[aria-label="策略意图"]');
    expect(table.get("time").attributes("datetime")).toBe(time);
    for (const text of ["卖出", "9,000.00", "0.0004", "订单", "模拟", "已接收", "补线跳过成交"]) {
      expect(table.text()).toContain(text);
    }
    await tab("orders");
    expect(wrapper.getComponent(NPagination).props("page")).toBe(2);
    expect(orders).toHaveBeenCalledTimes(2);
    wrapper.unmount();
  });

  it("retries the requested page and tolerates notification payloads without order fields", async () => {
    const { wrapper, orders, intents, tab } = setup();
    await flushPromises();
    orders.mockRejectedValueOnce(new Error("offline"));
    wrapper.getComponent(NPagination).vm.$emit("update:page", 3);
    await flushPromises();
    expect(wrapper.text()).toContain("offline");
    await wrapper.get(".state-block button").trigger("click");
    await flushPromises();
    expect(orders).toHaveBeenLastCalledWith(task.id, { limit: 50, offset: 100 });
    intents.mockResolvedValueOnce([{ ...intent, payload: {}, intentType: "notification" }]);
    await tab("intents");
    const table = wrapper.get('table[aria-label="策略意图"]');
    expect(table.get("time").attributes("datetime")).toBe(intent.createdAt);
    expect(table.text()).toContain("通知");
    expect(table.text()).not.toContain("卖出");
    wrapper.unmount();
  });

  it("keeps exact times, original strategy parameters and execution settings together", async () => {
    const { wrapper, tab, intents } = setup({ strategyParams: { ...task.strategyParams, custom: false } });
    await tab("settings");
    const text = wrapper.get(".settings").text();
    for (const value of ["快线周期12", "慢线周期26", "生成订单", "customfalse", "策略周期5m", "执行周期1m", "原始数据", ":34:56"]) {
      expect(text).toContain(value);
    }
    expect(intents).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it("leaves incomplete metrics blank, with no made-up count or gap alert", async () => {
    const { wrapper, orders } = setup({ status: "running", resultSummary: {} });
    await flushPromises();
    expect(wrapper.findAll(".result-metrics dd").map(node => node.text())).toEqual(["—", "—", "—", "10,000.00"]);
    expect(wrapper.find(".fact-tab small").exists()).toBe(false);
    expect(wrapper.find(".gap-note").exists()).toBe(false);
    expect(orders).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it("handles empty results and alternative strategies in English", async () => {
    i18n.global.locale.value = "en-US";
    const { wrapper, orders, tab } = setup({
      resultSummary: { totalIntents: 0, orderCount: 0, returnPct: "1", finalEquity: "10100" },
      strategyId: "breakout-range", strategyParams: { lookback: 10, signalMode: "notification", side: "both" },
    });
    await flushPromises();
    expect(orders).not.toHaveBeenCalled();
    expect(wrapper.findAll(".gain")).toHaveLength(2);
    expect(wrapper.get(".fact-tab small").text()).toBe("0");
    await tab("settings");
    expect(wrapper.get(".settings").text()).toContain("Range Breakout");
    expect(wrapper.get(".settings").text()).toContain("Notifications only");
    wrapper.unmount();
  });
});
