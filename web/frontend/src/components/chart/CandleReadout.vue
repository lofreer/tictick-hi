<template>
  <div class="trading-chart__readout" :class="`trading-chart__readout--${readout.direction}`">
    <div class="trading-chart__readout-prices">
      <div class="trading-chart__readout-time">{{ readout.timeLabel }}{{ readout.isForming ? " · " + $t("research.formingCandle") : "" }}</div>
      <span>O {{ readout.open }}</span>
      <span>H {{ readout.high }}</span>
      <span>L {{ readout.low }}</span>
      <span>C {{ readout.close }}</span>
      <span>{{ readout.change }} / {{ readout.changePct }}</span>
    </div>
    <div v-if="headerIndicators.length">
      <div v-show="indicatorsExpanded" :id="indicatorListId">
        <div v-for="indicator in headerIndicators" :key="indicator.key" class="trading-chart__readout-indicator">
          <span>{{ indicator.label }}</span>
          <span :style="{ color: indicator.color }">{{ indicator.value === undefined ? "—" : formatPrice(indicator.value) }}</span>
        </div>
      </div>
      <button
        type="button"
        class="trading-chart__readout-toggle"
        :aria-expanded="indicatorsExpanded"
        :aria-controls="indicatorListId"
        :aria-label="$t('research.indicators')"
        :title="$t('research.indicators')"
        @click="expandedOverride = !indicatorsExpanded"
      >
        <ChevronUp v-if="indicatorsExpanded" :size="13" aria-hidden="true" />
        <template v-else>
          <ChevronDown :size="13" aria-hidden="true" />
          <span>{{ headerIndicators.length }}</span>
        </template>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ChevronDown, ChevronUp } from "@lucide/vue";
import { computed, onBeforeUnmount, ref, useId } from "vue";
import type { ChartReadout } from "./chartReadout";
import { movingAveragePresets } from "./researchIndicators";

const props = defineProps<{
  readout: ChartReadout;
  indicators: { key: string; label: string; color: string; value?: number }[];
  formatPrice: (price: number) => string;
}>();

const indicatorListId = useId();
const narrow = window.matchMedia?.("(max-width: 640px)");
const compact = ref(narrow?.matches ?? window.innerWidth <= 640);
const expandedOverride = ref<boolean>();
const indicatorsExpanded = computed(() => expandedOverride.value ?? !compact.value);
function updateWidth(event: MediaQueryListEvent) {
  compact.value = event.matches;
}
narrow?.addEventListener("change", updateWidth);
onBeforeUnmount(() => narrow?.removeEventListener("change", updateWidth));
const headerIndicators = computed(() => props.indicators.filter(({ key }) =>
  movingAveragePresets.some((preset) => preset.key === key),
));
</script>
