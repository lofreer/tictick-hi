import { onUnmounted, ref } from "vue";

import { errorMessage, previousCandleWindow } from "@/composables/researchWorkspaceHelpers";
import { useCandlePolling } from "@/composables/useCandlePolling";
import { dataApi } from "@/services/api/data";
import type { CandleResult, ChartCandle } from "@/types/app";
import { nextMarketCandleTime } from "@/utils/marketIntervals";

const incrementalCandleLimit = 16;
const maxChartSnapshots = 8;

type Options = {
  query: () => Parameters<typeof dataApi.getCandles>[0] | null;
  shouldPoll: () => boolean;
  t: (key: string) => string;
};

export function useResearchCandles({ query, shouldPoll, t }: Options) {
  const candleResult = ref<CandleResult | null>(null);
  const candles = ref<ChartCandle[]>([]);
  const historyLoading = ref(false);
  let historyPage: CandleResult | null = null;
  let exhaustedHistory = false;
  let historyGeneration = 0;
  const candlesLoading = ref(false);
  const candlesError = ref("");
  let requestId = 0;
  let activeSnapshotKey: string | undefined;
  const chartSnapshots = new Map<string, CandleResult>();

  let pendingLatest = false;
  async function loadLatestCandles() {
    if (!shouldPoll() || candlesLoading.value || pendingLatest) return;
    pendingLatest = true;
    try {
      await fetchCandles(true);
    } finally {
      pendingLatest = false;
    }
  }

  useCandlePolling(loadLatestCandles);
  onUnmounted(() => { requestId++; historyGeneration++; });

  async function loadCandles() {
    historyGeneration++;
    historyLoading.value = false;
    historyPage = null;
    exhaustedHistory = false;
    await fetchCandles(false);
  }

  async function loadEarlierCandles() {
    if (candlesLoading.value || historyLoading.value || exhaustedHistory) return;
    const previous = previousCandleWindow(historyPage ?? candleResult.value);
    const selected = query();
    if (!previous || !selected) return;

    const { exchange, symbol, interval } = selected;
    const generation = historyGeneration;
    historyLoading.value = true;
    try {
      const result = await dataApi.getCandles({ exchange, symbol, interval, ...previous });
      if (generation !== historyGeneration) return;

      // A delayed historical response must not replace a more recent snapshot.
      mergeCandles(result.candles, candles.value);
      historyPage = result;
      const nextWindow = previousCandleWindow(result);
      exhaustedHistory = !nextWindow || JSON.stringify(nextWindow) === JSON.stringify(previous);
    } catch {
      // Keep the visible window intact. The next gesture can retry this page.
    } finally {
      if (generation === historyGeneration) historyLoading.value = false;
    }
  }

  async function fetchCandles(background: boolean) {
    const id = ++requestId;
    if (!background) {
      candlesLoading.value = true;
      candlesError.value = "";
    }
    try {
      const request = query();
      if (!request) {
        if (!background) {
          candles.value = [];
          candleResult.value = null;
          candlesError.value = t("research.invalidSymbolFormat");
        }
        return;
      }

      const snapshotKey = request.includeCurrent && !request.from && !request.to &&
        !request.cursor && request.interval !== "1m"
        ? JSON.stringify([request.exchange, request.symbol, request.interval, request.limit])
        : undefined;
      const cached = !background && snapshotKey && snapshotKey !== activeSnapshotKey
        ? chartSnapshots.get(snapshotKey)
        : undefined;
      if (!background) activeSnapshotKey = snapshotKey;

      const last = background ? candles.value.at(-1) : undefined;
      const priorClosed = last ? candles.value.filter((candle) => candle.isClosed !== false) : [];
      const newestLoadedTime = priorClosed.at(-1)?.time;
      const start = last && (last.isClosed === false ? last.time : nextMarketCandleTime(last.time, request.interval));
      const incremental = start !== undefined && Number.isFinite(start);
      const result = await dataApi.getCandles(incremental
        ? { ...request, from: new Date(start * 1000).toISOString(), limit: incrementalCandleLimit }
        : cached ? { ...request, resumeFrom: cached.historyBefore, historyRevision: cached.historyRevision }
        : request);
      if (id !== requestId) return;
      candlesError.value = "";
      let missed: ChartCandle[] = [];
      if (background && newestLoadedTime !== undefined) {
        missed = await readPollingGap(request, result, newestLoadedTime, id);
        if (id !== requestId) return;
      }
      if (!incremental) {
        if (cached && result.resumed) {
          const before = Date.parse(cached.historyBefore ?? "") / 1000;
          mergeCandles(cached.candles.filter((candle) => candle.time < before), result.candles);
          const gaps = cached.gaps.filter((gap) => Date.parse(gap.to) / 1000 <= before).concat(result.gaps);
          candleResult.value = {
            ...cached,
            candles: candles.value,
            gaps,
            health: gaps.length > 0 ? "gap" : result.health,
            window: { from: cached.window.from, to: result.window.to, count: candles.value.length },
          };
          historyPage = cached;
        } else {
          candleResult.value = result;
          historyPage = result;
          mergeCandles([], result.candles);
          if (snapshotKey) {
            chartSnapshots.delete(snapshotKey);
            if (result.historyBefore && result.historyRevision && result.candles.some(
              (candle) => candle.time < Date.parse(result.historyBefore ?? "") / 1000,
            )) {
              chartSnapshots.set(snapshotKey, result);
              const oldest = chartSnapshots.keys().next().value;
              if (chartSnapshots.size > maxChartSnapshots && oldest) chartSnapshots.delete(oldest);
            }
          }
        }
      } else {
        mergeCandles(candles.value.filter((candle) => candle.isClosed !== false), missed.concat(result.candles));
        const snapshot = candleResult.value;
        if (snapshot && result.window.to) {
          const from = snapshot.window.from ?? result.window.from;
          const fromSeconds = from ? Date.parse(from) / 1000 : -Infinity;
          candleResult.value = {
            ...snapshot,
            window: { from, to: result.window.to, count: candles.value.filter((candle) => candle.time >= fromSeconds).length },
          };
        }
      }
    } catch (error) {
      if (id !== requestId || background) return;
      candles.value = [];
      candleResult.value = null;
      candlesError.value = errorMessage(error, t("research.candlesLoadFailed"));
    } finally {
      if (id === requestId && !background) candlesLoading.value = false;
    }
  }

  async function readPollingGap(
    { exchange, symbol, interval }: NonNullable<ReturnType<Options["query"]>>,
    result: CandleResult,
    newestLoadedTime: number,
    id: number,
  ) {
    // Catch up through stored pages if a suspended tab missed an entire latest window.
    const missed: ChartCandle[][] = [];
    const seen = new Set<string>();
    const nextExpectedTime = nextMarketCandleTime(newestLoadedTime, interval);
    let page = result;
    while (id === requestId && (page.candles[0]?.time ?? -Infinity) > nextExpectedTime) {
      const previous = previousCandleWindow(page);
      const key = JSON.stringify(previous);
      if (!previous || seen.has(key)) break;
      seen.add(key);
      page = await dataApi.getCandles({ exchange, symbol, interval, ...previous });
      missed.push(page.candles.filter((candle) => candle.time > newestLoadedTime));
    }
    return missed.reverse().flat();
  }

  function mergeCandles(olderSnapshot: ChartCandle[], newerSnapshot: ChartCandle[]) {
    const byTime = new Map<number, ChartCandle>();
    for (const candle of olderSnapshot) byTime.set(candle.time, candle);
    for (const candle of newerSnapshot) byTime.set(candle.time, candle);
    const merged = Array.from(byTime.values()).sort((left, right) => left.time - right.time);
    if (JSON.stringify(merged) !== JSON.stringify(candles.value)) candles.value = merged;
  }

  return { candleResult, candles, candlesError, candlesLoading, historyLoading, loadCandles, loadEarlierCandles, loadLatestCandles };
}
