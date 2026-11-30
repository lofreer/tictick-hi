<template>
  <div class="backtest-failure">
    <p v-if="gap">
      {{ t("backtests.missingCandles", {
        count: n(gap.count),
        start: formatTime(gap.from),
        end: formatTime(gap.to),
      }) }}
    </p>
    <p v-if="error" class="backtest-failure__message">{{ error }}</p>
    <p v-else>{{ t("backtests.failureUnavailable") }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

const props = defineProps<{ error?: string }>();
const { t, d, n } = useI18n();

const gap = computed(() => {
  const match = props.error?.match(/missing (\d+) candles from (\S+) to (\S+) \(exclusive\)/);
  if (!match) return null;
  const from = new Date(match[2]);
  const to = new Date(match[3]);
  if (Number.isNaN(from.getTime()) || Number.isNaN(to.getTime())) return null;
  return { count: Number(match[1]), from, to };
});

function formatTime(time: Date) {
  return d(time, {
    year: "numeric", month: "2-digit", day: "2-digit",
    hour: "2-digit", minute: "2-digit", timeZoneName: "short",
  });
}
</script>

<style scoped>
.backtest-failure p {
  margin: 0;
}

.backtest-failure p + p {
  margin-top: 8px;
}

.backtest-failure__message {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
