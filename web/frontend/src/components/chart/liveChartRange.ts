import type { LogicalRange } from "lightweight-charts";

import type { ChartCandle } from "@/types/app";

export function liveChartRange(
  range: LogicalRange,
  previous: readonly ChartCandle[],
  next: readonly ChartCandle[],
  followLatest = true,
) {
  if (!previous.length || !next.length) return null;
  const following = followLatest && range.to >= previous.length - 2;
  const index = Math.max(0, Math.min(previous.length - 1, Math.ceil(range.from)));
  const anchor = previous[index].time;
  const nextIndex = following ? next.length - 1 : next.findIndex((bar) => bar.time >= anchor);
  if (nextIndex < 0) return null;
  const shift = nextIndex - (following ? previous.length - 1 : index);
  const from = followLatest && !following ? Math.max(0, range.from + shift) : range.from + shift;
  return { from, to: from + range.to - range.from };
}
