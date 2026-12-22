<template>
  <NTag v-if="loading" :bordered="false" size="small">
    {{ t("research.marketGapScanLoading") }}
  </NTag>
  <NTag v-else-if="error" :bordered="false" size="small" type="error">
    {{ t("research.marketGapScanFailed") }}
  </NTag>
  <NTag
    v-else-if="scan"
    :bordered="false"
    role="button"
    size="small"
    tabindex="0"
    :title="title"
    :type="tagType"
    @click="detailsOpen = true"
    @keydown.enter="detailsOpen = true"
    @keydown.space.prevent="detailsOpen = true"
  >
    {{ label }}
  </NTag>
  <NModal v-model:show="detailsOpen" preset="card" :title="t('research.marketGapDetailsTitle')" class="research-modal">
    <NText v-if="scan" depth="3">{{ props.exchange }} / {{ props.symbol }} / {{ props.interval }}</NText>
    <NDataTable
      v-if="scan && scan.gaps.length > 0"
      class="market-gap-table"
      :columns="columns"
      :data="scan.gaps"
      :bordered="false"
      size="small"
    />
    <NText v-else depth="3">{{ t("research.marketGapDetailsEmpty") }}</NText>
    <template #footer>
      <NSpace justify="end">
        <NTag v-if="scan?.limited" :bordered="false" type="warning">
          {{ t("research.marketGapDetailsLimited", { returned: scan.returnedCount, total: scan.totalCount }) }}
        </NTag>
        <MarketRepairResultTags :result="repairResult" :tasks="tasks" />
        <NTag v-if="repairError" :bordered="false" type="error">
          {{ t("research.marketGapRepairFailed") }}
        </NTag>
        <NButton
          v-if="scan?.gaps.length"
          :loading="repairingAll"
          secondary
          type="warning"
          @click="repairReturnedGaps"
        >
          {{ t("research.marketGapRepairReturned", { count: scan.gaps.length }) }}
        </NButton>
        <NButton
          v-if="scan?.gaps.length"
          :loading="repairingKey === gapKey(scan.gaps[0])"
          secondary
          type="warning"
          @click="repairGap(scan.gaps[0])"
        >
          {{ t("research.marketGapRepairFirst") }}
        </NButton>
        <NButton @click="detailsOpen = false">{{ t("common.close") }}</NButton>
      </NSpace>
    </template>
  </NModal>
</template>

<script setup lang="ts">
import { NButton, NDataTable, NModal, NSpace, NTag, NText, useMessage, type DataTableColumns, type TagProps } from "naive-ui";
import { computed, h, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { repairTasksSettled, repairTaskSettleKey } from "@/composables/researchRepairTaskSettle";
import { dataApi } from "@/services/api/data";
import type { CandleGap, DataSyncGapRepairResult, DataSyncTask, MarketCandleGapScan } from "@/types/app";
import MarketRepairResultTags from "./MarketRepairResultTags.vue";

const props = defineProps<{
  exchange: string;
  interval: string;
  symbol: string;
  tasks?: DataSyncTask[];
}>();
const emit = defineEmits<{ repaired: [result: DataSyncGapRepairResult] }>();

const { t } = useI18n();
const message = useMessage();
const loading = ref(false);
const error = ref("");
const scan = ref<MarketCandleGapScan | null>(null);
const detailsOpen = ref(false);
const repairingAll = ref(false);
const repairingKey = ref("");
const repairError = ref(false);
const repairResult = ref<DataSyncGapRepairResult | null>(null);
const settledRefreshKey = ref("");
let requestSeq = 0;

const columns = computed<DataTableColumns<CandleGap>>(() => [
  { title: t("research.gapFrom"), key: "from", minWidth: 180, render: (row) => formatWindowTime(row.from) },
  { title: t("research.gapTo"), key: "to", minWidth: 180, render: (row) => formatWindowTime(row.to) },
  { title: t("research.missingCandles"), key: "missingCandles", width: 120 },
  {
    title: t("research.actions"),
    key: "actions",
    width: 96,
    align: "center",
    render: (row) =>
      h(
        NButton,
        {
          loading: repairingKey.value === gapKey(row),
          secondary: true,
          size: "tiny",
          type: "warning",
          onClick: () => void repairGap(row),
        },
        () => t("research.marketGapRepair"),
      ),
  },
]);

const tagType = computed<TagProps["type"]>(() => {
  if (!scan.value || scan.value.totalCount === 0) return "success";
  return "warning";
});

const label = computed(() => {
  if (!scan.value) return "";
  if (scan.value.totalCount === 0) {
    return t("research.marketGapScanOK", { count: scan.value.window.count });
  }
  return t("research.marketGapScanGap", { count: scan.value.totalCount });
});

const title = computed(() => {
  const firstGap = scan.value?.gaps[0];
  if (!scan.value || !firstGap) return "";
  return t("research.marketGapScanFirst", {
    from: formatWindowTime(firstGap.from),
    missing: firstGap.missingCandles,
    to: formatWindowTime(firstGap.to),
  });
});

watch(
  () => [props.exchange, props.symbol, props.interval],
  () => void loadScan(),
  { immediate: true },
);
watch(() => props.tasks, () => void refreshSettledRepairScan(), { deep: true });

async function loadScan(options: { clearRepairResult?: boolean } = {}) {
  const seq = ++requestSeq;
  loading.value = true;
  error.value = "";
  repairError.value = false;
  if (options.clearRepairResult ?? true) {
    repairResult.value = null;
    settledRefreshKey.value = "";
  }
  scan.value = null;
  try {
    const result = await dataApi.scanMarketCandleGaps({
      exchange: props.exchange,
      interval: props.interval,
      limit: 20,
      symbol: props.symbol,
    });
    if (seq === requestSeq) scan.value = result;
  } catch (scanError) {
    if (seq === requestSeq) error.value = scanError instanceof Error ? scanError.message : String(scanError);
  } finally {
    if (seq === requestSeq) loading.value = false;
  }
}

async function repairGap(gap: CandleGap) {
  const key = gapKey(gap);
  if (repairingAll.value) return;
  repairingKey.value = key;
  repairError.value = false;
  repairResult.value = null;
  try {
    const result = await dataApi.repairMarketCandleGap({
      exchange: props.exchange,
      symbol: props.symbol,
      interval: props.interval,
      from: gap.from,
      to: gap.to,
    });
    repairResult.value = result;
    settledRefreshKey.value = "";
    if (result.createdTasks.length > 0) {
      message.success(t("research.marketGapRepairQueued", { count: result.createdTasks.length }));
      emit("repaired", result);
    } else {
      message.success(t("research.taskGapRepairAlreadyQueued"));
    }
    await loadScan({ clearRepairResult: false });
  } catch (repairFailure) {
    repairError.value = true;
    message.error(t("research.marketGapRepairFailed"));
  } finally {
    repairingKey.value = "";
  }
}

async function repairReturnedGaps() {
  if (!scan.value?.gaps.length || repairingKey.value) return;
  repairingAll.value = true;
  repairError.value = false;
  repairResult.value = null;
  try {
    const result = await dataApi.repairMarketCandleGaps({
      exchange: props.exchange,
      symbol: props.symbol,
      interval: props.interval,
      gaps: scan.value.gaps.map((gap) => ({ from: gap.from, to: gap.to })),
    });
    repairResult.value = result;
    settledRefreshKey.value = "";
    if (result.createdTasks.length > 0) {
      message.success(t("research.marketGapRepairReturnedQueued", {
        created: result.createdTasks.length,
        skipped: result.skippedExisting,
      }));
      emit("repaired", result);
    } else {
      message.success(t("research.taskGapRepairAlreadyQueued"));
    }
    await loadScan({ clearRepairResult: false });
  } catch (repairFailure) {
    repairError.value = true;
    message.error(t("research.marketGapRepairFailed"));
  } finally {
    repairingAll.value = false;
  }
}

async function refreshSettledRepairScan() {
  const taskIds = repairResult.value?.createdTasks.map((task) => task.id) ?? [];
  const key = repairTaskSettleKey(taskIds);
  if (!key || settledRefreshKey.value === key || !repairTasksSettled(props.tasks, taskIds)) return;
  settledRefreshKey.value = key;
  await loadScan({ clearRepairResult: false });
}

function gapKey(gap: CandleGap) {
  return `${gap.from}:${gap.to}`;
}

function formatWindowTime(value: string) {
  return value.replace("T", " ").replace(/(?:\.\d+)?Z$/, " UTC");
}
</script>
