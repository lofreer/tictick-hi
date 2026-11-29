<template>
  <section class="page">
    <header class="page-header">
      <div>
        <h1 class="page-title">{{ t("page.research.title") }}</h1>
        <p class="page-subtitle">{{ t("page.research.subtitle") }}</p>
      </div>
    </header>

    <div class="research-workspace">
      <section class="surface research-chart-panel" :class="{ 'research-chart-panel--expanded': chartExpanded }">
        <div class="research-toolbar">
          <div class="research-toolbar-main">
            <div class="research-source-controls">
              <NSelect
                v-model:value="exchange"
                class="research-select research-select--exchange"
                :options="exchangeOptions"
                size="small"
              />
              <MarketSymbolAutoComplete
                v-model:value="symbol"
                class="research-symbol-input"
                :style="{ '--research-symbol-length': symbol.length }"
                :exchange="exchange"
                :show-sync-button="false"
                size="small"
                @synced="loadMarketInstrumentSyncStatuses"
              />
              <NButton
                class="research-refresh-button"
                circle
                secondary
                size="small"
                :aria-label="t('research.refreshChart')"
                :loading="candlesLoading"
                :title="t('research.refreshChart')"
                @click="refreshChartCandles"
              >
                <template #icon>
                  <RefreshCw :size="15" />
                </template>
              </NButton>
              <NSelect
                v-model:value="interval"
                class="research-select research-select--compact"
                :options="intervalOptions"
                size="small"
              />
              <NPopover trigger="click" placement="bottom-start">
                <template #trigger>
                  <NButton class="research-indicators-button" size="small" secondary>{{ t("research.indicators") }}</NButton>
                </template>
                <div class="research-indicator-settings">
                  <template v-for="average in movingAverages" :key="average.key">
                    <NCheckbox v-model:checked="average.enabled">MA {{ average.period ?? average.defaultPeriod }}</NCheckbox>
                    <NInputNumber v-model:value="average.period" :min="2" :max="200" :precision="0" size="small"
                      :disabled="!average.enabled" :input-props="{ 'aria-label': `MA ${average.defaultPeriod}` }" />
                  </template>
                  <NCheckbox v-model:checked="showHighLow" class="research-high-low-option">{{ t("research.highLow") }}</NCheckbox>
                  <NSelect v-model:value="highLowMode" :options="highLowModes" :disabled="!showHighLow"
                    :aria-label="t('research.highLowMode')" size="small" />
                  <NCheckbox v-model:checked="showMACD">MACD</NCheckbox>
                  <span>{{ defaultMACDPeriods.fast }} / {{ defaultMACDPeriods.slow }} / {{ defaultMACDPeriods.signal }}</span>
                  <NCheckbox v-model:checked="showRSI">RSI</NCheckbox>
                  <NInputNumber v-model:value="rsiPeriod" :min="2" :max="200" :precision="0" size="small"
                    :disabled="!showRSI" :input-props="{ 'aria-label': 'RSI' }" />
                </div>
              </NPopover>
            </div>
            <NSpace class="research-toolbar-actions" align="center" :size="8" :wrap="false">
              <RouterLink :to="{ name: 'data' }">{{ t("marketData.title") }}</RouterLink>
              <NPopover trigger="click" placement="bottom-end">
                <template #trigger>
                  <NButton
                    quaternary circle size="small" class="research-data-details"
                    :title="t('research.dataDetails')" :aria-label="t('research.dataDetails')"
                  >
                    <template #icon><Info :size="16" /></template>
                  </NButton>
                </template>
                <div class="research-toolbar-status">
                  <NText class="research-current-source" depth="3">
                    {{ t("research.currentDataSource") }}: {{ exchange }} / {{ symbol }} / {{ intervalLabel(interval) }}
                  </NText>
                  <div v-if="candleResult || currentMarketInstrumentSyncStatus || marketInstrumentSyncStatusError" class="research-meta">
                    <NTag
                      v-if="currentMarketInstrumentSyncStatus"
                      :bordered="false"
                      size="small"
                      :title="catalogStatusDetail(currentMarketInstrumentSyncStatus)"
                      :type="catalogStatusTagType(currentMarketInstrumentSyncStatus)"
                    >
                      {{ t("research.instrumentCatalog") }}: {{ catalogStatusLabel(currentMarketInstrumentSyncStatus) }}
                    </NTag>
                    <NTag
                      v-else-if="marketInstrumentSyncStatusError"
                      :bordered="false"
                      size="small"
                      type="warning"
                      :title="marketInstrumentSyncStatusError"
                    >
                      {{ t("research.instrumentCatalog") }}: {{ t("research.instrumentCatalogUnknown") }}
                    </NTag>
                    <NTag v-if="candleResult" :bordered="false" size="small" :type="sourceTagType">
                      {{ t("research.candleSource") }}: {{ sourceLabel }}
                    </NTag>
                    <NTag v-if="candleResult" :bordered="false" size="small" :type="healthTagType">
                      {{ t("research.dataHealth") }}: {{ healthLabel }}
                    </NTag>
                    <NTag v-if="firstCandleIssue" :bordered="false" size="small" type="error" :title="candleIssueTitle">
                      {{ candleIssueLabel }}
                    </NTag>
                    <NTag v-if="candleResult" :bordered="false" size="small">
                      {{ t("research.baseInterval") }}: {{ baseIntervalText }}
                    </NTag>
                    <NTag v-if="windowLabel" :bordered="false" size="small">
                      {{ windowLabel }}
                    </NTag>
                    <NTag v-if="candleResult && candleResult.gaps.length > 0" :bordered="false" size="small" type="warning">
                      {{ gapCountLabel }}
                    </NTag>
                    <MarketCandleGapTag :exchange="exchange" :interval="chartInspectionInterval" :symbol="symbol" :tasks="tasks" @repaired="startRepairPollingForResult" />
                    <MarketCandleInvalidIssueTag :exchange="exchange" :interval="chartInspectionInterval" :symbol="symbol" :tasks="tasks" @repaired="startRepairPollingForResult" @quarantined="refreshAfterMarketCandleQuarantine" />
                    <NTag v-if="coverageVisible" :bordered="false" size="small" :type="coverageTagType">
                      {{ coverageLabel }}
                    </NTag>
                    <NButton
                      v-if="canRepairGap"
                      size="tiny"
                      secondary
                      type="warning"
                      :loading="repairGapLoading"
                      @click="repairFirstChartGap"
                    >
                      {{ t("research.repairFirstGap") }}
                    </NButton>
                    <MarketRepairResultTags :candle-result="candleResult" :result="chartGapRepairResult" :tasks="tasks" />
                    <ChartInvalidIssueRepairAction :candle-result="candleResult" :exchange="exchange" :interval="candleResult?.baseInterval || interval" :issue="firstCandleIssue" :load-candles="loadCandles" :load-tasks="loadTasks" :symbol="symbol" :tasks="tasks" @repaired="(result) => startRepairPollingForResult(result, { immediate: false })" />
                  </div>
                </div>
              </NPopover>
              <NButton
                class="research-expand-button"
                circle
                secondary
                size="small"
                :aria-label="expandChartLabel"
                :aria-pressed="chartExpanded"
                :title="expandChartLabel"
                @click="chartExpanded = !chartExpanded"
              >
                <template #icon>
                  <Minimize2 v-if="chartExpanded" :size="15" />
                  <Maximize2 v-else :size="15" />
                </template>
              </NButton>
            </NSpace>
          </div>
        </div>
        <div class="kline-chart-frame research-chart-body">
          <div class="kline-chart-frame__viewport research-chart-viewport" data-chart-viewport="fixed">
            <div v-if="historyLoading" class="research-history-loading" role="status">{{ t("research.loadingEarlierCandles") }}</div>
            <ErrorState
              v-if="candlesError"
              :title="candlesError"
              retryable
              @retry="loadCandles"
            />
            <LoadingState v-else-if="candlesLoading" />
            <TradingViewChart v-else :data="candles" :markers="chartMarkers" :indicators="indicators" :live="followsLatest" :fill-viewport="chartExpanded" history-paging @load-earlier="loadEarlierCandles" :empty-title="t('research.chartEmpty')" />
          </div>
        </div>
      </section>
    </div>

  </section>
</template>

<script setup lang="ts">
import { Info, Maximize2, Minimize2, RefreshCw } from "@lucide/vue";
import {
  NButton,
  NCheckbox,
  NInputNumber,
  NPopover,
  NSpace,
  NSelect,
  NTag,
  NText,
  type SelectOption,
  type TagProps,
} from "naive-ui";
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import TradingViewChart from "@/components/chart/TradingViewChart.vue";
import { defaultMACDPeriods, movingAveragePresets, type HighLowMode } from "@/components/chart/researchIndicators";
import EmptyState from "@/components/common/EmptyState.vue";
import ErrorState from "@/components/common/ErrorState.vue";
import LoadingState from "@/components/common/LoadingState.vue";
import MarketSymbolAutoComplete from "@/components/market/MarketSymbolAutoComplete.vue";
import ChartInvalidIssueRepairAction from "@/components/research/ChartInvalidIssueRepairAction.vue";
import MarketCandleGapTag from "@/components/research/MarketCandleGapTag.vue";
import MarketCandleInvalidIssueTag from "@/components/research/MarketCandleInvalidIssueTag.vue";
import MarketRepairResultTags from "@/components/research/MarketRepairResultTags.vue";
import { refreshAfterRepairPolling } from "@/composables/researchRepairPollingRefresh";
import { useResearchRepairTaskPolling } from "@/composables/useResearchRepairTaskPolling";
import { useResearchWorkspace } from "@/composables/useResearchWorkspace";
import type { CandleIssue, DataSyncGapRepairResult, DataSyncTask, MarketInstrumentSyncStatus } from "@/types/app";
import { candleCoverageLabel, candleCoverageTagType, shouldShowCandleCoverage } from "./researchCandleCoverage";
import "./ResearchPage.css";
import "./klineChartLayout.css";

const { t, te } = useI18n();
const chartExpanded = ref(false);
const expandChartLabel = computed(() => t(chartExpanded.value ? "research.exitChartFullscreen" : "research.chartFullscreen"));
function exitChartFullscreen(event: KeyboardEvent) {
  if (event.key === "Escape" && !event.defaultPrevented) chartExpanded.value = false;
}
onMounted(() => window.addEventListener("keydown", exitChartFullscreen));
onUnmounted(() => window.removeEventListener("keydown", exitChartFullscreen));
const chartGapRepairResult = ref<DataSyncGapRepairResult | null>(null);
const {
  canRepairGap,
  candleResult,
  candles,
  candlesError,
  candlesLoading,
  chartMarkers,
  currentMarketInstrumentSyncStatus,
  exchange,
  followsLatest,
  applyTimeRange,
  historyLoading,
  gapDetailsTask,
  interval,
  loadCandles,
  loadEarlierCandles,
  loadMarketInstrumentSyncStatuses,
  loadRepairTaskSnapshots, loadTasks,
  repairFirstGap,
  repairGapLoading,
  symbol,
  marketInstrumentSyncStatusError,
  tasks,
  viewTaskGaps,
} = useResearchWorkspace();
const movingAverages = ref(movingAveragePresets.map(({ key, period }) => ({
  key,
  defaultPeriod: period,
  period: period as number | null,
  enabled: true,
})));
const showHighLow = ref(false);
const highLowMode = ref<HighLowMode>("detailed");
const highLowModes = computed(() => [
  { value: "detailed", label: t("research.detailedSwings") },
  { value: "major", label: t("research.majorSwings") },
]);
const showMACD = ref(true);
const showRSI = ref(true);
const rsiPeriod = ref<number | null>(14);
const indicators = computed(() => ({
  interval: interval.value,
  ...Object.fromEntries(movingAverages.value.map(({ key, enabled, period }) => [key, enabled ? period : null])),
  highLow: showHighLow.value ? highLowMode.value : null,
  macd: showMACD.value ? defaultMACDPeriods : null,
  rsi: showRSI.value ? rsiPeriod.value : null,
}));
const { startRepairTaskPolling } = useResearchRepairTaskPolling(loadRepairTaskSnapshots);
const exchangeOptions = computed<SelectOption[]>(() => [
  { label: "Binance", value: "binance" },
  { label: "OKX", value: "okx" },
]);

const intervalOptions = computed<SelectOption[]>(() =>
  ["1m", "5m", "15m", "30m", "1h", "4h", "12h", "1d", "1w", "1M"].map((value) => ({ value, label: intervalLabel(value) })),
);

function intervalLabel(value: string) {
  const key = `research.interval.${value}`;
  return te(key) ? t(key) : value;
}

const chartInspectionInterval = computed(() => (
  interval.value === "1w" || interval.value === "1M" ? candleResult.value?.baseInterval || "1m" : interval.value
));


async function repairFirstChartGap() {
  chartGapRepairResult.value = await repairFirstGap() ?? null;
  if (chartGapRepairResult.value) startRepairPollingForResult(chartGapRepairResult.value, { immediate: false });
}

function refreshChartCandles() {
  resetChartRepairResults();
  applyTimeRange("latest");
}

watch([exchange, symbol, interval], () => resetChartRepairResults());

function resetChartRepairResults() { chartGapRepairResult.value = null; }

function startRepairPollingForResult(result: DataSyncGapRepairResult, options: { immediate?: boolean; refreshGapDetailsTask?: DataSyncTask } = {}) {
  startRepairTaskPolling({
    immediate: options.immediate ?? true,
    onExhausted: () => refreshAfterRepairPolling({ gapDetailsTask, loadCandles, task: options.refreshGapDetailsTask, viewTaskGaps }),
    onSettled: () => refreshAfterRepairPolling({ gapDetailsTask, loadCandles, task: options.refreshGapDetailsTask, viewTaskGaps }),
    repairTaskIds: result.createdTasks.map((task) => task.id),
    snapshotTaskIds: [result.sourceTaskId, options.refreshGapDetailsTask?.id].filter((id): id is string => Boolean(id)),
  });
}

async function refreshAfterMarketCandleQuarantine(task?: DataSyncTask) { await Promise.all([loadTasks(), loadCandles()]); if (task) await viewTaskGaps(task); }

const sourceLabel = computed(() => t(`research.candleSource.${candleResult.value?.source ?? "none"}`));
const healthLabel = computed(() => t(`research.dataHealth.${candleResult.value?.health ?? "insufficient"}`));
const firstCandleIssue = computed<CandleIssue | null>(() => candleResult.value?.issues[0] ?? null);
const candleIssueReason = computed(() => invalidIssueLabel(firstCandleIssue.value));
const candleIssueTitle = computed(() => firstCandleIssue.value?.message || candleIssueReason.value);
const candleIssueLabel = computed(() => {
  const openTime = firstCandleIssue.value?.openTime;
  if (!openTime) return t("research.candleIssueNoTime", { reason: candleIssueReason.value });
  return t("research.candleIssue", { time: formatWindowTime(openTime), reason: candleIssueReason.value });
});
const baseIntervalText = computed(() => intervalLabel(candleResult.value?.baseInterval ?? "-"));
const gapCountLabel = computed(() => t("research.gapCount", { count: candleResult.value?.gaps.length ?? 0 }));
const coverageVisible = computed(() => shouldShowCandleCoverage(candleResult.value));
const coverageTagType = computed<TagProps["type"]>(() => candleCoverageTagType(candleResult.value));
const coverageLabel = computed(() => candleCoverageLabel(candleResult.value, t));
const windowLabel = computed(() => {
  const window = candleResult.value?.window;
  if (!window?.from || !window.to || window.count === 0) return "";
  return t("research.candleWindow", { from: formatWindowTime(window.from), to: formatWindowTime(window.to), count: window.count });
});
const sourceTagType = computed<TagProps["type"]>(() => {
  if (candleResult.value?.source === "native") return "success";
  if (candleResult.value?.source === "aggregated") return "info";
  return "default";
});
const healthTagType = computed<TagProps["type"]>(() => {
  if (candleResult.value?.health === "ok") return "success";
  if (candleResult.value?.health === "gap") return "warning";
  if (candleResult.value?.health === "invalid") return "error";
  return "default";
});

function catalogStatusTagType(status: MarketInstrumentSyncStatus): TagProps["type"] {
  return status.lastError ? "warning" : "success";
}

function catalogStatusLabel(status: MarketInstrumentSyncStatus) {
  if (status.lastError) return t("research.instrumentCatalogFailed");
  return t("research.instrumentCatalogOK");
}

function catalogStatusDetail(status: MarketInstrumentSyncStatus) {
  if (status.lastError) {
    return t("research.instrumentCatalogFailedDetail", {
      exchange: status.exchange,
      error: status.lastError,
      time: formatWindowTime(status.lastAttemptAt),
    });
  }
  return t("research.instrumentCatalogOKDetail", {
    exchange: status.exchange,
    time: formatWindowTime(status.lastSuccessAt ?? status.lastAttemptAt),
  });
}

function invalidIssueLabel(issue: CandleIssue | null) {
  if (!issue?.code) return issue?.message || t("research.invalidCandleIssue.unknown");
  const key = `research.invalidCandleIssue.${issue.code}`;
  return te(key) ? t(key) : issue.message || t("research.invalidCandleIssue.unknown");
}

function formatWindowTime(value: string) {
  return value.replace("T", " ").replace(/(?:\.\d+)?Z$/, " UTC");
}
</script>

<style scoped>
.research-indicator-settings {
  display: grid;
  grid-template-columns: max-content 112px;
  align-items: center;
  gap: 8px 12px;
}
</style>
