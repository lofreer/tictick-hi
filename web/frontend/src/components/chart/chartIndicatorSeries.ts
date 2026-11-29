import { LineSeries, LineStyle, type IChartApi, type ISeriesApi, type Time } from "lightweight-charts";

import type { ChartCandle } from "@/types/app";
import { calculateIndicator, movingAveragePresets, type ResearchIndicators } from "./researchIndicators";

const definitions = [
  ...movingAveragePresets.map(({ key, color }) => ({ key, color, kind: "ma", name: "MA", pane: 0 } as const)),
  { key: "fastEMA", kind: "ema", name: "EMA", color: "#6366f1", pane: 0 },
  { key: "slowEMA", kind: "ema", name: "EMA", color: "#d99117", pane: 0 },
  { key: "rsi", kind: "rsi", name: "RSI", color: "#a855f7", pane: 1 },
] as const;

type IndicatorKey = (typeof definitions)[number]["key"];

export function createChartIndicators(chart: IChartApi) {
  const seriesByKey = new Map<IndicatorKey, ISeriesApi<"Line">>();
  const readouts = new Map<IndicatorKey, { label: string; color: string; values: Map<number, number> }>();

  function sync(candles: ChartCandle[], options?: ResearchIndicators) {
    for (const { key, kind, name, color, pane } of definitions) {
      const period = options?.[key];
      let series = seriesByKey.get(key);
      if (period == null || !options) {
        if (series) chart.removeSeries(series);
        seriesByKey.delete(key);
        readouts.delete(key);
        continue;
      }

      const label = `${name} ${period}`;
      if (!series) {
        series = chart.addSeries(LineSeries, {
          color, lineWidth: 1, priceLineVisible: false, lastValueVisible: false,
          ...(pane === 1 ? { autoscaleInfoProvider: () => ({ priceRange: { minValue: 0, maxValue: 100 } }) } : {}),
        }, pane);
        seriesByKey.set(key, series);
        if (pane === 1) {
          chart.panes()[pane]?.setStretchFactor(0.26);
          for (const price of [30, 70]) {
            series.createPriceLine({ price, color: "#787f8b", lineWidth: 1, lineStyle: LineStyle.Dashed, axisLabelVisible: false });
          }
        }
      }

      const points = calculateIndicator(candles, options.interval, period, kind);
      const values = new Map<number, number>();
      series.setData(points.map(({ time, value }) => {
        if (value === undefined) return { time: time as Time };
        values.set(time, value);
        return { time: time as Time, value };
      }));
      readouts.set(key, { label, color, values });
    }
  }

  function at(time?: number) {
    return Array.from(readouts.entries(), ([key, { label, color, values }]) => ({
      key, label, color, value: time === undefined ? undefined : values.get(time),
    }));
  }

  return { sync, at };
}
