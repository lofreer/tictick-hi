import type { SelectOption } from "naive-ui";

export const FIRST_VERSION_MARKET_INTERVALS = ["1m", "5m", "15m", "1h", "4h", "1d"] as const;

export type FirstVersionMarketInterval = (typeof FIRST_VERSION_MARKET_INTERVALS)[number];

export function marketIntervalOptions(intervals: readonly string[] = FIRST_VERSION_MARKET_INTERVALS): SelectOption[] {
  return intervals.map((interval) => ({ label: interval, value: interval }));
}

const secondsPerUnit: Record<string, number> = { m: 60, h: 3600, d: 86400 };

export function marketIntervalSeconds(interval: string) {
  return Number(interval.slice(0, -1)) * secondsPerUnit[interval.slice(-1)];
}
