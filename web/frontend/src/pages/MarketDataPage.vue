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
        :row-key="marketSeriesKey"
        :pagination="{ pageSize: 15, simple: compactTable }"
        :bordered="false"
        :scroll-x="1200"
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

  </section>
</template>

<script setup lang="ts">
import { Eye, Radio, RadioOff, RefreshCw, RefreshCwOff, RotateCcw, Trash2 } from "@lucide/vue";
import { NButton, NDataTable, NDatePicker, NForm, NFormItem, NInput, NModal, NSelect, NSpace, NTag, type DataTableColumns } from "naive-ui";
import { computed, h, onMounted, onUnmounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import EmptyState from "@/components/common/EmptyState.vue";
import ErrorState from "@/components/common/ErrorState.vue";
import LoadingState from "@/components/common/LoadingState.vue";
import StatusBadge from "@/components/common/StatusBadge.vue";
import MarketSymbolAutoComplete from "@/components/market/MarketSymbolAutoComplete.vue";
import { dataHealthFilterFromQuery, taskMatchesDataHealthFilter } from "@/composables/researchTaskFilters";
import { useResearchWorkspace } from "@/composables/useResearchWorkspace";
import type { DataSyncTask } from "@/types/app";
import { marketSeriesKey, marketIntervalOptions } from "@/utils/marketIntervals";
import { dataApi } from "@/services/api/data";
import type { MarketCandleSeries } from "@/types/api.generated";

type DatasetRow = Pick<MarketCandleSeries, "exchange" | "symbol" | "interval"> & {
  inventory?: MarketCandleSeries;
  tasks: DataSyncTask[];
};

const {
  canCreateTask, createForm, createLoading, createModalOpen, createTask, deleteTask,
  loadTasks, openCreateTask, retryTask, tasks, tasksError, tasksLoading, toggleRealtime, toggleSync,
} = useResearchWorkspace({ dataOnly: true });
const intervalOptions = marketIntervalOptions();
const route = useRoute();
const { locale, t } = useI18n();
const exchange = ref("");
const symbol = ref("");
const series = ref<MarketCandleSeries[]>([]);
const loading = ref(true);
const loadFailed = ref(false);
const viewportWidth = ref(window.innerWidth);
const compactTable = computed(() => viewportWidth.value <= 700);
const symbolWidth = computed(() => viewportWidth.value < 360 ? 104 : 125);

const exchangeNames: Record<string, string> = { binance: "Binance", okx: "OKX" };
const syncExchangeOptions = Object.entries(exchangeNames).map(([value, label]) => ({ value, label }));
const exchangeOptions = computed(() => [
  { value: "", label: t("marketData.allExchanges") },
  ...syncExchangeOptions,
]);
const rows = computed(() => {
  const byKey = new Map<string, DatasetRow>();
  for (const inventory of series.value) {
    byKey.set(marketSeriesKey(inventory), { ...inventory, inventory, tasks: [] });
  }
  for (const task of tasks.value) {
    const key = marketSeriesKey(task);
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
const identityColumns = computed<DataTableColumns<DatasetRow>>(() => {
  const exchangeColumn = {
    title: t("research.exchange"), key: "exchange", width: 110,
    render: (row: DatasetRow) => exchangeNames[row.exchange] ?? row.exchange,
  };
  const symbolColumn = {
    title: t("research.symbol"), key: "symbol", width: symbolWidth.value,
    fixed: "left" as const, ellipsis: { tooltip: true },
  };
  const intervalColumn = { title: t("research.interval"), key: "interval", width: 80 };
  if (compactTable.value) return [symbolColumn, exchangeColumn, intervalColumn];
  return [
    { ...exchangeColumn, fixed: "left" },
    symbolColumn,
    { ...intervalColumn, fixed: "left" },
  ];
});
const columns = computed<DataTableColumns<DatasetRow>>(() => [
  ...identityColumns.value,
  {
    title: t("marketData.coverage"), key: "coverage", minWidth: 290,
    render: (row) => row.inventory ? dateTime.value.formatRange(new Date(row.inventory.from), new Date(row.inventory.to)) : "—",
  },
  { title: t("marketData.count"), key: "count", width: 110, render: (row) => numbers.value.format(row.inventory?.count ?? 0) },
  {
    title: t("marketData.syncStatus"), key: "status", minWidth: 120,
    render: (row) => {
      const task = preferredTask(row);
      return task ? renderSyncStatus(task) : "—";
    },
  },
  {
    title: t("marketData.updatedAt"), key: "updatedAt", width: 160,
    render: (row) => row.inventory ? dateTime.value.format(new Date(row.inventory.updatedAt)) : "—",
  },
  {
    // Four 38px buttons, three 4px gaps and 20px on each side.
    title: t("research.actions"), key: "actions", width: 204, fixed: compactTable.value ? undefined : "right", align: "center",
    render: rowActions,
  },
]);

function renderSyncStatus(task: DataSyncTask) {
  if (task.syncEnabled || task.realtimeEnabled) {
    if (task.dataHealth === "retrying") {
      const retryAt = [task.nextAttemptAt, task.exchangeBackoffUntil].filter(Boolean).sort().at(-1);
      const title = retryAt ? t("marketData.syncRetryAt", { time: dateTime.value.format(new Date(retryAt)) }) : "";
      return h(NTag, { bordered: false, size: "small", type: "warning", title }, () => t("research.dataHealth.retrying"));
    }
    if (task.status === "pending" && !task.startedAt && !task.latestSyncedAt) {
      return h(NTag, { bordered: false, size: "small" }, () => t("marketData.syncQueued"));
    }
    if (task.status === "running" || task.status === "pending") {
      const label = task.realtimeEnabled && isFollowingLatest(task)
        ? "marketData.syncLive"
        : "research.dataHealth.syncing";
      return h(NTag, { bordered: false, size: "small", type: "info" }, () => t(label));
    }
  }
  return h(StatusBadge, { status: task.status, title: task.status === "failed" ? task.lastError : undefined });
}

function isFollowingLatest(task: DataSyncTask) {
  if (!task.latestSyncedAt) return false;
  const unitMilliseconds: Record<string, number> = { m: 60_000, h: 3_600_000, d: 86_400_000 };
  const step = Number(task.interval.slice(0, -1)) * unitMilliseconds[task.interval.slice(-1)];
  const currentOpen = Math.floor(Date.now() / step) * step;
  return Date.parse(task.latestSyncedAt) + step >= currentOpen;
}

const actionGroupProps = { size: 4, align: "center", justify: "center", wrap: false } as const;

function rowActions(row: DatasetRow) {
  const label = t("marketData.details");
  const details = h(RouterLink, {
    custom: true,
    to: datasetResearchRoute(row),
  }, {
    default: ({ href, navigate }: { href: string; navigate: (event: MouseEvent) => void }) =>
      h(NButton, {
        tag: "a", href, onClick: navigate, size: "small", quaternary: true,
        class: "market-data-detail", title: label, "aria-label": label,
      }, { icon: () => h(Eye, { size: 16 }) }),
  });

  const task = preferredTask(row);
  if (!task) {
    return h(NSpace, actionGroupProps, () => [
      details,
      rowButton(RefreshCw, "research.startSync", () => openCreateTask(row)),
    ]);
  }

  const inactive = task.marketStatus !== "active";
  const failed = task.status === "failed";
  return h(NSpace, actionGroupProps, () => [
    details,
    failed
      ? rowButton(RotateCcw, "common.retry", () => retryTask(task), inactive)
      : rowButton(task.syncEnabled ? RefreshCwOff : RefreshCw,
          task.syncEnabled ? "research.stopSync" : "research.startSync",
          () => toggleSync(task), !task.syncEnabled && (inactive || task.realtimeEnabled),
          task.realtimeEnabled ? "research.stopRealtime" : undefined),
    rowButton(task.realtimeEnabled ? RadioOff : Radio,
      task.realtimeEnabled ? "research.stopRealtime" : "research.startRealtime",
      () => toggleRealtime(task), failed || (inactive && !task.realtimeEnabled),
      failed ? "research.taskRetryBeforeRealtime" : undefined),
    rowButton(Trash2, "research.deleteTask", () => deleteTask(task, loadSeries)),
  ]);
}

function preferredTask(row: DatasetRow) {
  const regularTasks = row.tasks.filter((task) => !task.repairSourceTaskId);
  const candidates = regularTasks.length ? regularTasks : row.tasks;
  return [...candidates].sort((left, right) =>
    Number(right.realtimeEnabled) - Number(left.realtimeEnabled) ||
    (right.latestSyncedAt ?? "").localeCompare(left.latestSyncedAt ?? "") ||
    Number(right.status === "running") - Number(left.status === "running") ||
    left.createdAt.localeCompare(right.createdAt) ||
    left.id.localeCompare(right.id),
  )[0];
}

function rowButton(
  icon: typeof RefreshCw,
  labelKey: string,
  onClick?: () => void,
  disabled = false,
  disabledReason = "research.marketNotActiveAction",
) {
  const label = t(labelKey);
  return h(NButton, {
    size: "small",
    quaternary: true,
    disabled,
    title: disabled ? t(disabledReason) : label,
    "aria-label": label,
    onClick,
  }, { icon: () => h(icon, { size: 16 }) });
}

function searchableSymbol(value: string) {
  return value.replace(/[^a-z0-9]/gi, "").toUpperCase();
}

function datasetResearchRoute(row: DatasetRow) {
  return { name: "research", query: { exchange: row.exchange, symbol: row.symbol, interval: row.interval } };
}

async function refreshData() {
  await Promise.all([loadSeries(), loadTasks()]);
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

function updateViewportWidth() {
  viewportWidth.value = window.innerWidth;
}

let refreshTimer: ReturnType<typeof setInterval> | undefined;
onMounted(() => {
  window.addEventListener("resize", updateViewportWidth);
  void loadSeries();
  refreshTimer = setInterval(() => {
    if (!loading.value && !tasksLoading.value && !createLoading.value &&
        tasks.value.some((task) => task.syncEnabled || task.realtimeEnabled)) {
      void refreshData();
    }
  }, 5000);
});
onUnmounted(() => {
  window.removeEventListener("resize", updateViewportWidth);
  clearInterval(refreshTimer);
});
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
  padding-block: 16px;
  overflow: hidden;
}

.market-data-toolbar,
.market-data-panel :deep(.n-data-table__pagination) {
  padding-inline: 20px;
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

@media (max-width: 600px) {
  .market-data-toolbar {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto auto;
    padding-inline: 12px;
    margin-bottom: 12px;
  }
}

@media (max-width: 460px) {
  .market-data-toolbar {
    grid-template-columns: minmax(0, 1fr) auto auto;
  }

  .market-data-toolbar :deep(.n-input) {
    grid-area: 2 / 1 / 3 / -1;
  }
}
</style>
