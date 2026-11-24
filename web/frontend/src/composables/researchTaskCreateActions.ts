import { errorMessage, type ResearchForm } from "@/composables/researchWorkspaceHelpers";
import { ApiError } from "@/services/api/client";
import { dataApi } from "@/services/api/data";
import type { CreateDataSyncTask } from "@/types/app";
import { readMarketInstrumentCatalogStatus } from "@/utils/marketInstrumentCatalog";
import type { FirstVersionMarketInterval } from "@/utils/marketIntervals";
import { normalizeSymbolInput } from "@/utils/marketSymbols";

type ResearchTaskCreateOptions = {
  closeCreateModal: () => void;
  form: ResearchForm;
  loadTasks: () => Promise<unknown>;
  message: {
    error: (content: string) => void;
    success: (content: string) => void;
  };
  t: (key: string) => string;
};

export async function createResearchDataSyncTask(options: ResearchTaskCreateOptions) {
  const request = createDataSyncTaskRequest(options.form);
  let instrumentStatus: "active" | "inactive" | "missing";
  try {
    instrumentStatus = await readMarketInstrumentCatalogStatus(request.exchange, request.symbol);
  } catch {
    options.message.error(options.t("research.instrumentValidationFailed"));
    return;
  }
  if (instrumentStatus === "inactive") {
    options.message.error(options.t("research.instrumentInactive"));
    return;
  }
  if (instrumentStatus === "missing") {
    options.message.error(options.t("research.instrumentNotInCatalog"));
    return;
  }

  let task;
  try {
    task = await dataApi.createTask(request);
  } catch (error) {
    options.message.error(error instanceof ApiError && error.status === 409
      ? options.t("marketData.syncAlreadyExists")
      : errorMessage(error, options.t("research.taskCreateFailed")));
    return;
  }

  options.closeCreateModal();
  try {
    await dataApi.setSync(task.id, true);
    options.message.success(options.t("research.taskSyncStarted"));
  } catch {
    options.message.error(options.t("research.taskSyncStartFailed"));
  } finally {
    await options.loadTasks();
  }
}

const syncIntervalMinutes: Record<FirstVersionMarketInterval, number> = {
  "1m": 1,
  "5m": 5,
  "15m": 15,
  "1h": 60,
  "4h": 240,
  "1d": 1440,
};

function alignedISOString(value: number | null, interval: string) {
  if (value === null) return undefined;
  const intervalMs = syncIntervalMinutes[interval as FirstVersionMarketInterval] * 60_000;
  const aligned = intervalMs ? Math.floor(value / intervalMs) * intervalMs : value;
  return new Date(aligned).toISOString();
}

function createDataSyncTaskRequest(form: ResearchForm): CreateDataSyncTask {
  return {
    exchange: form.exchange,
    symbol: normalizeSymbolInput(form.symbol),
    interval: form.interval,
    startTime: alignedISOString(form.startTime, form.interval),
    endTime: alignedISOString(form.endTime, form.interval),
  };
}
