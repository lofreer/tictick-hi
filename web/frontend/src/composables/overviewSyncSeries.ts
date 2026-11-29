import type { DataSyncTask } from "@/types/app";
import { marketSeriesKey } from "@/utils/marketIntervals";

export function summarizeSyncSeries(tasks: DataSyncTask[]) {
  const total = new Set<string>();
  const running = new Set<string>();
  const failed = new Set<string>();
  const invalid = new Set<string>();
  const realtime = new Set<string>();
  const gap = new Set<string>();

  for (const task of tasks) {
    const key = marketSeriesKey(task);
    total.add(key);
    if (task.status === "running") running.add(key);
    if (task.status === "failed") failed.add(key);
    if (task.dataHealth === "invalid") invalid.add(key);
    if (task.realtimeEnabled) realtime.add(key);
    if (task.dataHealth === "gap") gap.add(key);
  }

  return { total: total.size, running: running.size, failed: failed.size, invalid: invalid.size, realtime: realtime.size, gap: gap.size };
}
