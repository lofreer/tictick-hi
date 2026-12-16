<template>
  <section class="page">
    <header class="page-header">
      <div>
        <h1 class="page-title">{{ task?.name ?? t("page.backtestsDetail.title") }}</h1>
        <p class="page-subtitle">{{ subtitle }}</p>
      </div>
      <NButton @click="router.push({ name: 'backtests' })">
        <template #icon>
          <ArrowLeft :size="17" />
        </template>
        {{ t("backtests.backToList") }}
      </NButton>
    </header>

    <LoadingState v-if="taskLoading" />
    <ErrorState v-else-if="taskError" :title="taskError" retryable @retry="loadDetail" />
    <div v-else-if="task" class="backtest-detail-workspace">
      <NAlert v-if="task.status === 'failed'" type="error" :title="t('backtests.failureReason')">
        <BacktestFailureDetails :error="task.lastError" />
      </NAlert>
      <div class="backtest-chart-workspace" :class="{ 'backtest-chart-workspace--expanded': chartExpanded }">
        <div class="backtest-chart-navigation">
          <div class="backtest-chart-controls">
            <strong>{{ task.symbol }}</strong>
            <NSelect class="backtest-chart-period" size="small" :value="chartInterval" :options="intervalOptions"
              :aria-label="t('backtests.chartInterval')" @update:value="changeInterval($event, chart?.visibleEndMs())" />
            <ChartIndicatorMenu class="backtest-indicators-button" :settings="settings" />
            <NCheckbox v-model:checked="showOrders">{{ t("backtests.chartOrders") }}</NCheckbox>
            <ChartFullscreenButton v-model="chartExpanded" class="backtest-expand-button" />
          </div>
          <span v-if="bounds" class="backtest-chart-navigation__range">
            {{ formatDate(new Date(bounds.from).toISOString()) }} – {{ formatDate(new Date(bounds.to).toISOString()) }}
            <span v-if="paging" role="status"> · {{ t("common.loading") }}…</span>
          </span>
          <NSpace v-if="bounds" :size="8" align="center" class="backtest-chart-dates">
            <NButton v-if="failedDirection" size="small" type="warning" @click="extendChart(failedDirection)">
              {{ t("research.candlesLoadFailed") }} {{ t("common.retry") }}
            </NButton>
            <NDatePicker :value="bounds.to" type="datetime" size="small" :disabled="candlesLoading"
              :aria-label="t('backtests.chartJump')" @update:value="jumpChart" />
            <NButton size="small" :disabled="candlesLoading || bounds.from <= bounds.earliest" @click="moveChart(-1)">{{ t("backtests.chartOlder") }}</NButton>
            <NButton size="small" :disabled="candlesLoading || bounds.to >= bounds.latest" @click="moveChart(1)">{{ t("backtests.chartNewer") }}</NButton>
          </NSpace>
        </div>
        <NAlert v-if="showOrders && markerError" type="warning">{{ t("backtests.ordersLoadFailed") }}</NAlert>
        <section class="surface kline-chart-frame backtest-chart-panel">
          <div class="kline-chart-frame__viewport backtest-chart-viewport" data-chart-viewport="fixed">
            <ErrorState v-if="candlesError" :title="candlesError" retryable @retry="loadCandles()" />
            <LoadingState v-else-if="candlesLoading" />
            <TradingViewChart
              v-else ref="chart"
              :data="candles"
              :markers="chartMarkers"
              :indicators="indicators"
              :fill-viewport="chartExpanded"
              :empty-title="t('backtests.chartEmpty')"
              history-paging
              latest-paging
              @load-earlier="extendChart(-1)"
              @load-later="extendChart(1)"
            />
          </div>
        </section>
      </div>

      <BacktestResults :key="task.id" :task="task" />
    </div>
  </section>
</template>

<script setup lang="ts">
import { ArrowLeft } from "@lucide/vue";
import { NAlert, NButton, NCheckbox, NDatePicker, NSelect, NSpace } from "naive-ui";
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";

import BacktestResults from "@/components/backtests/BacktestResults.vue";
import BacktestFailureDetails from "@/components/backtests/BacktestFailureDetails.vue";
import ChartFullscreenButton from "@/components/chart/ChartFullscreenButton.vue";
import ChartIndicatorMenu from "@/components/chart/ChartIndicatorMenu.vue";
import { useChartIndicators } from "@/components/chart/useChartIndicators";
import { RESEARCH_MARKET_INTERVALS } from "@/utils/marketIntervals";
import TradingViewChart from "@/components/chart/TradingViewChart.vue";
import ErrorState from "@/components/common/ErrorState.vue";
import LoadingState from "@/components/common/LoadingState.vue";
import { backtestsApi } from "@/services/api/backtests";
import { useBacktestChart } from "@/composables/useBacktestChart";
import type { BacktestTask } from "@/types/app";

import "./detailChartLayout.css";
import "./klineChartLayout.css";

const route = useRoute();
const router = useRouter();
const { t } = useI18n();
const task = ref<BacktestTask | null>(null);
const taskLoading = ref(false);
const taskError = ref("");

const backtestID = computed(() => String(route.params.id ?? ""));
const subtitle = computed(() => {
  if (!task.value) {
    return "";
  }
  const { exchange, symbol, interval, triggerMode } = task.value;
  const execution = triggerMode === "minute_replay" ? "1m" : interval;
  return `${exchange} / ${symbol} · ${t("backtests.strategyInterval")} ${interval} · ${t("backtests.executionInterval")} ${execution}`;
});
const {
  bounds, candles, candlesError, candlesLoading, chartInterval, chartMarkers, markerError, paging, failedDirection,
  showOrders, changeInterval, extendChart, jumpChart, loadCandles, moveChart,
} = useBacktestChart(task);
const chart = ref<InstanceType<typeof TradingViewChart> | null>(null);
const chartExpanded = ref(false);
const { settings, indicators } = useChartIndicators(chartInterval);
const intervalOptions = computed(() => RESEARCH_MARKET_INTERVALS.map(value => ({ value, label: t(`research.interval.${value}`) })));

watch(backtestID, loadDetail, { immediate: true });

async function loadDetail() {
  const id = backtestID.value;
  taskLoading.value = true;
  taskError.value = "";
  try {
    const result = await backtestsApi.getBacktest(id);
    if (backtestID.value !== id) return;
    task.value = result;
    void loadCandles(true);
  } catch (loadError) {
    if (backtestID.value !== id) return;
    task.value = null;
    taskError.value = errorMessage(loadError, t("backtests.detailLoadFailed"));
  } finally {
    if (backtestID.value === id) taskLoading.value = false;
  }
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString() : "-";
}

function errorMessage(loadError: unknown, fallback: string) {
  if (loadError instanceof Error && loadError.message) {
    return loadError.message;
  }
  return fallback;
}
</script>

<style scoped>
.backtest-detail-workspace {
  display: grid;
  gap: 16px;
  width: 100%;
  min-width: 0;
}
</style>
