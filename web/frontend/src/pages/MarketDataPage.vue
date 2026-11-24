<!-- Lists stored K-line series and links each series to the research chart. -->
<template>
  <section class="page">
    <header class="page-header">
      <h1 class="page-title">{{ t("marketData.title") }}</h1>
      <NButton type="primary" @click="openCreateTask()">
        {{ t("marketData.newSync") }}
      </NButton>
    </header>

    <section class="surface market-data-panel">
      <div class="market-data-toolbar">
        <NSelect
          v-model:value="exchange"
          :options="exchangeOptions"
          :aria-label="t('research.exchange')"
        />
        <NInput
          v-model:value="symbol"
          :placeholder="t('marketData.searchSymbol')"
          :input-props="{ 'aria-label': t('marketData.searchSymbol') }"
          clearable
        />
        <span class="market-data-timezone">UTC+8</span>
        <NButton :loading="loading || tasksLoading" :aria-label="t('marketData.refresh')" :title="t('marketData.refresh')" @click="refreshData">
          <template #icon><RefreshCw :size="16" /></template>
        </NButton>
      </div>

      <LoadingState v-if="(loading || tasksLoading) && !rows.length" />
      <ErrorState v-else-if="loadFailed || tasksError" :title="t('marketData.loadFailed')" retryable @retry="refreshData" />
      <EmptyState v-else-if="!filteredSeries.length" :title="t(rows.length ? 'marketData.noMatches' : 'marketData.empty')" />
      <NDataTable
        v-else
        :columns="columns"
        :data="filteredSeries"
        :row-key="seriesKey"
        :pagination="{ pageSize: 15 }"
        :bordered="false"
        :scroll-x="1180"
      />
    </section>
    <NModal
      v-model:show="createModalOpen"
      preset="card"
      :title="t('research.createTaskTitle')"
      class="market-data-sync-modal"
      style="width: min(480px, calc(100vw - 32px))"
    >
      <NForm class="market-data-sync-form" size="small" :show-feedback="false">
        <NFormItem :label="t('research.exchange')">
          <NSelect v-model:value="createForm.exchange" :options="syncExchangeOptions" />
        </NFormItem>
        <NFormItem :label="t('research.interval')">
          <NSelect v-model:value="createForm.interval" :options="intervalOptions" />
        </NFormItem>
        <NFormItem class="market-data-sync-symbol" :label="t('research.symbol')">
          <MarketSymbolAutoComplete
            v-model:value="createForm.symbol"
            :exchange="createForm.exchange"
            size="small"
          />
        </NFormItem>
        <NFormItem :label="t('research.startTime')">
          <NDatePicker v-model:value="createForm.startTime" type="datetime" clearable />
        </NFormItem>
        <NFormItem :label="t('research.endTime')">
          <NDatePicker v-model:value="createForm.endTime" type="datetime" clearable />
        </NFormItem>
      </NForm>
      <template #footer>
        <NSpace justify="end">
          <NButton @click="createModalOpen = false">{{ t("common.cancel") }}</NButton>
          <NButton
            type="primary"
            :loading="createLoading"
            :disabled="!canCreateTask"
            @click="createTask"
          >
            {{ t("research.startSync") }}
          </NButton>
        </NSpace>
      </template>
    </NModal>

    <ResearchTaskGapDetailsModal
      v-model:show="gapDetailsModalOpen"
      :details="gapDetails"
      :error="gapDetailsError"
      :loading="gapDetailsLoading"
      :repair-loading="repairTaskGapsLoadingId === gapDetailsTask?.id"
      :repair-notice="taskGapRepairNotice"
      :repair-notice-type="taskGapRepairNoticeType"
      :repair-result="taskGapRepairResult"
      :task="gapDetailsTask"
      :tasks="tasks"
      @repair="gapDetailsTask && repairTaskGapsAndPoll(gapDetailsTask)"
      @retry="gapDetailsTask && viewTaskGaps(gapDetailsTask)"
    />

    <ResearchTaskInvalidIssueModal ref="invalidIssueModal" :tasks="tasks" @repaired="startRepairPollingForResult" @quarantined="refreshData" />
  </section>
</template>

<script setup lang="ts">
import { ListChecks, Radio, RefreshCw, RotateCcw, Square, Trash2 } from "@lucide/vue";
import { NButton, NDataTable, NDatePicker, NDropdown, NForm, NFormItem, NInput, NModal, NSelect, NSpace, NTag, type DataTableColumns } from "naive-ui";
import { computed, h, onMounted, onUnmounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import EmptyState from "@/components/common/EmptyState.vue";
import ErrorState from "@/components/common/ErrorState.vue";
import LoadingState from "@/components/common/LoadingState.vue";
import StatusBadge from "@/components/common/StatusBadge.vue";
import MarketSymbolAutoComplete from "@/components/market/MarketSymbolAutoComplete.vue";
import ResearchTaskGapDetailsModal from "@/components/research/ResearchTaskGapDetailsModal.vue";
import ResearchTaskInvalidIssueModal from "@/components/research/ResearchTaskInvalidIssueModal.vue";
import { dataHealthFilterFromQuery, taskMatchesDataHealthFilter } from "@/composables/researchTaskFilters";
import { useResearchRepairTaskPolling } from "@/composables/useResearchRepairTaskPolling";
import { useResearchWorkspace } from "@/composables/useResearchWorkspace";
import type { DataSyncGapRepairResult, DataSyncTask } from "@/types/app";
import { marketIntervalOptions } from "@/utils/marketIntervals";
import { dataApi } from "@/services/api/data";
import type { MarketCandleSeries } from "@/types/api.generated";

type DatasetRow = Pick<MarketCandleSeries, "exchange" | "symbol" | "interval"> & {
  inventory?: MarketCandleSeries;
  tasks: DataSyncTask[];
};

const {
  canCreateTask, createForm, createLoading, createModalOpen, createTask, deleteTask,
  gapDetails, gapDetailsError, gapDetailsLoading, gapDetailsModalOpen, gapDetailsTask,
  loadRepairTaskSnapshots, loadTasks, openCreateTask, repairTaskGaps, repairTaskGapsLoadingId,
  retryTask, tasks, tasksError, tasksLoading, taskGapRepairNotice, taskGapRepairNoticeType,
  taskGapRepairResult, toggleRealtime, toggleSync, viewTaskGaps,
} = useResearchWorkspace({ dataOnly: true });
const { startRepairTaskPolling } = useResearchRepairTaskPolling(loadRepairTaskSnapshots);
const invalidIssueModal = ref<InstanceType<typeof ResearchTaskInvalidIssueModal> | null>(null);
const intervalOptions = marketIntervalOptions();
const router = useRouter();
const route = useRoute();
const { locale, t } = useI18n();
const exchange = ref("");
const symbol = ref("");
const series = ref<MarketCandleSeries[]>([]);
const loading = ref(true);
const loadFailed = ref(false);

const exchangeNames: Record<string, string> = { binance: "Binance", okx: "OKX" };
const syncExchangeOptions = Object.entries(exchangeNames).map(([value, label]) => ({ value, label }));
const exchangeOptions = computed(() => [
  { value: "", label: t("marketData.allExchanges") },
  ...syncExchangeOptions,
]);
const rows = computed(() => {
  const byKey = new Map<string, DatasetRow>();
  for (const inventory of series.value) {
    byKey.set(seriesKey(inventory), { ...inventory, inventory, tasks: [] });
  }
  for (const task of tasks.value) {
    const key = seriesKey(task);
    const row = byKey.get(key);
    if (row) {
      row.tasks.push(task);
    } else {
      byKey.set(key, { exchange: task.exchange, symbol: task.symbol, interval: task.interval, tasks: [task] });
    }
  }
  return [...byKey.values()];
});
const filteredSeries = computed(() => {
  const term = searchableSymbol(symbol.value);
  const health = dataHealthFilterFromQuery(route.query.dataHealth);
  return rows.value.filter((row) =>
    (!exchange.value || row.exchange === exchange.value) &&
    searchableSymbol(row.symbol).includes(term) &&
    (health === "all" || row.tasks.some((task) => taskMatchesDataHealthFilter(task, health))),
  );
});

const dateTime = computed(() => new Intl.DateTimeFormat(locale.value, {
  timeZone: "Asia/Shanghai", year: "numeric", month: "2-digit", day: "2-digit",
  hour: "2-digit", minute: "2-digit", hourCycle: "h23",
}));
const numbers = computed(() => new Intl.NumberFormat(locale.value));
const columns = computed<DataTableColumns<DatasetRow>>(() => [
  { title: t("research.exchange"), key: "exchange", width: 110, render: (row) => exchangeNames[row.exchange] ?? row.exchange },
  { title: t("research.symbol"), key: "symbol", width: 125 },
  { title: t("research.interval"), key: "interval", width: 80 },
  {
    title: t("marketData.coverage"), key: "coverage", minWidth: 290,
    render: (row) => row.inventory ? dateTime.value.formatRange(new Date(row.inventory.from), new Date(row.inventory.to)) : "—",
  },
  { title: t("marketData.count"), key: "count", width: 110, render: (row) => numbers.value.format(row.inventory?.count ?? 0) },
  {
    title: t("marketData.syncStatus"), key: "status", minWidth: 120,
    render: (row) => {
      const task = preferredTask(row);
      return task ? h(StatusBadge, { status: task.status }) : "—";
    },
  },
  {
    title: t("marketData.updatedAt"), key: "updatedAt", width: 160,
    render: (row) => row.inventory ? dateTime.value.format(new Date(row.inventory.updatedAt)) : "—",
  },
  {
    title: t("research.actions"), key: "actions", width: 204, fixed: "right",
    render: rowActions,
  },
]);

function rowActions(row: DatasetRow) {
  const details = h(RouterLink, {
    class: "market-data-detail",
    to: datasetResearchRoute(row),
  }, () => t("marketData.details"));

  const task = preferredTask(row);
  if (!task) {
    return h(NSpace, { size: 4, align: "center", wrap: false }, () => [
      details,
      rowButton(RefreshCw, "research.startSync", () => openCreateTask(row)),
    ]);
  }

  const inactive = task.marketStatus !== "active";
  const failed = task.status === "failed" && !task.syncEnabled;
  return h(NSpace, { size: 4, align: "center", wrap: false }, () => [
    details,
    failed
      ? rowButton(RotateCcw, "common.retry", () => retryTask(task), inactive)
      : rowButton(task.syncEnabled ? Square : RefreshCw,
          task.syncEnabled ? "research.stopSync" : "research.startSync",
          () => toggleSync(task), inactive && !task.syncEnabled),
    rowButton(task.realtimeEnabled ? Square : Radio,
      task.realtimeEnabled ? "research.stopRealtime" : "research.startRealtime",
      () => toggleRealtime(task), inactive && !task.realtimeEnabled),
    rowButton(Trash2, "research.deleteTask", () => deleteTask(task)),
    taskDetailsMenu(task),
  ]);
}

function preferredTask(row: DatasetRow) {
  const regularTasks = row.tasks.filter((task) => !task.repairSourceTaskId);
  const candidates = regularTasks.length ? regularTasks : row.tasks;
  return [...candidates].sort((left, right) =>
    Number(right.status === "running") - Number(left.status === "running") ||
    Number(right.realtimeEnabled) - Number(left.realtimeEnabled) ||
    (right.latestSyncedAt ?? "").localeCompare(left.latestSyncedAt ?? "") ||
    left.createdAt.localeCompare(right.createdAt) ||
    left.id.localeCompare(right.id),
  )[0];
}

function taskDetailsMenu(task: DataSyncTask) {
  return h(NDropdown, {
    trigger: "click",
    options: [
      { key: "gaps", label: t("research.gapDetailsTitle") },
      { key: "invalid", label: t("research.invalidIssueDetailsTitle") },
    ],
    onSelect: (key: string) => {
      if (key === "gaps") void viewTaskGaps(task);
      if (key === "invalid") invalidIssueModal.value?.open(task);
    },
  }, { default: () => rowButton(ListChecks, "research.syncTasks") });
}

function rowButton(icon: typeof RefreshCw, labelKey: string, onClick?: () => void, disabled = false) {
  const label = t(labelKey);
  return h(NButton, {
    size: "small",
    quaternary: true,
    disabled,
    title: disabled ? t("research.marketNotActiveAction") : label,
    "aria-label": label,
    onClick,
  }, { icon: () => h(icon, { size: 16 }) });
}

function searchableSymbol(value: string) {
  return value.replace(/[^a-z0-9]/gi, "").toUpperCase();
}

function seriesKey(row: Pick<DatasetRow, "exchange" | "symbol" | "interval">) {
  return [row.exchange.toLowerCase(), row.symbol.toUpperCase(), row.interval.toLowerCase()].join(":");
}

function datasetResearchRoute(row: DatasetRow) {
  return { name: "research", query: { exchange: row.exchange, symbol: row.symbol, interval: row.interval } };
}

async function refreshData() {
  await Promise.all([loadSeries(), loadTasks()]);
}

function startRepairPollingForResult(result: DataSyncGapRepairResult) {
  async function refreshAfterRepair() {
    await refreshData();
    if (gapDetailsTask.value) await viewTaskGaps(gapDetailsTask.value, { resetRepairResult: false });
  }

  startRepairTaskPolling({
    repairTaskIds: result.createdTasks.map((task) => task.id),
    snapshotTaskIds: result.sourceTaskId ? [result.sourceTaskId] : [],
    onSettled: refreshAfterRepair,
    onExhausted: refreshAfterRepair,
  });
}

async function repairTaskGapsAndPoll(task: DataSyncTask) {
  await repairTaskGaps(task);
  if (taskGapRepairResult.value) startRepairPollingForResult(taskGapRepairResult.value);
}

async function loadSeries() {
  loading.value = true;
  loadFailed.value = false;
  try {
    series.value = await dataApi.listCandleSeries();
  } catch {
    loadFailed.value = true;
  } finally {
    loading.value = false;
  }
}

let refreshTimer: ReturnType<typeof setInterval> | undefined;
onMounted(() => {
  void loadSeries();
  refreshTimer = setInterval(() => {
    if (!loading.value && !tasksLoading.value && !createLoading.value &&
        tasks.value.some((task) => task.syncEnabled || task.realtimeEnabled)) {
      void refreshData();
    }
  }, 5000);
});
onUnmounted(() => clearInterval(refreshTimer));
</script>

<style scoped>
.market-data-sync-form {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: 12px;
  row-gap: 10px;
}

.market-data-sync-symbol {
  grid-column: 1 / -1;
}

.market-data-sync-form :deep(.n-date-picker) {
  width: 100%;
}

@media (max-width: 460px) {
  .market-data-sync-form {
    grid-template-columns: minmax(0, 1fr);
  }
}

.market-data-panel {
  min-width: 0;
  padding: 16px;
}

.market-data-toolbar {
  display: grid;
  grid-template-columns: minmax(0, 160px) minmax(0, 260px) 1fr auto;
  align-items: center;
  gap: 8px;
  margin-bottom: 16px;
}

.market-data-timezone {
  justify-self: end;
  font-size: 12px;
}

.market-data-panel :deep(.market-data-detail) {
  white-space: nowrap;
  color: var(--tt-primary-strong);
  text-decoration: underline;
  text-underline-offset: 3px;
}

@media (max-width: 600px) {
  .market-data-toolbar {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto auto;
  }
}
</style>
