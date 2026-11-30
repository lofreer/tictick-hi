import { apiClient } from "@/services/api/client";
import type { BacktestOrder, BacktestTask, CreateBacktestTask, StrategyIntent } from "@/types/app";

type FactPage = { limit: number; offset?: number };
type OrderPage = FactPage & { from?: string; to?: string };

function factQuery(page: OrderPage) {
  const params = new URLSearchParams({ limit: String(page.limit) });
  if (page.offset !== undefined) params.set("offset", String(page.offset));
  if (page.from) params.set("from", page.from);
  if (page.to) params.set("to", page.to);
  return params.toString();
}

export const backtestsApi = {
  listBacktests() {
    return apiClient.get<BacktestTask[]>("/backtests");
  },

  createBacktest(request: CreateBacktestTask) {
    return apiClient.post<BacktestTask>("/backtests", request);
  },

  getBacktest(id: string) {
    return apiClient.get<BacktestTask>(`/backtests/${encodeURIComponent(id)}`);
  },

  startBacktest(id: string) {
    return apiClient.post<BacktestTask>(`/backtests/${encodeURIComponent(id)}/start`);
  },

  deleteBacktest(id: string) {
    return apiClient.delete<void>(`/backtests/${encodeURIComponent(id)}`);
  },

  listOrders(id: string, page?: OrderPage) {
    return page
      ? apiClient.get<BacktestOrder[]>(`/backtests/${encodeURIComponent(id)}/orders?${factQuery(page)}`)
      : apiClient.get<BacktestOrder[]>(`/backtests/${encodeURIComponent(id)}/orders`);
  },

  listIntents(id: string, page?: FactPage) {
    return page
      ? apiClient.get<StrategyIntent[]>(`/backtests/${encodeURIComponent(id)}/intents?${factQuery(page)}`)
      : apiClient.get<StrategyIntent[]>(`/backtests/${encodeURIComponent(id)}/intents`);
  },
};
