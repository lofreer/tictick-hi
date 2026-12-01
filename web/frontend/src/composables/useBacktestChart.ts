import { computed, ref, type Ref } from "vue";
import { useI18n } from "vue-i18n";

import { backtestsApi } from "@/services/api/backtests";
import { dataApi } from "@/services/api/data";
import { appColors } from "@/theme/tokens";
import type { BacktestTask, ChartCandle, ChartMarker } from "@/types/app";
import { trimDecimalZeros } from "@/utils/trimDecimalZeros";
import { marketIntervalSeconds } from "@/utils/marketIntervals";

const windowSize = 1000;

export function useBacktestChart(task: Ref<BacktestTask | null>) {
  const { t } = useI18n();
  const candles = ref<ChartCandle[]>([]);
  const chartMarkers = ref<ChartMarker[]>([]);
  const candlesLoading = ref(false);
  const candlesError = ref("");
  const markerError = ref(false);
  const selectedEnd = ref<number | null>(null);
  let revision = 0;

  const chartInterval = computed(() => task.value?.triggerMode === "minute_replay" ? "1m" : task.value?.interval ?? "1m");
  const bounds = computed(() => {
    const intervalMs = marketIntervalSeconds(chartInterval.value) * 1000;
    const start = Date.parse(task.value?.startTime ?? "");
    const end = Date.parse(task.value?.endTime ?? "");
    if (!Number.isFinite(intervalMs) || intervalMs <= 0 || !Number.isFinite(start) || !Number.isFinite(end)) return null;
    const earliest = Math.ceil(start / intervalMs) * intervalMs;
    const latest = (Math.floor(end / intervalMs) - 1) * intervalMs;
    if (latest < earliest) return null;
    const to = Math.min(latest, Math.max(earliest, selectedEnd.value ?? latest));
    const from = Math.max(earliest, to - (windowSize - 1) * intervalMs);
    return { earliest, latest, from, to, intervalMs };
  });

  function moveChart(direction: -1 | 1) {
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
    if (reset) selectedEnd.value = null;
    const current = task.value;
    const window = bounds.value;
    const request = ++revision;
    candles.value = [];
    chartMarkers.value = [];
    candlesError.value = "";
    markerError.value = false;
    candlesLoading.value = Boolean(current && window);
    if (!current || !window) return;

    try {
      const from = new Date(window.from).toISOString();
      const to = new Date(window.to).toISOString();
      const result = await dataApi.listCandles({
        exchange: current.exchange, symbol: current.symbol, interval: chartInterval.value,
        from, to, limit: windowSize,
      });
      if (request !== revision) return;
      candles.value = result;
      candlesLoading.value = false;
      if (!result.length || current.status !== "succeeded") return;
      try {
        const orders = await backtestsApi.listOrders(current.id, {
          from, to: new Date(window.to + window.intervalMs).toISOString(), limit: windowSize,
        });
        if (request !== revision) return;
        const available = new Set(result.map(({ time }) => time));
        chartMarkers.value = orders.flatMap((order): ChartMarker[] => {
          const time = Math.floor(Date.parse(order.occurredAt) / window.intervalMs) * window.intervalMs / 1000;
          if (!available.has(time)) return [];
          return [{
            id: order.id, time,
            position: order.side === "buy" ? "belowBar" : "aboveBar",
            shape: order.side === "buy" ? "arrowUp" : "arrowDown",
            color: order.side === "buy" ? appColors.success : appColors.danger,
            text: `${order.side} ${trimDecimalZeros(order.quantity)}`, size: 1.2,
          }];
        });
      } catch {
        if (request === revision) markerError.value = true;
      }
    } catch (error) {
      if (request === revision) {
        candlesError.value = error instanceof Error && error.message ? error.message : t("research.candlesLoadFailed");
      }
    } finally {
      if (request === revision) candlesLoading.value = false;
    }
  }

  return { bounds, candles, candlesError, candlesLoading, chartInterval, chartMarkers, markerError, jumpChart, loadCandles, moveChart };
}
