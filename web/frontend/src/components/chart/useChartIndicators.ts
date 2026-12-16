// 研究和回测共用指标默认值，每张图独立保存本次查看的设置。
import { computed, reactive, type Ref } from "vue";
import { defaultMACDPeriods, movingAveragePresets, type ResearchIndicators } from "./researchIndicators";

export function useChartIndicators(interval: Ref<string>, previewLast?: Ref<boolean>) {
  const settings = reactive({
    movingAverages: movingAveragePresets.map(({ key, period }) => ({
      key, defaultPeriod: period, period: period as number | null, enabled: true,
    })),
    highLow: false,
    macd: true,
    rsi: false,
    rsiPeriod: 14 as number | null,
  });
  const indicators = computed<ResearchIndicators>(() => ({
    interval: interval.value,
    previewLast: previewLast?.value ?? false,
    ...Object.fromEntries(settings.movingAverages.map(({ key, enabled, period }) => [key, enabled ? period : null])),
    highLow: settings.highLow,
    macd: settings.macd ? defaultMACDPeriods : null,
    rsi: settings.rsi ? settings.rsiPeriod : null,
  }));
  return { settings, indicators };
}

export type ChartIndicatorSettings = ReturnType<typeof useChartIndicators>["settings"];
