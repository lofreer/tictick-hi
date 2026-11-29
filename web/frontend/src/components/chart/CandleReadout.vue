<template>
  <div class="trading-chart__readout" :class="`trading-chart__readout--${readout.direction}`">
    <div class="trading-chart__readout-prices">
      <div class="trading-chart__readout-time">{{ readout.timeLabel }}{{ readout.isForming ? " · " + $t("research.formingCandle") : "" }}</div>
      <span>O {{ readout.open }}</span>
      <span>H {{ readout.high }}</span>
      <span>L {{ readout.low }}</span>
      <span>C {{ readout.close }}</span>
      <span>V {{ readout.volume }}</span>
      <span>{{ readout.change }} / {{ readout.changePct }}</span>
    </div>
    <details v-if="headerIndicators.length" open class="trading-chart__readout-indicators">
      <summary :aria-label="$t('research.indicators')" :title="$t('research.indicators')">{{ headerIndicators.length }}</summary>
      <div v-for="indicator in headerIndicators" :key="indicator.key" class="trading-chart__readout-indicator">
        <span>{{ indicator.label }}</span>
        <span :style="{ color: indicator.color }">{{ indicator.value === undefined ? "—" : formatPrice(indicator.value) }}</span>
      </div>
    </details>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import type { ChartReadout } from "./chartReadout";

const props = defineProps<{
  readout: ChartReadout;
  indicators: { key: string; label: string; color: string; value?: number }[];
  formatPrice: (price: number) => string;
}>();

const headerIndicators = computed(() => props.indicators.filter(({ key }) => key !== "macdHistogram"));
</script>
