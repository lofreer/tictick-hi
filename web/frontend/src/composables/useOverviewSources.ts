// Keep task status and the much slower historical candle inspection independent.
import { computed, onBeforeUnmount, ref, shallowRef } from "vue";
import { useI18n } from "vue-i18n";

import { backtestsApi } from "@/services/api/backtests";
import { dataApi } from "@/services/api/data";
import { systemApi } from "@/services/api/system";
import { tradingApi } from "@/services/api/trading";
import { useAuthStore } from "@/stores/auth";
import type { BacktestTask, DataSyncTask, Notification, SystemHealth, TradingTask } from "@/types/app";

export function useOverviewSources() {
  const { t } = useI18n();
  const auth = useAuthStore();
  const canReadSystemNotifications = computed(() => auth.operator?.role === "admin");
  const health = shallowRef<SystemHealth | null>(null);
  const dataSyncTasks = shallowRef<DataSyncTask[]>([]);
  const backtests = shallowRef<BacktestTask[]>([]);
  const tradingTasks = shallowRef<TradingTask[]>([]);
  const notifications = shallowRef<Notification[]>([]);
  const ready = ref(new Set<string>());
  const loading = ref(false);
  const error = ref("");
  const hasLoaded = ref(false);
  const quality = ref<"idle" | "checking" | "ready" | "failed">("idle");
  let inspection: AbortController | undefined;
  onBeforeUnmount(() => inspection?.abort());

  async function loadSource<T>(key: string, result: Promise<T>, target: { value: T }) {
    try {
      target.value = await result;
      ready.value.add(key);
    } catch (err) {
      ready.value.delete(key);
      error.value ||= err instanceof Error && err.message ? err.message : t("overview.loadFailed");
    }
  }

  async function loadSources() {
    if (loading.value) return;
    inspection?.abort();
    loading.value = true;
    error.value = "";
    quality.value = "idle";
    await Promise.all([
      loadSource("sync", dataApi.listTasks("state"), dataSyncTasks),
      loadSource("backtests", backtestsApi.listBacktests(), backtests),
      loadSource("trading", tradingApi.listTasks(), tradingTasks),
      loadSource("workers", systemApi.health(), health),
      canReadSystemNotifications.value && loadSource("notifications", systemApi.listNotifications(), notifications),
    ]);
    if (!dataSyncTasks.value.length && ready.value.has("sync")) quality.value = "ready";
    hasLoaded.value = !error.value;
    loading.value = false;
  }

  async function inspectCandles() {
    if (loading.value || !hasLoaded.value || quality.value === "checking" || quality.value === "ready") return;
    const controller = new AbortController();
    inspection = controller;
    quality.value = "checking";
    try {
      const checked = await dataApi.listTasks(undefined, controller.signal);
      if (controller.signal.aborted) return;
      dataSyncTasks.value = checked;
      quality.value = "ready";
    } catch {
      if (!controller.signal.aborted) quality.value = "failed";
    }
  }

  return {
    health, dataSyncTasks, backtests, tradingTasks, notifications, canReadSystemNotifications,
    ready, loading, error, hasLoaded, quality, inspectCandles, loadSources,
  };
}
