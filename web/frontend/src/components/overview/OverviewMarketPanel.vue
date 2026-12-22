<template>
  <section class="surface overview-market" aria-labelledby="overview-market-title">
    <header class="overview-market__header">
      <div>
        <h2 id="overview-market-title">{{ t("overview.marketChart") }}</h2>
        <p v-if="coverageEnd">{{ t("overview.marketChartThrough", { time: coverageEnd }) }}</p>
      </div>
      <div v-if="selection" class="overview-market__actions">
        <NSelect
          :value="instrumentKey(selection)"
          :options="options"
          :aria-label="t('research.symbol')"
          size="small"
          filterable
          @update:value="loadSelection"
        />
        <NSelect
          class="overview-market__period"
          :value="interval"
          :options="periodOptions"
          :aria-label="t('research.interval')"
          size="small"
          @update:value="loadPeriod"
        />
        <RouterLink class="overview-market__link" :to="researchRoute">{{ t("overview.openResearch") }}</RouterLink>
      </div>
    </header>
    <div v-if="loading || error || !candles.length" class="overview-market__state">
      <LoadingState v-if="loading" />
      <ErrorState v-else-if="error" :title="error" retryable @retry="reload" />
      <EmptyState v-else :title="t('overview.marketChartEmpty')" />
      <RouterLink v-if="!loading && !error" class="overview-market__link" :to="{ name: 'data' }">{{ t("marketData.nav") }}</RouterLink>
    </div>
    <div v-else class="overview-market__chart" data-chart-viewport="fixed">
      <TradingViewChart
        :data="candles"
        :indicators="indicators"
        live
        history-paging
        latest-paging
        :empty-title="t('overview.marketChartEmpty')"
        @load-earlier="loadEarlierCandles"
        @load-later="loadLatestCandles"
      />
      <span v-if="historyLoading" class="overview-market__history-loading" role="status">{{ t("research.loadingEarlierCandles") }}</span>
    </div>
  </section>
</template>

<script setup lang="ts">
import { NSelect } from "naive-ui";
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { defaultMACDPeriods, movingAveragePresets } from "@/components/chart/researchIndicators";
import TradingViewChart from "@/components/chart/TradingViewChart.vue";
import EmptyState from "@/components/common/EmptyState.vue";
import ErrorState from "@/components/common/ErrorState.vue";
import LoadingState from "@/components/common/LoadingState.vue";
import { useCandlePolling } from "@/composables/useCandlePolling";
import { useResearchCandles } from "@/composables/useResearchCandles";
import { dataApi } from "@/services/api/data";
import type { MarketCandleSeries } from "@/types/api.generated";
import { RESEARCH_MARKET_INTERVALS } from "@/utils/marketIntervals";

const props = defineProps<{ refreshKey: number }>();
const { locale, t, te } = useI18n();
const series = ref<MarketCandleSeries[]>([]);
const selection = ref<MarketCandleSeries>();
const interval = ref("");
const inventoryLoading = ref(true);
const inventoryError = ref("");
let inventoryRequest = 0;
const { candles, candlesLoading, candlesError, historyLoading, loadCandles, loadEarlierCandles, loadLatestCandles } = useResearchCandles({
  query: () => {
    const row = selection.value;
    return row ? { exchange: row.exchange, symbol: row.symbol, interval: interval.value, limit: 320, includeCurrent: true } : null;
  },
  shouldPoll: () => Boolean(selection.value) && !inventoryLoading.value,
  t,
});
const loading = computed(() => inventoryLoading.value || candlesLoading.value);
const error = computed(() => inventoryError.value || (selection.value && candlesError.value) || "");

const options = computed(() => [...new Map(series.value.map((row) => [
  instrumentKey(row),
  { value: instrumentKey(row), label: `${row.symbol} · ${row.exchange === "okx" ? "OKX" : "Binance"}` },
])).values()]);
const periodOptions = computed(() => selection.value ? availablePeriods(selection.value).map((value) => {
  const key = `research.interval.${value}`;
  return { label: te(key) ? t(key) : value, value };
}) : []);
const overviewMA = Object.fromEntries(movingAveragePresets.map(({ key, period }) => [key, period]));
const indicators = computed(() => selection.value && ({
  interval: interval.value,
  ...overviewMA,
  macd: defaultMACDPeriods,
  rsi: null,
  previewLast: true,
}));
const coverageEnd = computed(() => {
  const latest = candles.value.at(-1);
  const date = latest ? new Date(latest.time * 1000) : null;
  return date ? new Intl.DateTimeFormat(locale.value, {
    timeZone: "Asia/Shanghai", dateStyle: "medium", timeStyle: "short",
  }).format(date) + " UTC+8" : "";
});
const researchRoute = computed(() => {
  const row = selection.value;
  return {
    name: "research",
    query: row ? { exchange: row.exchange, symbol: row.symbol, interval: interval.value } : {},
  };
});

function instrumentKey(row: MarketCandleSeries) {
  return `${row.exchange}:${row.symbol}`;
}

function availablePeriods(instrument: MarketCandleSeries) {
  const native = series.value.filter((row) => instrumentKey(row) === instrumentKey(instrument)).map((row) => row.interval);
  return native.includes("1m") ? [...new Set([...RESEARCH_MARKET_INTERVALS, ...native])] : native;
}

async function loadPeriod(value: string) {
  if (selection.value && availablePeriods(selection.value).includes(value)) {
    await selectMarket(selection.value, value);
  }
}

async function loadSelection(key: string) {
  const selected = series.value.find((row) => instrumentKey(row) === key);
  if (selected) await selectMarket(selected);
}

async function selectMarket(selected?: MarketCandleSeries, requestedPeriod = interval.value) {
  selection.value = selected;
  interval.value = selected
    ? (availablePeriods(selected).includes(requestedPeriod) ? requestedPeriod : selected.interval)
    : "";
  await loadCandles();
}

async function reload(background = false) {
  const id = ++inventoryRequest;
  if (!background) {
    inventoryLoading.value = true;
    inventoryError.value = "";
  }
  try {
    const inventory = await dataApi.listCandleSeries();
    if (id !== inventoryRequest) return;
    const current = selection.value;
    series.value = inventory;
    const selected = inventory.find((row) => current && instrumentKey(row) === instrumentKey(current)) ??
      inventory.find((row) => row.exchange === "binance" && row.symbol === "BTCUSDT") ??
      inventory[0];
    inventoryLoading.value = false;
    if (selected || current) await selectMarket(selected);
  } catch {
    if (id === inventoryRequest && !background) inventoryError.value = t("overview.marketChartLoadFailed");
  } finally {
    if (id === inventoryRequest && !background) inventoryLoading.value = false;
  }
}

watch(() => props.refreshKey, () => reload(), { immediate: true });
onBeforeUnmount(() => { inventoryRequest++; });
useCandlePolling(async () => {
  if (!loading.value && !selection.value) await reload(true);
});
</script>

<style scoped>
.overview-market {
  min-width: 0;
  overflow: hidden;
}

.overview-market__header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 14px 18px;
  border-bottom: 1px solid var(--tt-line-soft);
}

.overview-market__header h2 {
  margin: 0;
  font-size: var(--tt-font-lg);
  font-weight: 680;
}

.overview-market__header p {
  margin: 3px 0 0;
  color: var(--tt-text-soft);
  font-size: var(--tt-font-sm);
}

.overview-market__actions {
  display: flex;
  align-items: center;
  gap: 12px;
  width: min(100%, 420px);
}

.overview-market__actions :deep(.n-select) {
  min-width: 0;
  flex: 1;
}

.overview-market__actions :deep(.overview-market__period) {
  flex: 0 0 100px;
}

.overview-market__link {
  color: var(--tt-primary-strong);
  font-weight: 600;
  white-space: nowrap;
}

.overview-market__link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.overview-market__chart,
.overview-market__state {
  height: clamp(460px, 56dvh, 600px);
}

.overview-market__chart {
  position: relative;
  min-width: 0;
  overflow: hidden;
}

.overview-market__chart :deep(.trading-chart) {
  height: 100%;
  max-height: 100%;
}

.overview-market__history-loading {
  position: absolute;
  z-index: 3;
  bottom: 32px;
  left: 12px;
  padding: 4px 8px;
  border: 1px solid var(--tt-line);
  border-radius: 6px;
  background: var(--tt-surface);
  color: var(--tt-text-soft);
  font-size: var(--tt-font-xs);
  pointer-events: none;
}

.overview-market__state {
  display: grid;
  place-content: center;
  justify-items: center;
  padding: 8px 16px 24px;
}

@media (max-width: 620px) {
  .overview-market__header {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
    padding: 10px 12px;
  }

  .overview-market__header > div:first-child,
  .overview-market__actions {
    display: contents;
  }

  .overview-market__header p {
    grid-column: 1 / -1;
    margin: 0;
    font-size: var(--tt-font-xs);
    color: var(--tt-text-soft);
  }

  .overview-market__actions .overview-market__link {
    grid-area: 1 / 2;
    justify-self: end;
    padding-block: 4px;
  }

  .overview-market__actions :deep(.overview-market__period) {
    width: 96px;
  }

  .overview-market__actions :deep(.n-base-selection) {
    --n-height: 36px !important;
  }
}
</style>
