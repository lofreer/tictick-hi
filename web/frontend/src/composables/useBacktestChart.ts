// 回测详情在执行时间范围内分段加载 K 线和对应的模拟订单标记。
import { computed, onUnmounted, ref, shallowReactive, shallowRef, type Ref } from "vue";
import { useI18n } from "vue-i18n";

import { backtestsApi } from "@/services/api/backtests";
import { dataApi } from "@/services/api/data";
import { appColors } from "@/theme/tokens";
import type { BacktestTask, ChartCandle, ChartMarker } from "@/types/app";
import { formatQuantity } from "@/utils/formatDecimal";
import { marketIntervalSeconds } from "@/utils/marketIntervals";

const windowSize = 1000;
const maxPages = 8;
type Direction = -1 | 1;
type WindowRange = { from: number; to: number; intervalMs: number };
type ChartPage = WindowRange & { candles: ChartCandle[]; markers: ChartMarker[]; markerError: boolean };

export function useBacktestChart(task: Ref<BacktestTask | null>) {
  const { t } = useI18n();
  const pages = shallowRef<ChartPage[]>([]);
  const candles = computed(() => pages.value.flatMap(page => page.candles));
  const chartMarkers = computed(() => pages.value.flatMap(page => page.markers));
  const markerError = computed(() => pages.value.some(page => page.markerError));
  const candlesLoading = ref(false);
  const candlesError = ref("");
  const paging = ref<Direction | null>(null);
  const failedDirection = ref<Direction | null>(null);
  const selectedEnd = ref<number | null>(null);
  let revision = 0;
  onUnmounted(() => { revision++; });

  const chartInterval = computed(() => task.value?.triggerMode === "minute_replay" ? "1m" : task.value?.interval ?? "1m");
  const bounds = computed(() => {
    const intervalMs = marketIntervalSeconds(chartInterval.value) * 1000;
    const start = Date.parse(task.value?.startTime ?? "");
    const end = Date.parse(task.value?.endTime ?? "");
    if (!Number.isFinite(intervalMs) || intervalMs <= 0 || !Number.isFinite(start) || !Number.isFinite(end)) return null;
    const earliest = Math.ceil(start / intervalMs) * intervalMs;
    const latest = (Math.floor(end / intervalMs) - 1) * intervalMs;
    if (latest < earliest) return null;
    const to = pages.value.at(-1)?.to ?? Math.min(latest, Math.max(earliest, selectedEnd.value ?? latest));
    const from = pages.value[0]?.from ?? Math.max(earliest, to - (windowSize - 1) * intervalMs);
    return { earliest, latest, from, to, intervalMs };
  });

  function moveChart(direction: Direction) {
    const window = bounds.value;
    if (!window || candlesLoading.value) return;
    if (direction < 0 && window.from > window.earliest) {
      selectedEnd.value = window.from - window.intervalMs;
    } else if (direction > 0 && window.to < window.latest) {
      selectedEnd.value = window.to + windowSize * window.intervalMs;
    } else {
      return;
    }
    void loadCandles();
  }

  function jumpChart(value: number | null) {
    const window = bounds.value;
    if (!window || candlesLoading.value) return;
    selectedEnd.value = value === null ? null : Math.floor(value / window.intervalMs) * window.intervalMs;
    void loadCandles();
  }

  async function loadCandles(reset = false) {
    revision++;
    if (reset) selectedEnd.value = null;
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
    const { earliest, latest, from, to, intervalMs } = window;
    // Query adjacent open times, even when the edge of a page has missing market data.
    const next = direction < 0
      ? { from: Math.max(earliest, from - windowSize * intervalMs), to: from - intervalMs }
      : { from: to + intervalMs, to: Math.min(latest, to + windowSize * intervalMs) };
    if (next.from > next.to) return;

    paging.value = direction;
    failedDirection.value = null;
    await loadPage(task.value, { ...next, intervalMs }, direction);
  }

  async function loadPage(current: BacktestTask, range: WindowRange, direction?: Direction) {
    const request = revision;
    try {
      const result = await dataApi.listCandles({
        exchange: current.exchange, symbol: current.symbol, interval: chartInterval.value,
        from: new Date(range.from).toISOString(), to: new Date(range.to).toISOString(), limit: windowSize,
      });
      if (request !== revision) return;
      const page = shallowReactive<ChartPage>({ ...range, candles: result, markers: [], markerError: false });
      pages.value = direction === -1
        ? [page, ...pages.value].slice(0, maxPages)
        : [...pages.value, page].slice(-maxPages);
      if (result.length && current.status === "succeeded") void loadMarkers(current.id, page);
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
  }

  return {
    bounds, candles, candlesError, candlesLoading, chartInterval, chartMarkers, markerError, paging, failedDirection,
    extendChart, jumpChart, loadCandles, moveChart,
  };
}

// Late order responses can only update their own page, even after a jump or eviction.
async function loadMarkers(id: string, page: ChartPage) {
  try {
    const orders = await backtestsApi.listOrders(id, {
      from: new Date(page.from).toISOString(), to: new Date(page.to + page.intervalMs).toISOString(), limit: windowSize,
    });
    const available = new Set(page.candles.map(({ time }) => time));
    page.markers = orders.flatMap((order): ChartMarker[] => {
      const time = Math.floor(Date.parse(order.occurredAt) / page.intervalMs) * page.intervalMs / 1000;
      if (!available.has(time)) return [];
      return [{
        id: order.id, time,
        position: order.side === "buy" ? "belowBar" : "aboveBar",
        shape: order.side === "buy" ? "arrowUp" : "arrowDown",
        color: order.side === "buy" ? appColors.success : appColors.danger,
        text: `${order.side} ${formatQuantity(order.quantity)}`, size: 1.2,
      }];
    });
  } catch {
    page.markerError = true;
  }
}
