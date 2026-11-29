import { useDialog, useMessage } from "naive-ui";
import { computed, onMounted, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";

import {
  candleQuery,
  candleWindowForTimeRange,
  canLoadNextCandleWindow,
  errorMessage,
  initialResearchForm,
  nextCandleWindow,
  readOptionalQuery,
  readQuery,
  repairSourceTask,
  researchQuery,
  selectedTaskMatchesMarket,
  taskGapRepairFeedback,
  type ResearchTimeRangePreset,
} from "@/composables/researchWorkspaceHelpers";
import { researchChartGapMarkers } from "@/composables/researchChartGapMarkers";
import { repairChartGap } from "@/composables/researchGapRepairActions";
import { dataHealthFilterFromQuery, dataHealthQueryValue, taskMatchesDataHealthFilter } from "@/composables/researchTaskFilters";
import { loadResearchTaskSnapshots } from "@/composables/researchTaskSnapshots";
import { retryResearchSyncTask, toggleResearchRealtimeTask, toggleResearchSyncTask } from "@/composables/researchTaskCommandActions";
import { createResearchDataSyncTask } from "@/composables/researchTaskCreateActions";
import { useResearchCandles } from "@/composables/useResearchCandles";
import { useMarketInstrumentSyncStatuses } from "@/composables/useMarketInstrumentSyncStatuses";
import { useMarketSymbolNormalization } from "@/composables/useMarketSymbolNormalization";
import { dataApi } from "@/services/api/data";
import type { DataSyncGapList, DataSyncGapRepairResult, DataSyncTask } from "@/types/app";
import { coerceSymbolForExchange, isSymbolFormatForExchange, normalizeSymbolInput } from "@/utils/marketSymbols";

export function useResearchWorkspace({ dataOnly = false } = {}) {
  const route = useRoute();
  const router = useRouter();
  const dialog = useDialog();
  const message = useMessage();
  const { t } = useI18n();

  const initialExchange = readQuery(route.query.exchange, "binance");
  const exchange = ref(initialExchange);
  const symbol = ref(coerceSymbolForExchange(initialExchange, readQuery(route.query.symbol, "BTCUSDT")));
  const interval = ref(readQuery(route.query.interval, "1m"));
  const initialCandleWindowCursor = readOptionalQuery(route.query.cursor);
  const candleWindowCursor = ref(initialCandleWindowCursor);
  const candleWindowFrom = ref(initialCandleWindowCursor ? "" : readOptionalQuery(route.query.from));
  const candleWindowTo = ref(initialCandleWindowCursor ? "" : readOptionalQuery(route.query.to));
  const followsLatest = computed(() => !candleWindowFrom.value && !candleWindowTo.value && !candleWindowCursor.value);
  const { candleResult, candles, candlesError, candlesLoading, historyLoading, loadCandles, loadEarlierCandles } = useResearchCandles({
    query: () => isSymbolFormatForExchange(exchange.value, symbol.value)
      ? { ...candleQuery(exchange.value, normalizeSymbolInput(symbol.value), interval.value,
          candleWindowFrom.value, candleWindowTo.value, candleWindowCursor.value),
        ...(followsLatest.value ? { includeCurrent: true } : {}) }
      : null,
    shouldPoll: () => !dataOnly && followsLatest.value,
    t,
  });
  const tasks = ref<DataSyncTask[]>([]);
  const tasksLoading = ref(false);
  const createLoading = ref(false);
  const repairGapLoading = ref(false);
  const repairTaskGapsLoadingId = ref("");
  const gapDetailsModalOpen = ref(false);
  const gapDetailsLoading = ref(false);
  const gapDetailsError = ref("");
  const gapDetailsTask = ref<DataSyncTask | null>(null);
  const gapDetails = ref<DataSyncGapList | null>(null);
  const taskGapRepairNotice = ref("");
  const taskGapRepairNoticeType = ref<"success" | "error" | "warning" | "default">("default");
  const taskGapRepairResult = ref<DataSyncGapRepairResult | null>(null);
  const tasksError = ref("");
  const createModalOpen = ref(false);
  const selectedChartTask = ref<DataSyncTask | null>(null);
  const dataHealthFilter = ref(dataHealthFilterFromQuery(route.query.dataHealth));
  const createForm = reactive(initialResearchForm(exchange.value, symbol.value, interval.value));
  const {
    create: createMarketInstrumentSyncStatus,
    current: currentMarketInstrumentSyncStatus,
    error: marketInstrumentSyncStatusError,
    load: loadMarketInstrumentSyncStatuses,
  } = useMarketInstrumentSyncStatuses(exchange, computed(() => createForm.exchange), (error) =>
    errorMessage(error, t("research.instrumentCatalogStatusLoadFailed")),
  );
  const canCreateTask = computed(
    () =>
      createForm.exchange !== "" &&
      createForm.symbol !== "" &&
      createForm.interval !== "" &&
      isSymbolFormatForExchange(createForm.exchange, createForm.symbol) &&
      (createForm.startTime === null || createForm.endTime === null || createForm.startTime < createForm.endTime),
  );
  const firstRepairableGap = computed(() => candleResult.value?.gaps[0] ?? null);
  const canRepairGap = computed(() => firstRepairableGap.value !== null);
  const chartMarkers = computed(() => researchChartGapMarkers(candles.value, candleResult.value, t));
  const selectedRepairSourceTask = computed(() =>
    repairSourceTask(selectedChartTask.value, exchange.value, normalizeSymbolInput(symbol.value), candleResult.value?.baseInterval || interval.value),
  );
  const canLoadNextCandles = computed(() => canLoadNextCandleWindow(candleResult.value));
  const filteredTasks = computed(() => tasks.value.filter((task) => taskMatchesDataHealthFilter(task, dataHealthFilter.value)));
  const tasksEmptyTitle = computed(() => dataHealthFilter.value === "all" ? t("research.noTasks") : t("research.noTasksForFilter"));
  useMarketSymbolNormalization(exchange, symbol, createForm);

  watch([exchange, symbol, interval, candleWindowFrom, candleWindowTo, candleWindowCursor], (nextValues, previousValues) => {
    if (dataOnly) return;
    const contextChanged =
      nextValues[0] !== previousValues[0] || nextValues[1] !== previousValues[1] || nextValues[2] !== previousValues[2];
    if (contextChanged && (candleWindowFrom.value || candleWindowTo.value || candleWindowCursor.value)) {
      candleWindowFrom.value = "";
      candleWindowTo.value = "";
      candleWindowCursor.value = "";
      return;
    }
    if (
      contextChanged &&
      selectedChartTask.value &&
      !selectedTaskMatchesMarket(selectedChartTask.value, exchange.value, normalizeSymbolInput(symbol.value))
    ) {
      selectedChartTask.value = null;
    }
    replaceResearchQuery();
    void loadCandles();
  });

  onMounted(() => {
    if (dataOnly) {
      void loadTasks();
    } else {
      void Promise.all([loadTasks(), loadCandles(), loadMarketInstrumentSyncStatuses()]);
    }
  });
  if (dataOnly) watch(() => route.query.dataHealth, () => { void loadTasks(); });
  let taskListRequest = 0;
  async function loadTasks() {
    const request = ++taskListRequest;
    tasksLoading.value = true;
    tasksError.value = "";
    try {
      const health = dataHealthFilterFromQuery(route.query.dataHealth);
      const result = dataOnly && (health === "all" || health === "failed")
        ? await dataApi.listTasks("state")
        : await dataApi.listTasks();
      if (request === taskListRequest) tasks.value = result;
      return tasks.value;
    } catch (error) {
      if (request === taskListRequest) tasksError.value = errorMessage(error, t("research.tasksLoadFailed"));
      return tasks.value;
    } finally {
      if (request === taskListRequest) tasksLoading.value = false;
    }
  }

  async function loadRepairTaskSnapshots(ids: string[]) { return loadResearchTaskSnapshots(ids, { gapDetailsTask, selectedChartTask, tasks }); }

  function openCreateTask(source?: Pick<DataSyncTask, "exchange" | "symbol" | "interval">) {
    createForm.exchange = source?.exchange ?? exchange.value;
    createForm.symbol = coerceSymbolForExchange(createForm.exchange, source?.symbol ?? symbol.value);
    createForm.interval = source?.interval ?? "1m";
    createForm.startTime = null;
    createForm.endTime = null;
    createModalOpen.value = true;
  }

  async function createTask() {
    if (createLoading.value) return;
    if (!canCreateTask.value) {
      const validationMessage = !createForm.exchange || !createForm.symbol || !createForm.interval
        ? "research.requiredFields"
        : isSymbolFormatForExchange(createForm.exchange, createForm.symbol)
          ? "research.invalidSyncWindow"
          : "research.invalidSymbolFormat";
      message.error(t(validationMessage));
      return;
    }

    createLoading.value = true;
    try {
      await createResearchDataSyncTask({
        closeCreateModal: () => {
          createModalOpen.value = false;
        },
        form: createForm,
        loadTasks,
        message,
        t,
      });
    } finally {
      createLoading.value = false;
    }
  }

  function selectTask(task: DataSyncTask) {
    exchange.value = task.exchange;
    symbol.value = task.symbol;
    interval.value = task.interval;
    candleWindowFrom.value = "";
    candleWindowTo.value = "";
    candleWindowCursor.value = "";
    selectedChartTask.value = task;
  }

  function loadNextCandles() { applyCandleWindow(nextCandleWindow(candleResult.value)); }

  function applyTimeRange(preset: ResearchTimeRangePreset, now = new Date()) {
    const previousWindow = `${candleWindowCursor.value}|${candleWindowFrom.value}|${candleWindowTo.value}`;
    applyCandleWindow(candleWindowForTimeRange(preset, now));
    if (previousWindow === `${candleWindowCursor.value}|${candleWindowFrom.value}|${candleWindowTo.value}`) void loadCandles();
  }

  function applyCandleWindow(window: { cursor?: string; from?: string; to?: string } | null) {
    if (!window) return;
    candleWindowCursor.value = window.cursor ?? "";
    candleWindowFrom.value = window.from ?? "";
    candleWindowTo.value = window.to ?? "";
  }

  function replaceResearchQuery() {
    const query = researchQuery(exchange.value, symbol.value, interval.value, candleWindowFrom.value, candleWindowTo.value, candleWindowCursor.value, dataHealthQueryValue(dataHealthFilter.value));
    router.replace({
      name: "research",
      query,
    });
  }

  function deleteTask(task: DataSyncTask, refreshInventory?: () => Promise<void>) {
    const market = `${task.exchange} / ${task.symbol} / ${task.interval}`;
    dialog.warning({
      title: t("research.deleteConfirmTitle"),
      content: t("research.deleteConfirmContent", { market }),
      positiveText: t("common.delete"),
      negativeText: t("common.cancel"),
      onPositiveClick: () => runAction(async () => {
        await dataApi.deleteTask(task.id);
        message.success(t("research.taskDeleted"));
        await Promise.all([loadTasks(), refreshInventory?.()]);
      }),
    });
  }

  async function toggleRealtime(task: DataSyncTask) { await toggleResearchRealtimeTask({ loadTasks, message, t, task }); }

  async function toggleSync(task: DataSyncTask) { await toggleResearchSyncTask({ loadTasks, message, t, task }); }

  async function retryTask(task: DataSyncTask) { await retryResearchSyncTask({ loadTasks, message, t, task }); }

  async function viewTaskGaps(task: DataSyncTask, options: { resetRepairResult?: boolean } = {}) {
    if (options.resetRepairResult !== false) {
      resetTaskGapRepairResult();
    }
    gapDetailsTask.value = task;
    gapDetails.value = null;
    gapDetailsError.value = "";
    gapDetailsModalOpen.value = true;
    gapDetailsLoading.value = true;
    try {
      gapDetails.value = await dataApi.getTaskGaps(task.id);
    } catch (error) {
      gapDetailsError.value = errorMessage(error, t("research.gapDetailsLoadFailed"));
    } finally {
      gapDetailsLoading.value = false;
    }
  }

  async function repairTaskGaps(task: DataSyncTask) {
    if (repairTaskGapsLoadingId.value) {
      return;
    }
    repairTaskGapsLoadingId.value = task.id;
    taskGapRepairNotice.value = "";
    taskGapRepairNoticeType.value = "default";
    taskGapRepairResult.value = null;
    try {
      const result = await dataApi.repairTaskGaps(task.id);
      taskGapRepairResult.value = result;
      const feedback = taskGapRepairFeedback(result);
      taskGapRepairNotice.value = t(feedback.messageKey, feedback.values ?? {});
      taskGapRepairNoticeType.value = feedback.type;
      message.success(taskGapRepairNotice.value);
      await loadTasks();
      await viewTaskGaps(task, { resetRepairResult: false });
    } catch {
      taskGapRepairNotice.value = t("research.taskGapRepairFailed");
      taskGapRepairNoticeType.value = "error";
      gapDetailsTask.value = task;
      gapDetails.value = null;
      gapDetailsError.value = "";
      gapDetailsLoading.value = false;
      gapDetailsModalOpen.value = true;
      message.error(t("research.taskGapRepairFailed"));
    } finally {
      repairTaskGapsLoadingId.value = "";
    }
  }

  function resetTaskGapRepairResult() {
    taskGapRepairNotice.value = "";
    taskGapRepairNoticeType.value = "default";
    taskGapRepairResult.value = null;
  }

  async function repairFirstGap() {
    const gap = firstRepairableGap.value;
    if (!gap) {
      message.error(t("research.noRepairableGap"));
      return;
    }
    const repairInterval = candleResult.value?.baseInterval || interval.value;

    repairGapLoading.value = true;
    try {
      return await repairChartGap({
        exchange: exchange.value,
        gap,
        loadCandles,
        loadTasks,
        onSuccess: (messageKey) => message.success(t(messageKey)),
        repairInterval,
        sourceTask: selectedRepairSourceTask.value,
        symbol: normalizeSymbolInput(symbol.value),
      });
    } catch (error) {
      message.error(errorMessage(error, t("research.gapRepairFailed")));
    } finally {
      repairGapLoading.value = false;
    }
  }

  async function runAction(action: () => Promise<void>, fallback = t("research.taskUpdateFailed")) {
    try {
      await action();
    } catch (error) {
      message.error(errorMessage(error, fallback));
    }
  }
  return {
    canCreateTask,
    canRepairGap,
    candleResult,
    candles,
    candlesError,
    candlesLoading,
    chartMarkers,
    canLoadNextCandles,
    createForm,
    createLoading,
    createModalOpen,
    createMarketInstrumentSyncStatus,
    createTask,
    currentMarketInstrumentSyncStatus,
    deleteTask,
    exchange,
    filteredTasks,
    followsLatest,
    applyTimeRange,
    gapDetails,
    gapDetailsError,
    gapDetailsLoading,
    gapDetailsModalOpen,
    gapDetailsTask,
    interval,
    loadCandles,
    loadEarlierCandles,
    historyLoading,
    loadMarketInstrumentSyncStatuses,
    loadNextCandles,
    loadRepairTaskSnapshots,
    loadTasks,
    openCreateTask,
    repairFirstGap,
    repairGapLoading,
    repairTaskGaps,
    repairTaskGapsLoadingId,
    retryTask,
    selectTask,
    symbol,
    marketInstrumentSyncStatusError,
    tasks, tasksEmptyTitle,
    tasksError,
    tasksLoading,
    taskGapRepairNotice,
    taskGapRepairNoticeType,
    taskGapRepairResult,
    toggleRealtime,
    toggleSync,
    viewTaskGaps,
  };
}
