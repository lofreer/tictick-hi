import { computed, onUnmounted, ref } from "vue";

import { errorMessage, previousCandleWindow } from "@/composables/researchWorkspaceHelpers";
import { useCandlePolling } from "@/composables/useCandlePolling";
import { dataApi } from "@/services/api/data";
import type { CandleResult, ChartCandle } from "@/types/app";

type Options = {
  query: () => Parameters<typeof dataApi.getCandles>[0] | null;
  shouldPoll: () => boolean;
  t: (key: string) => string;
};

export function useResearchCandles({ query, shouldPoll, t }: Options) {
  const candleResult = ref<CandleResult | null>(null);
  const currentCandles = ref<ChartCandle[]>([]);
  const earlierCandles = ref<ChartCandle[]>([]);
  const candles = computed(() => earlierCandles.value.concat(currentCandles.value));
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
    earlierCandles.value = [];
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

      const first = candles.value[0]?.time ?? Infinity;
      const older = result.candles.filter((candle) => candle.time < first);
      earlierCandles.value = older.concat(earlierCandles.value);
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
          currentCandles.value = [];
          candleResult.value = null;
          candlesError.value = t("research.invalidSymbolFormat");
        }
        return;
      }

      const result = await dataApi.getCandles(request);
      if (id !== requestId) return;
      candlesError.value = "";
      if (!background || JSON.stringify(result) !== JSON.stringify(candleResult.value)) {
        candleResult.value = result;
        if (background && earlierCandles.value.length && result.candles.length) {
          const firstNew = result.candles[0].time;
          earlierCandles.value = earlierCandles.value.concat(currentCandles.value)
            .filter((candle) => candle.time < firstNew);
        }
        currentCandles.value = result.candles;
      }
    } catch (error) {
      if (id !== requestId || background) return;
      currentCandles.value = [];
      candleResult.value = null;
      candlesError.value = errorMessage(error, t("research.candlesLoadFailed"));
    } finally {
      if (id === requestId && !background) candlesLoading.value = false;
    }
  }

  return { candleResult, candles, candlesError, candlesLoading, historyLoading, loadCandles, loadEarlierCandles };
}
