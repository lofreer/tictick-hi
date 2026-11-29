<template>
  <section class="surface overview-market" aria-labelledby="overview-market-title">
    <header class="overview-market__header">
      <div>
        <h2 id="overview-market-title">{{ t("overview.marketChart") }}</h2>
        <p v-if="coverageEnd">{{ t("overview.marketChartThrough", { time: coverageEnd }) }}</p>
      </div>
      <div v-if="selection" class="overview-market__actions">
        <NSelect
          :value="seriesKey(selection)"
          :options="options"
          :aria-label="t('overview.marketChart')"
          size="small"
          filterable
          @update:value="loadSelection"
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
      <TradingViewChart :data="candles" :indicators="indicators" live :empty-title="t('overview.marketChartEmpty')" />
    </div>
  </section>
</template>

<script setup lang="ts">
import { NSelect } from "naive-ui";
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { defaultMACDPeriods } from "@/components/chart/researchIndicators";
import TradingViewChart from "@/components/chart/TradingViewChart.vue";
import EmptyState from "@/components/common/EmptyState.vue";
import ErrorState from "@/components/common/ErrorState.vue";
import LoadingState from "@/components/common/LoadingState.vue";
import { useCandlePolling } from "@/composables/useCandlePolling";
import { dataApi } from "@/services/api/data";
import type { MarketCandleSeries } from "@/types/api.generated";
import type { ChartCandle } from "@/types/app";

const props = defineProps<{ refreshKey: number }>();
const { locale, t } = useI18n();
const series = ref<MarketCandleSeries[]>([]);
const selection = ref<MarketCandleSeries>();
const candles = ref<ChartCandle[]>([]);
const loading = ref(true);
const error = ref("");
let requestId = 0;

const options = computed(() => series.value.map((row) => ({
  value: seriesKey(row),
  label: `${row.symbol} · ${row.interval} · ${row.exchange === "okx" ? "OKX" : "Binance"}`,
})));
const indicators = computed(() => selection.value && ({
  interval: selection.value.interval,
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
    query: row ? { exchange: row.exchange, symbol: row.symbol, interval: row.interval } : {},
  };
});

function seriesKey(row: MarketCandleSeries) {
  return `${row.exchange}:${row.symbol}:${row.interval}`;
}

async function loadSelection(key: string) {
  const selected = series.value.find((row) => seriesKey(row) === key);
  if (selected) await loadMarket(false, selected);
}

async function reload() {
  await loadMarket(true, selection.value);
}

async function loadMarket(refreshInventory: boolean, selected?: MarketCandleSeries, background = false) {
  const id = ++requestId;
  if (!background) {
    loading.value = true;
    error.value = "";
  }
  try {
    if (refreshInventory) {
      const inventory = await dataApi.listCandleSeries();
      if (id !== requestId) return;
      series.value = inventory;
      selected = inventory.find((row) => selected && seriesKey(row) === seriesKey(selected)) ??
        inventory.find((row) => row.exchange === "binance" && row.symbol === "BTCUSDT") ??
        inventory[0];
    }
    selection.value = selected;
    const result = selected ? await dataApi.getCandles({
      exchange: selected.exchange, symbol: selected.symbol, interval: selected.interval, limit: 320,
    }) : null;
    if (id === requestId) {
      error.value = "";
      const next = result?.candles ?? [];
      if (!background || JSON.stringify(next) !== JSON.stringify(candles.value)) candles.value = next;
    }
  } catch {
    if (id === requestId && !background) error.value = t("overview.marketChartLoadFailed");
  } finally {
    if (id === requestId && !background) loading.value = false;
  }
}

watch(() => props.refreshKey, reload, { immediate: true });
onBeforeUnmount(() => { requestId++; });
useCandlePolling(async () => {
  if (!loading.value) await loadMarket(!selection.value, selection.value, true);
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
  width: min(100%, 325px);
}

.overview-market__actions :deep(.n-select) {
  min-width: 0;
  flex: 1;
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

.overview-market__chart {
  height: clamp(460px, 56dvh, 600px);
  min-width: 0;
  overflow: hidden;
}

.overview-market__chart :deep(.trading-chart) {
  height: 100%;
  max-height: 100%;
}

.overview-market__state {
  display: grid;
  place-content: center;
  justify-items: center;
  padding: 8px 16px 24px;
}
</style>
