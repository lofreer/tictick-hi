<!-- K 线图共用的均线、高低点、MACD 与 RSI 设置面板。 -->
<template>
  <NPopover trigger="click" placement="bottom-start">
    <template #trigger>
      <NButton v-bind="$attrs" size="small" secondary>{{ t("research.indicators") }}</NButton>
    </template>
    <div class="chart-indicator-settings">
      <template v-for="average in settings.movingAverages" :key="average.key">
        <NCheckbox v-model:checked="average.enabled">MA {{ average.period ?? average.defaultPeriod }}</NCheckbox>
        <NInputNumber v-model:value="average.period" :min="2" :max="200" :precision="0" size="small"
          :disabled="!average.enabled" :input-props="{ 'aria-label': `MA ${average.defaultPeriod}` }" />
      </template>
      <NCheckbox v-model:checked="settings.highLow" class="chart-high-low-option">{{ t("research.highLow") }}</NCheckbox>
      <NCheckbox v-model:checked="settings.macd">MACD</NCheckbox>
      <span>{{ defaultMACDPeriods.fast }} / {{ defaultMACDPeriods.slow }} / {{ defaultMACDPeriods.signal }}</span>
      <NCheckbox v-model:checked="settings.rsi">RSI</NCheckbox>
      <NInputNumber v-model:value="settings.rsiPeriod" :min="2" :max="200" :precision="0" size="small"
        :disabled="!settings.rsi" :input-props="{ 'aria-label': 'RSI' }" />
    </div>
  </NPopover>
</template>

<script setup lang="ts">
import { NButton, NCheckbox, NInputNumber, NPopover } from "naive-ui";
import { useI18n } from "vue-i18n";
import { defaultMACDPeriods } from "./researchIndicators";
import type { ChartIndicatorSettings } from "./useChartIndicators";

defineOptions({ inheritAttrs: false });
defineProps<{ settings: ChartIndicatorSettings }>();
const { t } = useI18n();
</script>

<style scoped>
.chart-indicator-settings {
  display: grid;
  grid-template-columns: max-content 92px;
  align-items: center;
  gap: 8px 12px;
  max-height: calc(100dvh - 80px);
  overflow: auto;
}

.chart-high-low-option {
  grid-column: 1 / -1;
}
</style>
