import { onUnmounted, ref } from "vue";

import { errorMessage } from "@/composables/researchWorkspaceHelpers";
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
  const candles = ref<ChartCandle[]>([]);
  const candlesLoading = ref(false);
  const candlesError = ref("");
  let requestId = 0;

  useCandlePolling(async () => {
    if (shouldPoll() && !candlesLoading.value) await fetchCandles(true);
  });
  onUnmounted(() => { requestId++; });

  async function loadCandles() {
    await fetchCandles(false);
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
      if (!background || JSON.stringify(result) !== JSON.stringify(candleResult.value)) {
        candleResult.value = result;
        candles.value = result.candles;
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

  return { candleResult, candles, candlesError, candlesLoading, loadCandles };
}
