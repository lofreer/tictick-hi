import { onUnmounted, ref } from "vue";

import { errorMessage, previousCandleWindow } from "@/composables/researchWorkspaceHelpers";
import { useCandlePolling } from "@/composables/useCandlePolling";
import { dataApi } from "@/services/api/data";
import type { CandleResult, ChartCandle } from "@/types/app";
import { nextMarketCandleTime } from "@/utils/marketIntervals";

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

  useCandlePolling(async () => {
    if (shouldPoll() && !candlesLoading.value) await fetchCandles(true);
  });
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

      const result = await dataApi.getCandles(request);
      if (id !== requestId) return;
      candlesError.value = "";
      let missed: ChartCandle[] = [];
      const priorClosed = background ? candles.value.filter((candle) => candle.isClosed !== false) : [];
      const newestLoadedTime = priorClosed.at(-1)?.time;
      if (background && newestLoadedTime !== undefined) {
        missed = await readPollingGap(request, result, newestLoadedTime, id);
        if (id !== requestId) return;
      }
      candleResult.value = result;
      if (!background) {
        historyPage = result;
        mergeCandles([], result.candles);
      } else {
        mergeCandles(candles.value.filter((candle) => candle.isClosed !== false), missed.concat(result.candles));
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

  return { candleResult, candles, candlesError, candlesLoading, historyLoading, loadCandles, loadEarlierCandles };
}
