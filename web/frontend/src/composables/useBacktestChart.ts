// 回测详情在执行时间范围内分段加载 K 线和对应的模拟订单标记。
import { computed, onUnmounted, ref, shallowReactive, shallowRef, watch, type Ref } from "vue";
import { useI18n } from "vue-i18n";

import { backtestsApi } from "@/services/api/backtests";
import { dataApi } from "@/services/api/data";
import { appColors } from "@/theme/tokens";
import type { BacktestOrder, BacktestTask, ChartCandle, ChartMarker } from "@/types/app";
import { formatQuantity } from "@/utils/formatDecimal";
import { marketIntervalSeconds, RESEARCH_MARKET_INTERVALS } from "@/utils/marketIntervals";

// Keep every page within the provider's 1,440,000-minute aggregation budget.
function chartPeriod(interval: string) {
  const month = interval === "1M";
  const duration = marketIntervalSeconds(interval) * 1000;
  const size = Math.min(1000, Math.floor(1_440_000 / (month ? 31 * 1440 : duration / 60_000)));
  const origin = interval === "1w" ? Date.UTC(1970, 0, 5) : 0;

  function align(ms: number) {
    if (!month) return origin + Math.floor((ms - origin) / duration) * duration;
    const date = new Date(ms);
    return Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), 1);
  }

  function shift(open: number, count: number) {
    if (!month) return open + count * duration;
    const date = new Date(open);
    return date.setUTCMonth(date.getUTCMonth() + count, 1);
  }

  return { interval, size, align, shift };
}

const maxPages = 8;
type Direction = -1 | 1;
type WindowRange = { from: number; to: number; period: ReturnType<typeof chartPeriod> };
type ChartPage = WindowRange & { candles: ChartCandle[]; markers?: ChartMarker[]; markerError: boolean };

export function useBacktestChart(task: Ref<BacktestTask | null>) {
  const { t } = useI18n();
  const pages = shallowRef<ChartPage[]>([]);
  const candles = computed(() => pages.value.flatMap(page => page.candles));
  const showOrders = ref(true);
  const chartMarkers = computed(() => showOrders.value ? pages.value.flatMap(page => page.markers ?? []) : []);
  const markerError = computed(() => pages.value.some(page => page.markerError));
  const candlesLoading = ref(false);
  const candlesError = ref("");
  const paging = ref<Direction | null>(null);
  const failedDirection = ref<Direction | null>(null);
  const selectedEnd = ref<number | null>(null);
  let revision = 0;
  onUnmounted(() => { revision++; });

  function requestMarkers(page: ChartPage) {
    const current = task.value;
    if (!showOrders.value || !page.candles.length || page.markers || current?.status !== "succeeded") return;
    const request = revision;
    page.markers = [];
    page.markerError = false;
    void loadMarkers(current.id, page, () => revision === request && pages.value.includes(page) && showOrders.value);
  }
  watch(showOrders, enabled => {
    if (enabled) pages.value.forEach(requestMarkers);
  });

  const selectedInterval = ref<string | null>(null);
  const chartInterval = computed(() => selectedInterval.value ??
    (task.value?.triggerMode === "minute_replay" ? "1m" : task.value?.interval ?? "1m"));
  const bounds = computed(() => {
    const period = chartPeriod(chartInterval.value);
    const { align, shift, size } = period;
    const start = Date.parse(task.value?.startTime ?? "");
    const end = Date.parse(task.value?.endTime ?? "");
    if (!Number.isFinite(size) || !Number.isFinite(start) || !Number.isFinite(end)) return null;
    const earliest = align(start) < start ? shift(align(start), 1) : start;
    const latest = shift(align(end), -1);
    if (latest < earliest) return null;
    const to = pages.value.at(-1)?.to ?? Math.min(latest, Math.max(earliest, align(selectedEnd.value ?? latest)));
    const from = pages.value[0]?.from ?? Math.max(earliest, shift(to, 1 - size));
    return { earliest, latest, from, to, period };
  });

  async function changeInterval(interval: string, visibleEndMs?: number) {
    if (interval === chartInterval.value || !RESEARCH_MARKET_INTERVALS.some(value => value === interval)) return;
    const window = bounds.value;
    if (window && pages.value.length) {
      const last = candles.value.at(-1);
      const atEnd = window.to === window.latest && (!last || visibleEndMs === undefined || visibleEndMs >= last.time * 1000);
      selectedEnd.value = atEnd ? null : window.period.shift(visibleEndMs ?? window.to, 1) - 1;
    }
    selectedInterval.value = interval;
    await loadCandles();
  }

  function moveChart(direction: Direction) {
    const window = bounds.value;
    if (!window || candlesLoading.value) return;
    if (direction < 0 && window.from > window.earliest) {
      selectedEnd.value = window.period.shift(window.from, -1);
    } else if (direction > 0 && window.to < window.latest) {
      selectedEnd.value = window.period.shift(window.to, window.period.size);
    } else {
      return;
    }
    void loadCandles();
  }

  function jumpChart(value: number | null) {
    const window = bounds.value;
    if (!window || candlesLoading.value) return;
    selectedEnd.value = value;
    void loadCandles();
  }

  async function loadCandles(reset = false) {
    revision++;
    if (reset) {
      selectedEnd.value = null;
      selectedInterval.value = null;
    }
    pages.value = [];
    paging.value = null;
    failedDirection.value = null;
    candlesError.value = "";
    const window = bounds.value;
    candlesLoading.value = Boolean(task.value && window);
    if (task.value && window) await loadPage(task.value, window);
  }

  async function extendChart(direction: Direction) {
    const window = bounds.value;
    if (!task.value || !window || !pages.value.length || paging.value || candlesLoading.value) return;
    const { earliest, latest, from, to, period } = window;
    const { shift, size } = period;
    // Query adjacent open times, even when the edge of a page has missing market data.
    const next = direction < 0
      ? { from: Math.max(earliest, shift(from, -size)), to: shift(from, -1) }
      : { from: shift(to, 1), to: Math.min(latest, shift(to, size)) };
    if (next.from > next.to) return;

    paging.value = direction;
    failedDirection.value = null;
    await loadPage(task.value, { ...next, period }, direction);
  }

  async function loadPage(current: BacktestTask, range: WindowRange, direction?: Direction) {
    const request = revision;
    try {
      const result = await dataApi.listCandles({
        exchange: current.exchange, symbol: current.symbol, interval: range.period.interval,
        from: new Date(range.from).toISOString(), to: new Date(range.to).toISOString(), limit: range.period.size,
      });
      if (request !== revision) return;
      const page = shallowReactive<ChartPage>({ ...range, candles: result, markerError: false });
      pages.value = direction === -1
        ? [page, ...pages.value].slice(0, maxPages)
        : [...pages.value, page].slice(-maxPages);
      requestMarkers(page);
    } catch (error) {
      if (request !== revision) return;
      if (direction) failedDirection.value = direction;
      else candlesError.value = error instanceof Error && error.message ? error.message : t("research.candlesLoadFailed");
    } finally {
      if (request === revision) {
        candlesLoading.value = false;
        paging.value = null;
      }
    }
    // One monthly page has only 32 bars, fewer than MACD's 34-bar warm-up.
    if (request === revision && !direction && range.period.interval === "1M" && candles.value.length === range.period.size) {
      void extendChart(-1);
    }
  }

  return {
    bounds, candles, candlesError, candlesLoading, chartInterval, chartMarkers, markerError, paging, failedDirection,
    showOrders, changeInterval, extendChart, jumpChart, loadCandles, moveChart,
  };
}

// A single daily or weekly bar can contain thousands of minute-replay orders.
async function loadMarkers(id: string, page: ChartPage, active: () => boolean) {
  const { align, shift } = page.period;
  const from = new Date(page.from).toISOString();
  const to = new Date(shift(page.to, 1)).toISOString();
  const available = new Set(page.candles.map(({ time }) => time));
  const groups = new Map<string, { order: BacktestOrder; time: number; count: number }>();
  const limit = 5000;
  try {
    for (let offset = 0; ; offset += limit) {
      const orders = await backtestsApi.listOrders(id, { from, to, limit, offset });
      if (!active()) {
        page.markers = undefined;
        return;
      }
      for (const order of orders) {
        const time = align(Date.parse(order.occurredAt)) / 1000;
        if (!available.has(time)) continue;
        const key = time + order.side;
        const group = groups.get(key);
        if (group) group.count++;
        else groups.set(key, { order, time, count: 1 });
      }
      if (orders.length < limit) break;
    }
    const dense = groups.size > page.candles.length / 2;
    page.markers = Array.from(groups.values(), ({ order, time, count }) => ({
      id: order.id, time,
      position: order.side === "buy" ? "belowBar" : "aboveBar",
      shape: order.side === "buy" ? "arrowUp" : "arrowDown",
      color: order.side === "buy" ? appColors.success : appColors.danger,
      text: dense ? undefined : order.side + " " + (count > 1 ? "×" + count : formatQuantity(order.quantity)),
      size: dense ? 0.6 : 1.2,
    }));
  } catch {
    page.markers = undefined;
    page.markerError = true;
  }
}
