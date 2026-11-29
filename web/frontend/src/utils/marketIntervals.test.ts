import { describe, expect, it } from "vitest";

import { FIRST_VERSION_MARKET_INTERVALS, marketIntervalOptions, nextMarketCandleTime } from "@/utils/marketIntervals";

describe("market intervals", () => {
  it("defines the first-version K-line interval surface", () => {
    expect(FIRST_VERSION_MARKET_INTERVALS).toEqual(["1m", "5m", "15m", "1h", "4h", "1d"]);
  });

  it("advances across actual UTC months and seven-day weeks", () => {
    const february = Date.UTC(2024, 1, 1) / 1000;
    const monday = Date.UTC(2024, 1, 26) / 1000;
    expect(nextMarketCandleTime(february, "1M")).toBe(Date.UTC(2024, 2, 1) / 1000);
    expect(nextMarketCandleTime(monday, "1w")).toBe(Date.UTC(2024, 2, 4) / 1000);
  });

  it("maps market intervals to select options", () => {
    expect(marketIntervalOptions(["1m", "1h"])).toEqual([
      { label: "1m", value: "1m" },
      { label: "1h", value: "1h" },
    ]);
  });
});
