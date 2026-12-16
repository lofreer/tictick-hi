<!-- 汇总回测收益与补线影响，并在图表下方切换订单、策略意图和回测设置。 -->
<template>
  <section class="surface backtest-results" aria-labelledby="backtest-results-title">
    <div class="backtest-summary-panel">
      <header class="result-header">
        <h2 id="backtest-results-title">{{ t("backtests.results") }}</h2>
        <StatusBadge :status="task.status" />
        <div class="result-context">
          <span>{{ market }}</span>
          <span>{{ strategy }}{{ periods }}</span>
          <span v-if="task.startTime || task.endTime">{{ day(task.startTime) }} – {{ day(task.endTime) }}</span>
        </div>
      </header>

      <dl class="result-metrics">
        <div v-for="metric in metrics" :key="metric.label">
          <dt>{{ metric.label }}</dt>
          <dd :class="metric.tone">{{ metric.value }}</dd>
        </div>
      </dl>
      <details v-if="filledMinutes" class="gap-note">
        <summary>
          <TriangleAlert :size="15" aria-hidden="true" />
          <span v-if="affectedCandles != null">
            {{ t("backtests.gapsWithSkips", { minutes: n(filledMinutes), candles: n(affectedCandles) }) }}
          </span>
          <span v-else>{{ t("backtests.gapsFilled", { count: n(filledMinutes) }) }}</span>
          <ChevronDown :size="16" aria-hidden="true" />
        </summary>
        <p>{{ t("backtests.gapFillPolicy") }}</p>
      </details>
    </div>

    <NTabs class="backtest-detail-tabs" v-model:value="activeTab" type="line" :tabs-padding="18"
      :pane-style="{ padding: 0 }" :tab-style="{ padding: '12px 0' }">
      <NTabPane v-for="tab in tabs" :key="tab.name" :name="tab.name" display-directive="show:lazy">
        <template #tab>
          <button type="button" class="fact-tab" :aria-pressed="activeTab === tab.name">
            {{ tab.label }}<small v-if="tab.total != null">{{ n(tab.total) }}</small>
          </button>
        </template>
        <BacktestFactsTable v-if="task.status === 'succeeded' || tab.total"
          :task-id="task.id" :kind="tab.name" :total="tab.total" />
        <EmptyState v-else :title="t('backtests.noResults')" />
      </NTabPane>
      <NTabPane name="settings">
        <template #tab>
          <button type="button" class="fact-tab" :aria-pressed="activeTab === 'settings'">
            {{ t("strategy.backtestSettings") }}
          </button>
        </template>
        <BacktestSettings :task="task" :strategy="strategy" :market="market" />
      </NTabPane>
    </NTabs>
  </section>
</template>

<script setup lang="ts">
import { ChevronDown, TriangleAlert } from "@lucide/vue";
import { NTabPane, NTabs } from "naive-ui";
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";

import EmptyState from "@/components/common/EmptyState.vue";
import StatusBadge from "@/components/common/StatusBadge.vue";
import type { BacktestTask } from "@/types/app";
import { groupedAmount, netProfit } from "@/utils/formatDecimal";
import BacktestFactsTable from "./BacktestFactsTable.vue";
import BacktestSettings from "./BacktestSettings.vue";

const props = defineProps<{ task: BacktestTask }>();
const { d, n, t, te } = useI18n();
const activeTab = ref("orders");
const summary = computed(() => props.task.resultSummary);
const filledMinutes = computed(() => count(summary.value.filledMinuteCount));
const affectedCandles = computed(() => count(summary.value.filledExecutionCandleCount));
const market = computed(() => {
  const { exchange, symbol } = props.task;
  const name = exchange === "binance" ? "Binance" : exchange === "okx" ? "OKX" : exchange;
  return `${name} / ${symbol}`;
});
const strategy = computed(() => {
  const key = `backtests.strategy.${props.task.strategyId}`;
  return te(key) ? t(key) : props.task.strategyId;
});
const periods = computed(() => {
  const { fastPeriod, slowPeriod } = props.task.strategyParams;
  return props.task.strategyId === "ema-cross" && fastPeriod && slowPeriod ? ` · ${fastPeriod} / ${slowPeriod}` : "";
});

const metrics = computed(() => {
  const equity = summary.value.finalEquity;
  const initial = props.task.initialBalance;
  const rate = groupedAmount(summary.value.returnPct);
  const profit = netProfit(equity, initial);
  return [
    { label: t("backtests.returnRate"), value: rate === "—" ? rate : rate + "%", tone: tone(rate) },
    { label: t("backtests.netProfit"), value: profit, tone: tone(profit) },
    { label: t("backtests.finalEquity"), value: groupedAmount(equity) },
    { label: t("strategy.initialBalance"), value: groupedAmount(initial) },
  ];
});
const tabs = computed(() => [
  { name: "orders", label: t("backtests.orders"), total: count(summary.value.totalOrders ?? summary.value.orderCount) },
  { name: "intents", label: t("backtests.intents"), total: count(summary.value.totalIntents) },
] as const);

function count(value: unknown) {
  return /^\d+$/.test(String(value)) && Number.isSafeInteger(Number(value)) ? Number(value) : undefined;
}

function tone(amount: string) {
  if (amount === "—" || amount === "0.00") return "";
  return amount.startsWith("-") ? "loss" : "gain";
}

function day(value?: string) {
  return value ? d(new Date(value), { year: "numeric", month: "2-digit", day: "2-digit" }) : "—";
}
</script>

<style scoped>
.backtest-results {
  --result-inset: 18px;
  min-width: 0;
  overflow: hidden;
  container-type: inline-size;
  font-variant-numeric: tabular-nums;
}

.result-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px 10px;
  padding: 16px var(--result-inset) 0;
}

.result-header h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 650;
}

.result-context {
  display: flex;
  flex-wrap: wrap;
  gap: 3px 16px;
  width: 100%;
  font-size: 12px;
  color: var(--tt-text-soft);
  overflow-wrap: anywhere;
}

.result-metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  row-gap: 14px;
  margin: 0;
  padding-block: 18px;
}

.result-metrics > div {
  padding-inline: var(--result-inset);
}

.result-metrics > div + div {
  border-left: 1px solid var(--tt-line);
}

.result-metrics dt {
  color: var(--tt-text-soft);
  font-size: 13px;
}

.result-metrics dd {
  margin: 3px 0 0;
  font-size: clamp(18px, 3.15cqw, 25px);
  font-weight: 650;
  letter-spacing: -0.4px;
  line-height: 1.35;
  overflow-wrap: anywhere;
}

.loss { color: var(--tt-danger); }
.gain { color: var(--tt-success); }

.gap-note {
  background: color-mix(in srgb, var(--tt-warning-soft) 68%, var(--tt-surface));
  color: color-mix(in srgb, var(--tt-warning) 55%, var(--tt-text));
  border-block: 1px solid var(--tt-warning-dim);
  font-size: 12px;
}

.gap-note summary {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px var(--result-inset);
  cursor: pointer;
  list-style: none;
}

.gap-note summary::-webkit-details-marker { display: none; }
.gap-note summary:focus-visible { outline-offset: -3px; }
.gap-note svg { flex: none; }
.gap-note svg:last-child { margin-left: auto; }
.gap-note[open] svg:last-child { transform: rotate(180deg); }

.gap-note p {
  margin: 0;
  padding: 0 var(--result-inset) 12px calc(var(--result-inset) + 23px);
  color: var(--tt-text-soft);
}

.fact-tab {
  display: inline-flex;
  border: 0;
  padding: 0;
  background: transparent;
  font: inherit;
  color: inherit;
  cursor: pointer;
  align-items: center;
  gap: 6px;
}

.fact-tab small {
  padding: 2px 6px;
  border-radius: 5px;
  background: var(--tt-surface-subtle);
  color: var(--tt-text-soft);
  font-size: 11px;
  font-weight: 500;
}

.backtest-detail-tabs :deep(.n-tabs-tab--active .n-tabs-tab__label) {
  font-weight: 650;
  color: var(--tt-text);
}

@container (max-width: 640px) {
  .backtest-summary-panel {
    --result-inset: 14px;
  }

  .result-metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .result-metrics > div:nth-child(3) { border-left: 0; }
  .result-context { column-gap: 10px; }
}

@container (max-width: 460px) {
  .fact-tab {
    flex-direction: column;
    gap: 4px;
  }

  .backtest-detail-tabs :deep(.n-tabs-tab) {
    font-size: 12px;
  }

  .backtest-detail-tabs :deep(.n-tabs-tab-pad) {
    width: 16px;
  }
}
</style>
