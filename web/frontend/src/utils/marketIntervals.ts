import type { SelectOption } from "naive-ui";

export const FIRST_VERSION_MARKET_INTERVALS = ["1m", "5m", "15m", "1h", "4h", "1d"] as const;

export const RESEARCH_MARKET_INTERVALS = ["1m", "5m", "15m", "30m", "1h", "4h", "12h", "1d", "1w", "1M"] as const;

export type FirstVersionMarketInterval = (typeof FIRST_VERSION_MARKET_INTERVALS)[number];

export function marketIntervalOptions(intervals: readonly string[] = FIRST_VERSION_MARKET_INTERVALS): SelectOption[] {
  return intervals.map((interval) => ({ label: interval, value: interval }));
}

const secondsPerUnit: Record<string, number> = { m: 60, h: 3600, d: 86400, w: 604800 };

export function marketIntervalSeconds(interval: string) {
  return Number(interval.slice(0, -1)) * secondsPerUnit[interval.slice(-1)];
}

export function nextMarketCandleTime(time: number, interval: string) {
  if (interval === "1M") {
    const open = new Date(time * 1000);
    open.setUTCMonth(open.getUTCMonth() + 1, 1);
    return open.getTime() / 1000;
  }
  return time + marketIntervalSeconds(interval);
}

export function marketSeriesKey({ exchange, symbol, interval }: { exchange: string; symbol: string; interval: string }) {
  return [exchange.toLowerCase(), symbol.toUpperCase(), interval].join(":");
}
