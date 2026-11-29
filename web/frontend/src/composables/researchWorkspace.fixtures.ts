import type { DataSyncTask } from "@/types/app";

export function dataSyncTask(overrides: Partial<DataSyncTask>): DataSyncTask {
  return {
    id: "dst_1",
    exchange: "binance",
    symbol: "BTCUSDT",
    interval: "1m",
    realtimeEnabled: false,
    syncEnabled: false,
    status: "succeeded",
    marketStatus: "active",
    dataHealth: "gap",
    gapSummary: {
      count: 1,
      firstGap: {
        from: "2026-06-27T03:02:00Z",
        to: "2026-06-27T03:03:00Z",
        missingCandles: 1,
      },
    },
    attemptCount: 0,
    createdAt: "2026-06-28T00:00:00Z",
    updatedAt: "2026-06-28T00:00:00Z",
    ...overrides,
  };
}
