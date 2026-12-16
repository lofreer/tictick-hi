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

      <div class="backtest-detail-lower-grid">
        <section class="surface backtest-side-section backtest-summary-panel">
          <div class="backtest-side-section__heading">
            <h2>{{ t("backtests.summary") }}</h2>
            <StatusBadge :status="task.status" />
          </div>
          <dl class="backtest-summary-list">
            <template v-for="row in summaryRows" :key="row.label">
              <dt>{{ row.label }}</dt>
              <dd>{{ row.value }}</dd>
            </template>
          </dl>
        </section>

        <section class="surface backtest-side-section backtest-detail-tabs">
          <NTabs v-model:value="activeTab" type="segment" animated @update:value="loadFactTab">
            <NTabPane name="parameters" :tab="t('backtests.parameters')">
              <dl class="backtest-summary-list">
                <template v-for="row in paramRows" :key="row.label">
                  <dt>{{ row.label }}</dt>
                  <dd>{{ row.value }}</dd>
                </template>
              </dl>
            </NTabPane>

            <NTabPane name="intents" :tab="t('backtests.intents')">
              <LoadingState v-if="intentsLoading" />
              <ErrorState v-else-if="intentsError" :title="intentsError" retryable @retry="loadIntents()" />
              <EmptyState v-else-if="intents.length === 0" :title="t('backtests.noIntents')" />
              <div v-else class="intents-list">
                <div v-for="intent in intents" :key="intent.id" class="intents-list__item">
                  <NTag :type="intent.intentType === 'order' ? 'info' : 'warning'" size="small">
                    {{ intent.intentType }}
                  </NTag>
                  <div>
                    <strong>{{ intent.status }}</strong>
                    <span>{{ intent.policy }} / {{ formatDate(intentTime(intent)) }}</span>
                  </div>
                </div>
              </div>
              <NPagination
                v-if="intentsTotal > factPageSize"
                class="backtest-fact-pagination"
                :page="intentPage" :page-size="factPageSize" :item-count="intentsTotal"
                :disabled="intentsLoading" @update:page="loadIntents"
              />
            </NTabPane>

            <NTabPane name="orders" :tab="t('backtests.orders')">
              <LoadingState v-if="ordersLoading" />
              <ErrorState v-else-if="ordersError" :title="ordersError" retryable @retry="loadOrders()" />
              <EmptyState v-else-if="orders.length === 0" :title="t('backtests.noOrders')" />
              <BacktestOrdersTable v-else :orders="orders" />
              <NPagination
                v-if="ordersTotal > factPageSize"
                class="backtest-fact-pagination"
                :page="orderPage" :page-size="factPageSize" :item-count="ordersTotal"
                :disabled="ordersLoading" @update:page="loadOrders"
              />
            </NTabPane>
          </NTabs>
        </section>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { ArrowLeft } from "@lucide/vue";
import { NAlert, NButton, NCheckbox, NDatePicker, NPagination, NSelect, NSpace, NTabPane, NTabs, NTag } from "naive-ui";
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";

import BacktestOrdersTable from "@/components/backtests/BacktestOrdersTable.vue";
import BacktestFailureDetails from "@/components/backtests/BacktestFailureDetails.vue";
import ChartFullscreenButton from "@/components/chart/ChartFullscreenButton.vue";
import ChartIndicatorMenu from "@/components/chart/ChartIndicatorMenu.vue";
import { useChartIndicators } from "@/components/chart/useChartIndicators";
import { RESEARCH_MARKET_INTERVALS } from "@/utils/marketIntervals";
import TradingViewChart from "@/components/chart/TradingViewChart.vue";
import EmptyState from "@/components/common/EmptyState.vue";
import ErrorState from "@/components/common/ErrorState.vue";
import LoadingState from "@/components/common/LoadingState.vue";
import StatusBadge from "@/components/common/StatusBadge.vue";
import { backtestsApi } from "@/services/api/backtests";
import { formatAmount } from "@/utils/formatDecimal";
import { useBacktestChart } from "@/composables/useBacktestChart";
import type { BacktestOrder, BacktestTask, StrategyIntent } from "@/types/app";

import "./detailChartLayout.css";
import "./klineChartLayout.css";

const route = useRoute();
const router = useRouter();
const { t } = useI18n();
const task = ref<BacktestTask | null>(null);
const intents = ref<StrategyIntent[]>([]);
const orders = ref<BacktestOrder[]>([]);
const taskLoading = ref(false);
const intentsLoading = ref(false);
const ordersLoading = ref(false);
const taskError = ref("");
const intentsError = ref("");
const ordersError = ref("");

const backtestID = computed(() => String(route.params.id ?? ""));
const subtitle = computed(() => {
  if (!task.value) {
    return "";
  }
  const { exchange, symbol, interval, triggerMode } = task.value;
  const execution = triggerMode === "minute_replay" ? "1m" : interval;
  return `${exchange} / ${symbol} · ${t("backtests.strategyInterval")} ${interval} · ${t("backtests.executionInterval")} ${execution}`;
});
const summaryRows = computed(() => {
  if (!task.value) {
    return [];
  }
  return [
    { label: t("research.exchange"), value: task.value.exchange },
    { label: t("research.symbol"), value: task.value.symbol },
    { label: t("research.interval"), value: task.value.interval },
    { label: t("research.startTime"), value: formatDate(task.value.startTime) },
    { label: t("research.endTime"), value: formatDate(task.value.endTime) },
    { label: t("strategy.strategy"), value: task.value.strategyId },
    { label: t("strategy.initialBalance"), value: formatAmount(task.value.initialBalance) },
    { label: t("strategy.feeBps"), value: formatAmount(task.value.feeBps) },
    { label: t("strategy.slippageBps"), value: formatAmount(task.value.slippageBps) },
    { label: t("strategy.triggerMode"), value: triggerModeLabel(task.value.triggerMode) },
    { label: t("backtests.executionInterval"), value: summaryValue("executionInterval") },
    { label: t("backtests.candleSource"), value: summaryValue("candleSource") },
    ...(Number(task.value.resultSummary.filledMinuteCount) > 0 ? [
      { label: t("backtests.filledMinutes"), value: summaryValue("filledMinuteCount") },
      { label: t("backtests.filledExecutionCandles"), value: summaryValue("filledExecutionCandleCount") },
    ] : []),
    { label: t("backtests.finalEquity"), value: formatAmount(summaryValue("finalEquity")) },
    { label: t("backtests.returnPct"), value: formatAmount(summaryValue("returnPct")) },
    { label: t("backtests.totalIntents"), value: summaryValue("totalIntents") },
    { label: t("backtests.totalOrders"), value: summaryValue("totalOrders") },
  ];
});
const paramRows = computed(() => {
  if (!task.value) {
    return [];
  }
  const rows = Object.entries(task.value.strategyParams).map(([label, value]) => ({
    label,
    value: String(value),
  }));
  return rows.length > 0 ? rows : [{ label: "-", value: "-" }];
});
const {
  bounds, candles, candlesError, candlesLoading, chartInterval, chartMarkers, markerError, paging, failedDirection,
  showOrders, changeInterval, extendChart, jumpChart, loadCandles, moveChart,
} = useBacktestChart(task);
const chart = ref<InstanceType<typeof TradingViewChart> | null>(null);
const chartExpanded = ref(false);
const { settings, indicators } = useChartIndicators(chartInterval);
const intervalOptions = computed(() => RESEARCH_MARKET_INTERVALS.map(value => ({ value, label: t(`research.interval.${value}`) })));
const factPageSize = 50;
const activeTab = ref("parameters");
const intentPage = ref(1);
const orderPage = ref(1);
const intentsTotal = computed(() => Number(task.value?.resultSummary.totalIntents ?? 0));
const ordersTotal = computed(() => Number(task.value?.resultSummary.totalOrders ?? task.value?.resultSummary.orderCount ?? 0));

watch(backtestID, loadDetail, { immediate: true });

async function loadDetail() {
  const id = backtestID.value;
  taskLoading.value = true;
  taskError.value = "";
  activeTab.value = "parameters";
  intents.value = [];
  orders.value = [];
  intentsLoading.value = false;
  ordersLoading.value = false;
  intentPage.value = 1;
  orderPage.value = 1;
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

function loadFactTab(tab: string) {
  if (tab === "intents" && !intents.value.length && !intentsLoading.value) void loadIntents();
  if (tab === "orders" && !orders.value.length && !ordersLoading.value) void loadOrders();
}

async function loadIntents(page = intentPage.value) {
  const current = task.value;
  if (!current) return;

  intentsLoading.value = true;
  intentsError.value = "";
  try {
    const result = await backtestsApi.listIntents(current.id, { limit: factPageSize, offset: (page - 1) * factPageSize });
    if (current.id !== backtestID.value) return;
    intents.value = result;
    intentPage.value = page;
  } catch (loadError) {
    if (current.id !== backtestID.value) return;
    intentsError.value = errorMessage(loadError, t("backtests.intentsLoadFailed"));
  } finally {
    if (current.id === backtestID.value) intentsLoading.value = false;
  }
}

async function loadOrders(page = orderPage.value) {
  const current = task.value;
  if (!current) return;

  ordersLoading.value = true;
  ordersError.value = "";
  try {
    const result = await backtestsApi.listOrders(current.id, { limit: factPageSize, offset: (page - 1) * factPageSize });
    if (current.id !== backtestID.value) return;
    orders.value = result;
    orderPage.value = page;
  } catch (loadError) {
    if (current.id !== backtestID.value) return;
    ordersError.value = errorMessage(loadError, t("backtests.ordersLoadFailed"));
  } finally {
    if (current.id === backtestID.value) ordersLoading.value = false;
  }
}

function triggerModeLabel(value: string) {
  return value === "minute_replay" ? t("strategy.minuteReplay") : t("strategy.closedCandle");
}

function summaryValue(key: string) {
  if (!task.value) {
    return "-";
  }
  const value = task.value.resultSummary[key];
  return value === undefined || value === null || value === "" ? "-" : String(value);
}

function intentTime(intent: StrategyIntent) {
  const time = intent.payload?.occurredAt;
  return typeof time === "string" && Number.isFinite(Date.parse(time)) ? time : intent.createdAt;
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
.backtest-fact-pagination {
  margin-top: 12px;
}

.backtest-detail-workspace {
  display: grid;
  gap: 16px;
  width: 100%;
  min-width: 0;
}

.backtest-detail-lower-grid {
  display: grid;
  grid-template-columns: minmax(220px, 260px) minmax(0, 1fr);
  gap: 16px;
  align-items: start;
  min-width: 0;
}

.backtest-side-section {
  min-width: 0;
  padding: 18px;
  background:
    linear-gradient(180deg, color-mix(in srgb, var(--tt-surface-raised) 52%, transparent), transparent 110px),
    var(--tt-surface);
}

.backtest-summary-panel {
  align-self: start;
}

.backtest-detail-tabs {
  min-height: 380px;
  align-self: stretch;
  overflow: hidden;
}

.backtest-side-section h2 {
  margin: 0 0 12px;
  font-size: 15px;
  font-weight: 720;
  line-height: 1.35;
}

.backtest-side-section__heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
  padding-bottom: 13px;
  border-bottom: 1px solid var(--tt-line);
}

.backtest-summary-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.3fr);
  gap: 10px 12px;
  margin: 0;
}

.backtest-summary-list dt,
.backtest-summary-list dd {
  min-width: 0;
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
}

.backtest-summary-list dt {
  color: var(--tt-muted);
}

.backtest-summary-list dd {
  overflow-wrap: anywhere;
  font-weight: 650;
  text-align: right;
}

.backtest-detail-tabs :deep(.n-tabs-nav) {
  margin-bottom: 4px;
}

@media (max-width: 980px) {
  .backtest-detail-lower-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 620px) {
  .backtest-side-section {
    padding: 14px;
  }

  .backtest-side-section__heading {
    align-items: flex-start;
  }

  .backtest-summary-list {
    grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.25fr);
  }
}
</style>
