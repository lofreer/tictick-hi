<template>
  <section class="page">
    <header class="page-header">
      <div>
        <h1 class="page-title">{{ t("page.backtests.title") }}</h1>
        <p class="page-subtitle">{{ t("page.backtests.subtitle") }}</p>
      </div>
      <NButton type="primary" @click="router.push({ name: 'backtests-new' })">
        <template #icon>
          <Plus :size="17" />
        </template>
        {{ t("backtests.create") }}
      </NButton>
    </header>

    <section class="surface backtests-panel">
      <div class="backtests-panel__header">
        <NRadioGroup :value="statusFilter" size="small" :aria-label="t('backtests.statusFilter')" @update:value="setStatusFilter">
          <NRadioButton v-for="option in statusFilterOptions" :key="option.value" :value="option.value">
            {{ option.label }}
          </NRadioButton>
        </NRadioGroup>
      </div>
      <LoadingState v-if="loading" />
      <ErrorState v-else-if="error" :title="error" retryable @retry="loadBacktests" />
      <EmptyState v-else-if="tasks.length === 0" :title="t('backtests.noBacktests')" />
      <EmptyState v-else-if="filteredTasks.length === 0" :title="t('backtests.noBacktestsForFilter')" />
      <div v-else class="backtests-table-wrap">
        <table class="backtests-table table-pin-left">
          <colgroup>
            <col class="backtests-table__name-col" />
            <col class="backtests-table__market-col" />
            <col class="backtests-table__range-col" />
            <col />
            <col class="backtests-table__result-col" />
            <col class="backtests-table__created-col" />
            <col class="backtests-table__actions-col" />
          </colgroup>
          <thead>
            <tr>
              <th class="pin-primary">{{ t("backtests.name") }}</th>
              <th class="pin-secondary">{{ t("backtests.market") }}</th>
              <th>{{ t("backtests.timeRange") }}</th>
              <th>{{ t("strategy.strategy") }}</th>
              <th>{{ t("backtests.result") }}</th>
              <th>{{ t("backtests.createdAt") }}</th>
              <th class="table-actions">{{ t("research.actions") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="task in filteredTasks" :key="task.id">
              <td class="pin-primary">
                <RouterLink class="backtests-table__name" :title="task.name" :to="{ name: 'backtests-detail', params: { id: task.id } }">
                  {{ task.name }}
                </RouterLink>
                <StatusBadge :status="task.status" />
              </td>
              <td class="pin-secondary">
                <span class="backtests-table__primary">{{ task.symbol }}</span>
                <span class="backtests-table__secondary">{{ task.exchange }} · {{ marketInterval(task) }}</span>
              </td>
              <td class="backtests-table__time">
                <span class="backtests-table__primary">{{ formatDate(task.startTime) }}</span>
                <span class="backtests-table__secondary">{{ formatDate(task.endTime) }}</span>
              </td>
              <td>
                <span class="backtests-table__primary backtests-table__ellipsis" :title="task.strategyId">{{ task.strategyId }}</span>
                <span v-if="Object.keys(task.strategyParams).length" class="backtests-table__secondary backtests-table__ellipsis" :title="paramSummary(task.strategyParams)">
                  {{ paramSummary(task.strategyParams) }}
                </span>
              </td>
              <td>
                <NButton v-if="task.status === 'failed'" size="small" text type="error" @click="failureTask = task">
                  {{ t("backtests.failureReason") }}
                </NButton>
                <template v-else>{{ resultSummary(task.resultSummary) }}</template>
              </td>
              <td class="backtests-table__time">{{ formatDate(task.createdAt) }}</td>
              <td class="table-actions">
                <NSpace :size="4" align="center" justify="center" :wrap="false">
                  <RouterLink v-slot="{ href, navigate }" :to="{ name: 'backtests-detail', params: { id: task.id } }" custom>
                    <NButton tag="a" :href="href" size="small" quaternary :title="t('common.view')" :aria-label="t('common.view')" @click="navigate">
                      <template #icon><Eye :size="16" /></template>
                    </NButton>
                  </RouterLink>
                  <NButton
                    size="small"
                    quaternary
                    :title="runLabel(task)"
                    :aria-label="runLabel(task)"
                    :loading="startingTaskId === task.id"
                    :disabled="startingTaskId !== '' || !canStart(task)"
                    @click="startTask(task)"
                  >
                    <template #icon>
                      <RotateCcw v-if="task.status === 'failed'" :size="16" />
                      <Play v-else :size="16" />
                    </template>
                  </NButton>
                  <NButton
                    size="small"
                    quaternary
                    :disabled="!canDelete(task)"
                    :title="canDelete(task) ? t('common.delete') : t('backtests.deleteUnavailable')"
                    :aria-label="t('common.delete')"
                    @click="confirmDelete(task)"
                  >
                    <template #icon><Trash2 :size="16" /></template>
                  </NButton>
                </NSpace>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
    <NModal
      :show="failureTask !== null"
      preset="card"
      :title="t('backtests.failureReason')"
      style="width: min(560px, calc(100vw - 32px))"
      @update:show="(show) => { if (!show) failureTask = null; }"
    >
      <BacktestFailureDetails :error="failureTask?.lastError" />
    </NModal>
  </section>
</template>

<script setup lang="ts">
import { Eye, Play, Plus, RotateCcw, Trash2 } from "@lucide/vue";
import { NButton, NModal, NRadioButton, NRadioGroup, NSpace, useDialog, useMessage } from "naive-ui";
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";

import BacktestFailureDetails from "@/components/backtests/BacktestFailureDetails.vue";
import EmptyState from "@/components/common/EmptyState.vue";
import ErrorState from "@/components/common/ErrorState.vue";
import LoadingState from "@/components/common/LoadingState.vue";
import StatusBadge from "@/components/common/StatusBadge.vue";
import { ApiError } from "@/services/api/client";
import { backtestsApi } from "@/services/api/backtests";
import type { BacktestTask } from "@/types/app";
import { taskMatchesStatusFilter, taskStatusFilterFromQuery, taskStatusQueryValue, type TaskStatusFilter } from "./taskStatusFilters";

const dialog = useDialog();
const message = useMessage();
const router = useRouter();
const route = useRoute();
const { t, d, n } = useI18n();
const tasks = ref<BacktestTask[]>([]);
const loading = ref(false);
const error = ref("");
const startingTaskId = ref("");
const failureTask = ref<BacktestTask | null>(null);
let pollTimer: ReturnType<typeof setInterval> | undefined;
let taskRevision = 0;
let polling = false;
const statusFilter = ref<TaskStatusFilter>(taskStatusFilterFromQuery(route.query.status));
const statusFilterOptions = computed(() => [
  { label: t("backtests.status.all"), value: "all" },
  { label: t("status.running"), value: "running" },
  { label: t("status.failed"), value: "failed" },
  { label: t("status.succeeded"), value: "succeeded" },
]);
const filteredTasks = computed(() => tasks.value.filter((task) => taskMatchesStatusFilter(task, statusFilter.value)));

onMounted(() => {
  void loadBacktests();
  pollTimer = setInterval(refreshActiveTasks, 3000);
});

onUnmounted(() => clearInterval(pollTimer));

async function refreshActiveTasks() {
  if (loading.value || polling || !tasks.value.some(({ status }) => status === "pending" || status === "running")) return;

  polling = true;
  const revision = taskRevision;
  try {
    const latest = await backtestsApi.listBacktests();
    if (revision === taskRevision) tasks.value = latest;
  } catch {
    // Keep the last known status during a transient polling failure.
  } finally {
    polling = false;
  }
}

watch(
  () => route.query.status,
  (value) => {
    statusFilter.value = taskStatusFilterFromQuery(value);
  },
);

async function loadBacktests() {
  loading.value = true;
  error.value = "";
  try {
    tasks.value = await backtestsApi.listBacktests();
  } catch (loadError) {
    tasks.value = [];
    error.value = errorMessage(loadError, t("backtests.loadFailed"));
  } finally {
    loading.value = false;
  }
}

function canStart(task: BacktestTask) {
  return task.status === "draft" || task.status === "failed";
}

function runLabel(task: BacktestTask) {
  if (task.status === "draft") return t("backtests.start");
  if (task.status === "failed") return t("common.retry");
  if (task.status === "pending") return t("backtests.queued");
  return t(`status.${task.status}`);
}

async function startTask(task: BacktestTask) {
  startingTaskId.value = task.id;
  try {
    const queued = await backtestsApi.startBacktest(task.id);
    taskRevision++;
    tasks.value = tasks.value.map((row) => row.id === queued.id ? queued : row);
  } catch (startError) {
    message.error(errorMessage(startError, t("backtests.startFailed")));
    if (startError instanceof ApiError && [404, 409].includes(startError.status)) {
      taskRevision++;
      await loadBacktests();
    }
  } finally {
    startingTaskId.value = "";
  }
}

function canDelete(task: BacktestTask) {
  return ["draft", "pending", "succeeded", "failed", "cancelled"].includes(task.status);
}

function confirmDelete(task: BacktestTask) {
  dialog.warning({
    title: t("backtests.deleteTitle"),
    content: t("backtests.deleteContent", { name: task.name }),
    positiveText: t("common.delete"),
    negativeText: t("common.cancel"),
    onPositiveClick: async () => {
      try {
        await backtestsApi.deleteBacktest(task.id);
        taskRevision++;
        tasks.value = tasks.value.filter(({ id }) => id !== task.id);
        message.success(t("backtests.deleted"));
      } catch (deleteError) {
        if (deleteError instanceof ApiError && [404, 409].includes(deleteError.status)) {
          message.warning(t(deleteError.status === 409 ? "backtests.deleteUnavailable" : "backtests.deleteMissing"));
          await loadBacktests();
          return;
        }
        message.error(errorMessage(deleteError, t("backtests.deleteFailed")));
        return false;
      }
    },
  });
}

function marketInterval(task: BacktestTask) {
  if (task.triggerMode === "minute_replay" && task.interval !== "1m") {
    return `${task.interval} → 1m`;
  }
  return task.interval;
}

function paramSummary(params: Record<string, unknown>) {
  return Object.entries(params).map(([key, value]) => `${key}: ${String(value)}`).join(" · ");
}

function resultSummary(summary: Record<string, unknown>) {
  const totalOrders = summary.totalOrders ?? summary.orderCount;
  if (totalOrders !== undefined) {
    return `${t("backtests.orders")}: ${typeof totalOrders === "number" ? n(totalOrders) : String(totalOrders)}`;
  }
  return "-";
}

async function setStatusFilter(value: string) {
  statusFilter.value = taskStatusFilterFromQuery(value);
  const nextQuery = { ...route.query };
  const status = taskStatusQueryValue(statusFilter.value);
  if (status) nextQuery.status = status;
  else delete nextQuery.status;
  await router.replace({ query: nextQuery });
}

function formatDate(value?: string) {
  return value ? d(new Date(value), {
    year: "numeric", month: "2-digit", day: "2-digit",
    hour: "2-digit", minute: "2-digit", second: "2-digit",
  }) : "—";
}

function errorMessage(loadError: unknown, fallback: string) {
  if (loadError instanceof Error && loadError.message) {
    return loadError.message;
  }
  return fallback;
}
</script>

<style scoped>
.backtests-panel {
  overflow: hidden;
}

.backtests-panel__header {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 10px;
  padding: 14px 20px;
  border-bottom: 1px solid var(--tt-line);
  background: var(--tt-surface-subtle);
}

.backtests-panel__header :deep(.n-radio-button) {
  min-width: 74px;
  text-align: center;
}

.backtests-table-wrap {
  overflow-x: auto;
}

.backtests-table {
  width: 100%;
  --pin-primary-width: 248px;
  --pin-secondary-width: 146px;
  min-width: 1160px;
  border-collapse: separate;
  border-spacing: 0;
}

.backtests-table__name-col { width: var(--pin-primary-width); }
.backtests-table__market-col { width: var(--pin-secondary-width); }
.backtests-table__range-col { width: 178px; }
.backtests-table__result-col { width: 135px; }
.backtests-table__created-col { width: 164px; }
/* 14px left inset, three 38px buttons, two 4px gaps and the header's 20px right inset. */
.backtests-table__actions-col { width: 156px; }

.backtests-table th,
.backtests-table td {
  padding: 11px 14px;
  border-bottom: 1px solid var(--tt-line-soft);
  font-size: var(--tt-font-sm);
  line-height: 1.5;
  text-align: left;
  vertical-align: middle;
  white-space: nowrap;
}

.backtests-table th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--tt-surface-subtle);
  color: var(--tt-muted);
  font-size: var(--tt-font-xs);
  font-weight: 600;
  letter-spacing: 0.04em;
  text-transform: uppercase;
}

.backtests-table tbody tr {
  transition: background var(--tt-transition-fast);
}

.backtests-table tbody tr:hover {
  background: color-mix(in srgb, var(--tt-primary-soft) 28%, transparent);
}

.backtests-table tbody tr:last-child td {
  border-bottom: 0;
}

.backtests-table__primary,
.backtests-table__secondary,
.backtests-table__ellipsis {
  display: block;
}

.backtests-table__secondary {
  margin-top: 3px;
  color: var(--tt-muted);
  font-size: var(--tt-font-xs);
}

.backtests-table__time {
  font-variant-numeric: tabular-nums;
}

.backtests-table__ellipsis {
  overflow: hidden;
  text-overflow: ellipsis;
}

.backtests-table__name {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  white-space: normal;
  overflow-wrap: anywhere;
  margin-bottom: 5px;
  font-weight: 600;
}

@media (max-width: 700px) {
  .backtests-table {
    --pin-primary-width: min(156px, 42vw);
  }

  .backtests-panel__header :deep(.n-radio-button) {
    min-width: 0;
  }
}

.backtests-table__name:hover {
  color: var(--tt-primary);
}
</style>
