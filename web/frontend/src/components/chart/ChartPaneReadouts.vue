<template>
  <div v-if="tops.volume !== undefined" class="trading-chart__pane-readout" :style="{ top: tops.volume + 'px' }">
    <span class="trading-chart__pane-title">{{ $t("research.volumeReadout") }}</span>
    <span :class="`trading-chart__readout--${readout.direction}`">{{ readout.volume }}</span>
  </div>
  <div v-if="tops.macd !== undefined && macd" class="trading-chart__pane-readout" :style="{ top: tops.macd + 'px' }">
    <span class="trading-chart__pane-title">MACD {{ macd.fast }}/{{ macd.slow }}/{{ macd.signal }}</span>
    <span v-for="point in macdPoints" :key="point.key" :style="{ color: point.color }">
      {{ point.label }} {{ displayValue(point.value) }}
    </span>
  </div>
  <div v-if="tops.rsi !== undefined && rsi" class="trading-chart__pane-readout" :style="{ top: tops.rsi + 'px' }">
    <span class="trading-chart__pane-title">{{ rsi.label }}</span>
    <span :style="{ color: rsi.color }">{{ displayValue(rsi.value) }}</span>
  </div>
</template>

<script setup lang="ts">
import { computed, shallowRef, watch } from "vue";

import type { ChartPaneTargets } from "./chartPaneReadouts";
import type { ChartReadout } from "./chartReadout";
import type { MACDPeriods } from "./researchIndicators";

const props = defineProps<{
  root: HTMLElement | null;
  panes: ChartPaneTargets;
  readout: ChartReadout;
  indicators: { key: string; label: string; color: string; value?: number }[];
  macd?: MACDPeriods | null;
  formatPrice: (price: number) => string;
}>();
const tops = shallowRef<Partial<Record<keyof ChartPaneTargets, number>>>({});
const macdPoints = computed(() => props.indicators.filter(({ key }) => key.startsWith("macd")));
const rsi = computed(() => props.indicators.find(({ key }) => key === "rsi"));

function displayValue(value?: number) {
  return value === undefined ? "—" : props.formatPrice(value);
}

watch([() => props.root, () => props.panes.volume, () => props.panes.macd, () => props.panes.rsi],
  ([root, volume, macd, rsiPane], _, onCleanup) => {
    if (!root) return;
    const targets = { volume, macd, rsi: rsiPane };
    function measure() {
      const top = root!.getBoundingClientRect().top;
      const positions: Partial<Record<keyof ChartPaneTargets, number>> = {};
      for (const key of ["volume", "macd", "rsi"] as const) {
        const rect = targets[key]?.getBoundingClientRect();
        if (rect && rect.height > 0) {
          positions[key] = rect.top - top;
        }
      }
      tops.value = positions;
    }

    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(root);
    for (const target of Object.values(targets)) {
      if (target) observer.observe(target);
    }
    onCleanup(() => observer.disconnect());
  }, { immediate: true, flush: "post" });
</script>
