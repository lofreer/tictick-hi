// 验证回测和研究图表的指标独立配置，切换周期时保留各自的参数。
import { expect, it } from "vitest";
import { ref } from "vue";

import { useChartIndicators } from "./useChartIndicators";

it("keeps settings across chart periods without sharing them between research and backtests", () => {
  const interval = ref("1m");
  const live = ref(true);
  const research = useChartIndicators(ref("1h"), live);
  const backtest = useChartIndicators(interval);
  expect(backtest.indicators.value).toMatchObject({
    interval: "1m", previewLast: false, ma20: 20, ma60: 60, ma120: 120, ma200: 200,
    highLow: false, macd: { fast: 12, slow: 26, signal: 9 }, rsi: null,
  });
  backtest.settings.movingAverages[0].period = 9;
  backtest.settings.movingAverages[1].enabled = false;
  backtest.settings.rsi = true;
  backtest.settings.rsiPeriod = 18;
  backtest.settings.macd = false;
  backtest.settings.highLow = true;
  interval.value = "1w";
  expect(backtest.indicators.value).toMatchObject({
    interval: "1w", previewLast: false, ma20: 9, ma60: null, rsi: 18, macd: null, highLow: true,
  });
  expect(research.indicators.value).toMatchObject({
    interval: "1h", previewLast: true, ma20: 20, ma60: 60, rsi: null, highLow: false,
  });
  live.value = false;
  expect(research.indicators.value.previewLast).toBe(false);
});
