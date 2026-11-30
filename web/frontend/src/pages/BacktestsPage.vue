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
        <h2>{{ t("page.backtests.title") }}</h2>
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
        <table class="backtests-table table-pin-left table-pin-left--auto">
          <thead>
            <tr>
              <th class="pin-primary">{{ t("backtests.name") }}</th>
              <th>{{ t("backtests.market") }}</th>
              <th>{{ t("backtests.timeRange") }}</th>
              <th>{{ t("strategy.strategy") }}</th>
              <th>{{ t("backtests.params") }}</th>
              <th>{{ t("backtests.result") }}</th>
              <th>{{ t("backtests.createdAt") }}</th>
              <th>{{ t("research.actions") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="task in filteredTasks" :key="task.id">
              <td class="pin-primary pinned-task">
                <RouterLink class="backtests-table__name" :to="{ name: 'backtests-detail', params: { id: task.id } }">
                  {{ task.name }}
                </RouterLink>
                <StatusBadge :status="task.status" />
              </td>
              <td>{{ task.exchange }} / {{ task.symbol }} / {{ task.interval }}</td>
              <td>{{ timeRange(task) }}</td>
              <td>{{ task.strategyId }}</td>
              <td>{{ paramSummary(task.strategyParams) }}</td>
              <td>
                <span v-if="task.lastError" class="backtests-table__error" :title="task.lastError">{{ task.lastError }}</span>
                <template v-else>{{ resultSummary(task.resultSummary) }}</template>
              </td>
              <td>{{ formatDate(task.createdAt) }}</td>
              <td>
                <NSpace :size="4" align="center" :wrap="false">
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
  </section>
</template>

<script setup lang="ts">
import { Eye, Play, Plus, RotateCcw, Trash2 } from "@lucide/vue";
import { NButton, NRadioButton, NRadioGroup, NSpace, useDialog, useMessage } from "naive-ui";
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";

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
const { t } = useI18n();
const tasks = ref<BacktestTask[]>([]);
const loading = ref(false);
const error = ref("");
const startingTaskId = ref("");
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

function timeRange(task: BacktestTask) {
  return `${formatDate(task.startTime)} - ${formatDate(task.endTime)}`;
}

function paramSummary(params: Record<string, unknown>) {
  const entries = Object.entries(params);
  if (entries.length === 0) {
    return "-";
  }
  return entries
    .slice(0, 4)
    .map(([key, value]) => `${key}: ${String(value)}`)
    .join(", ");
}

function resultSummary(summary: Record<string, unknown>) {
  const totalOrders = summary.totalOrders ?? summary.orderCount;
  if (totalOrders !== undefined) {
    return `${t("backtests.orders")}: ${String(totalOrders)}`;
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
  return value ? new Date(value).toLocaleString() : "-";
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
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
  padding: 14px 20px;
  border-bottom: 1px solid var(--tt-line);
  background: var(--tt-surface-subtle);
}

.backtests-panel__header h2 {
  margin: 0;
  font-size: var(--tt-font-md);
  line-height: 1.35;
  font-weight: 640;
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
  min-width: 960px;
  border-collapse: separate;
  border-spacing: 0;
}

.backtests-table th,
.backtests-table td {
  padding: 10px 16px;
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

.backtests-table__error {
  display: block;
  max-width: 260px;
  white-space: normal;
  overflow-wrap: anywhere;
}

.backtests-table__name {
  display: inline-flex;
  max-width: 260px;
  margin-right: 8px;
  overflow-wrap: anywhere;
  font-weight: 600;
}

.backtests-table__name:hover {
  color: var(--tt-primary);
}
</style>
