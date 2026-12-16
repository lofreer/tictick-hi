<!-- 图表网页全屏开关，支持按 Esc 退出。 -->
<template>
  <NButton circle secondary size="small" :aria-label="label" :aria-pressed="expanded" :title="label"
    @click="expanded = !expanded">
    <template #icon>
      <Minimize2 v-if="expanded" :size="15" />
      <Maximize2 v-else :size="15" />
    </template>
  </NButton>
</template>

<script setup lang="ts">
import { Maximize2, Minimize2 } from "@lucide/vue";
import { NButton } from "naive-ui";
import { computed, onMounted, onUnmounted } from "vue";
import { useI18n } from "vue-i18n";

const expanded = defineModel<boolean>({ required: true });
const { t } = useI18n();
const label = computed(() => t(expanded.value ? "research.exitChartFullscreen" : "research.chartFullscreen"));
function exitChartFullscreen(event: KeyboardEvent) {
  if (event.key === "Escape" && !event.defaultPrevented) expanded.value = false;
}
onMounted(() => window.addEventListener("keydown", exitChartFullscreen));
onUnmounted(() => window.removeEventListener("keydown", exitChartFullscreen));
</script>
