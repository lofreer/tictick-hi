// 回测图表按时间补读相邻 K 线与模拟订单的回归测试。
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, expect, it, vi } from "vitest";
import { ref } from "vue";

import { i18n } from "@/i18n";
import { backtestsApi } from "@/services/api/backtests";
import { dataApi } from "@/services/api/data";
import type { BacktestTask, ChartCandle } from "@/types/app";
import { useBacktestChart } from "./useBacktestChart";

const minute = 60_000;
const iso = (n: number) => new Date(n * minute).toISOString();
const bar = (n: number) => ({ time: n * 60, open: 1, high: 1, low: 1, close: 1, volume: 1 });
const order = (n: number) => ({
  id: String(n), backtestId: "bt", occurredAt: iso(n + 0.5), price: "1", quantity: "0.1", side: "buy", status: "filled",
});

function setup(end = 2500.5) {
  const task = ref({
    id: "bt", exchange: "binance", symbol: "BTCUSDT", interval: "4h", triggerMode: "minute_replay",
    startTime: iso(0.5), endTime: iso(end), status: "succeeded",
  } as BacktestTask);
  const list = vi.spyOn(dataApi, "listCandles").mockImplementation(async ({ from, to, interval }) => {
    const start = Date.parse(from!) / minute;
    const step = interval === "5m" ? 5 : 1;
    return Array.from({ length: (Date.parse(to!) / minute - start) / step + 1 }, (_, i) => bar(start + i * step));
  });
  const orders = vi.spyOn(backtestsApi, "listOrders").mockImplementation(async (_, page) => [order(Date.parse(page!.from!) / minute)]);
  let chart!: ReturnType<typeof useBacktestChart>;
  const wrapper = mount({
    setup() { chart = useBacktestChart(task); return () => null; },
  }, { global: { plugins: [i18n] } });
  return { chart, list, orders, wrapper, task };
}

afterEach(() => vi.restoreAllMocks());

it("extends a historical window on both sides without reloading or crossing the first and last complete candles", async () => {
  const { chart, list, orders, wrapper } = setup();
  await chart.loadCandles(true);
  await chart.extendChart(1);
  expect(list).toHaveBeenCalledTimes(1);
  chart.moveChart(-1);
  await flushPromises();
  expect(chart.bounds.value).toMatchObject({ from: 500 * minute, to: 1499 * minute });
  await chart.extendChart(-1);
  await chart.extendChart(1);
  await chart.extendChart(-1);
  await chart.extendChart(1);
  expect(list.mock.calls.map(([q]) => [q.interval, q.from, q.to])).toEqual([
    ["1m", iso(1500), iso(2499)], ["1m", iso(500), iso(1499)],
    ["1m", iso(1), iso(499)], ["1m", iso(1500), iso(2499)],
  ]);
  expect(orders.mock.calls.slice(2).map(([, q]) => [q?.from, q?.to])).toEqual([
    [iso(1), iso(500)], [iso(1500), iso(2500)],
  ]);
  expect(chart.candles.value.map(c => c.time)).toEqual(Array.from({ length: 2499 }, (_, i) => (i + 1) * 60));
  expect(chart.chartMarkers.value.map(m => m.id)).toEqual(["1", "500", "1500"]);
  expect(chart.bounds.value).toMatchObject({ from: minute, to: 2499 * minute });
  wrapper.unmount();
});

it("coalesces drag events, keeps the canvas data on failure, and ignores a superseded request", async () => {
  const { chart, list, wrapper } = setup();
  await chart.loadCandles(true);
  const initial = chart.candles.value;
  list.mockRejectedValueOnce(new Error("offline"));
  await chart.extendChart(-1);
  expect(chart.candlesError.value).toBe("");
  expect(chart.failedDirection.value).toBe(-1);
  expect(chart.candles.value).toBe(initial);
  let complete!: (bars: ChartCandle[]) => void;
  list.mockReturnValueOnce(new Promise(resolve => { complete = resolve; }));
  const pending = chart.extendChart(-1);
  expect(chart.failedDirection.value).toBeNull();
  await chart.extendChart(-1);
  expect(list).toHaveBeenCalledTimes(3);
  expect(list.mock.calls[1]).toEqual(list.mock.calls[2]);
  expect(chart.candlesLoading.value).toBe(false);
  expect(chart.candles.value).toBe(initial);
  chart.jumpChart(250 * minute);
  await flushPromises();
  complete([bar(500)]);
  await pending;
  expect(chart.candles.value.at(-1)?.time).toBe(250 * 60);
  expect(chart.chartMarkers.value.map(m => m.id)).toEqual(["1"]);
  wrapper.unmount();
});

it("reloads evicted candles and markers without duplicates when reversing a long drag", async () => {
  const { chart, list, wrapper } = setup(12000);
  await chart.loadCandles(true);
  for (let i = 0; i < 9; i++) await chart.extendChart(-1);
  expect(chart.bounds.value).toMatchObject({ from: 2000 * minute, to: 9999 * minute });
  await chart.extendChart(1);
  expect(list.mock.calls.at(-1)?.[0]).toMatchObject({ from: iso(10000), to: iso(10999) });
  expect(chart.candles.value).toHaveLength(8000);
  expect(chart.candles.value.map(c => c.time)).toEqual(Array.from({ length: 8000 }, (_, i) => (3000 + i) * 60));
  expect(chart.chartMarkers.value.map(m => m.id)).toEqual(["3000", "4000", "5000", "6000", "7000", "8000", "9000", "10000"]);
  wrapper.unmount();
});

it("retries the same closed-candle window after a failure and stops at the backtest end", async () => {
  const { chart, task, list, wrapper } = setup(6005);
  task.value.triggerMode = "closed_candle";
  task.value.interval = "5m";
  chart.jumpChart(5002 * minute);
  await flushPromises();
  list.mockRejectedValueOnce(new Error("timeout"));
  await chart.extendChart(1);
  expect(chart.failedDirection.value).toBe(1);
  expect(chart.candles.value.at(-1)?.time).toBe(5000 * 60);
  await chart.extendChart(1);
  await chart.extendChart(1);
  expect(list).toHaveBeenCalledTimes(3);
  expect(list.mock.calls[1]).toEqual(list.mock.calls[2]);
  expect(list.mock.calls[2][0]).toMatchObject({ from: iso(5005), to: iso(6000), interval: "5m" });
  expect(chart.failedDirection.value).toBeNull();
  expect(chart.bounds.value?.to).toBe(6000 * minute);
  wrapper.unmount();
});

it("uses requested boundaries across sparse pages and keeps late markers attached to their own pages", async () => {
  const { chart, list, orders, wrapper } = setup(4000);
  let complete!: (result: ReturnType<typeof order>[]) => void;
  orders.mockReturnValueOnce(new Promise(resolve => { complete = resolve; }));
  list.mockResolvedValueOnce([bar(3005)]).mockResolvedValueOnce([bar(2000), bar(2995)]);
  void chart.loadCandles(true);
  await flushPromises();
  await chart.extendChart(-1);
  expect(list.mock.calls[1][0]).toMatchObject({ from: iso(2000), to: iso(2999) });
  complete([order(3000), order(3005)]);
  await flushPromises();
  expect(chart.chartMarkers.value.map(m => m.id)).toEqual(["2000", "3005"]);
  wrapper.unmount();
});
