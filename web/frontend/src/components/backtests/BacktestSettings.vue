<!-- 按本次回测保存的快照展示策略参数、行情区间、执行周期和费用。 -->
<template>
  <div class="settings">
    <h3>{{ strategy }} <code v-if="strategy !== task.strategyId">{{ task.strategyId }}</code></h3>
    <dl v-if="params.length">
      <div v-for="param in params" :key="param.key">
        <dt :title="param.key">{{ param.label }}</dt>
        <dd>{{ param.value }}</dd>
      </div>
    </dl>
    <h3>{{ t("backtests.executionCosts") }}</h3>
    <dl>
      <div v-for="row in execution" :key="row.label">
        <dt>{{ row.label }}</dt>
        <dd>{{ row.value }}</dd>
      </div>
    </dl>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import type { BacktestTask } from "@/types/app";
import { groupedAmount } from "@/utils/formatDecimal";

const props = defineProps<{ task: BacktestTask; strategy: string; market: string }>();
const { d, t, te } = useI18n();
const paramOrder = ["fastPeriod", "slowPeriod", "lookback", "breakoutBufferPct", "orderSize", "signalMode", "side"];
const params = computed(() => {
  const values = props.task.strategyParams;
  const keys = [...new Set([...paramOrder, ...Object.keys(values)])];
  return keys.filter(key => Object.hasOwn(values, key)).map(key => {
    const raw = values[key];
    const value = typeof raw === "object" && raw != null ? JSON.stringify(raw) : String(raw ?? "—");
    return {
      key,
      label: translated("backtests.param", key),
      value: key === "signalMode" || key === "side" ? translated(`backtests.${key}`, value) : value,
    };
  });
});

const execution = computed(() => {
  const { task, market } = props;
  const replay = task.triggerMode === "minute_replay";
  const source = String(task.resultSummary.candleSource ?? "—");
  return [
    { label: t("strategy.market"), value: market },
    { label: t("backtests.candleSource"), value: translated("research.candleSource", source) },
    { label: t("research.startTime"), value: dateTime(task.startTime) },
    { label: t("research.endTime"), value: dateTime(task.endTime) },
    { label: t("backtests.strategyInterval"), value: task.interval },
    { label: t("backtests.executionInterval"), value: task.resultSummary.executionInterval ?? (replay ? "1m" : task.interval) },
    { label: t("strategy.feeBps"), value: groupedAmount(task.feeBps) },
    { label: t("strategy.slippageBps"), value: groupedAmount(task.slippageBps) },
    { label: t("strategy.triggerMode"), value: replay ? t("strategy.minuteReplay") : t("strategy.closedCandle") },
  ];
});

function translated(prefix: string, value: string) {
  const key = `${prefix}.${value}`;
  return te(key) ? t(key) : value;
}

function dateTime(value?: string) {
  return value ? d(new Date(value), {
    year: "numeric", month: "2-digit", day: "2-digit",
    hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false, timeZoneName: "short",
  }) : "—";
}
</script>

<style scoped>
.settings {
  padding: 16px var(--result-inset) 20px;
  font-size: 13px;
  overflow-wrap: anywhere;
}

h3 {
  margin: 0 0 12px;
  font-weight: 650;
  font-size: 14px;
}

h3 + h3, dl + h3 {
  margin-top: 16px;
  padding-top: 16px;
  border-top: 1px solid var(--tt-line);
}

code {
  margin-left: 6px;
  color: var(--tt-text-soft);
  font-size: 12px;
  font-weight: 400;
}

dl {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 5%;
  margin: 0;
}

dl > div {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
}

dt { color: var(--tt-text-soft); }
dd { margin: 0; text-align: right; font-weight: 550; }

@container (max-width: 780px) {
  .settings { --result-inset: 14px; }
  dl { grid-template-columns: 1fr; }
}
</style>
