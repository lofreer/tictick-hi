import { HistogramSeries, LineSeries, LineStyle, type IChartApi, type ISeriesApi, type Time } from "lightweight-charts";

import type { ChartCandle, ChartMarker } from "@/types/app";
import { calculateDetailedSwings } from "./detailedSwings";
import { calculateHighLow } from "./highLowIndicator";
import { calculateIndicator, calculateMACD, movingAveragePresets, type IndicatorPoint, type ResearchIndicators } from "./researchIndicators";

const macdColor = "#6366f1";
const signalColor = "#d99117";

const definitions = [
  ...movingAveragePresets.map(({ key, color }) => ({ key, color, kind: "ma", name: "MA", pane: 0 } as const)),
  { key: "rsi", kind: "rsi", name: "RSI", color: "#a855f7", pane: 1 },
] as const;

type IndicatorKey = (typeof definitions)[number]["key"];

export function createChartIndicators(chart: IChartApi) {
  const seriesByKey = new Map<IndicatorKey, ISeriesApi<"Line">>();
  let highLowLine: ISeriesApi<"Line"> | undefined;
  let highLowMarkers: ChartMarker[] = [];
  const swingConfirmations = new Map<number, number>();
  let macdSeries: {
    macd: ISeriesApi<"Line">;
    signal: ISeriesApi<"Line">;
    histogram: ISeriesApi<"Histogram">;
  } | undefined;
  const readouts = new Map<string, { label: string; color: string; values: Map<number, number> }>();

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
        const paneIndex = pane === 0 ? 0 : chart.panes().length;
        series = chart.addSeries(LineSeries, {
          color, lineWidth: 1, priceLineVisible: false, lastValueVisible: false,
          ...(pane === 1 ? { autoscaleInfoProvider: () => ({ priceRange: { minValue: 0, maxValue: 100 } }) } : {}),
        }, paneIndex);
        seriesByKey.set(key, series);
        if (pane === 1) {
          series.getPane().setStretchFactor(0.26);
          for (const price of [30, 70]) {
            series.createPriceLine({ price, color: "#787f8b", lineWidth: 1, lineStyle: LineStyle.Dashed, axisLabelVisible: false });
          }
        }
      }

      setLine(key, label, color, series, calculateIndicator(candles, options.interval, period, kind));
    }
    syncMACD(candles, options);
    swingConfirmations.clear();
    if (options?.highLow) {
      const highLow = calculateHighLow(candles, options.interval);
      highLowLine ??= chart.addSeries(LineSeries, { color: "#f0b90b", lineWidth: 1, priceLineVisible: false, lastValueVisible: false });
      highLowLine.setData(highLow.line.map(({ time, value }) => value === undefined ? { time: time as Time } : { time: time as Time, value }));
      highLowMarkers = options.highLow === "major" ? highLow.markers : calculateDetailedSwings(candles, options.interval)
        .map(({ confirmedAt, ...marker }) => {
          swingConfirmations.set(marker.time, confirmedAt);
          return marker;
        });
    } else if (highLowLine) {
      chart.removeSeries(highLowLine);
      highLowLine = undefined;
      highLowMarkers = [];
    }
  }

  function syncMACD(candles: ChartCandle[], options?: ResearchIndicators) {
    if (!options?.macd) {
      if (macdSeries) {
        for (const series of Object.values(macdSeries)) chart.removeSeries(series);
        macdSeries = undefined;
      }
      readouts.delete("macd");
      readouts.delete("macdSignal");
      return;
    }

    if (!macdSeries) {
      const paneIndex = chart.panes().length;
      const lineOptions = { lineWidth: 1, priceLineVisible: false, lastValueVisible: false } as const;
      macdSeries = {
        histogram: chart.addSeries(HistogramSeries, { priceLineVisible: false, lastValueVisible: false }, paneIndex),
        macd: chart.addSeries(LineSeries, { ...lineOptions, color: macdColor }, paneIndex),
        signal: chart.addSeries(LineSeries, { ...lineOptions, color: signalColor }, paneIndex),
      };
      macdSeries.macd.getPane().setStretchFactor(0.3);
    }

    const points = calculateMACD(candles, options.interval, options.macd);
    setLine("macd", "MACD", macdColor, macdSeries.macd, points.map(({ time, macd }) => ({ time, value: macd })));
    setLine("macdSignal", "Signal", signalColor, macdSeries.signal, points.map(({ time, signal }) => ({ time, value: signal })));
    macdSeries.histogram.setData(points.map(({ time, histogram }) => histogram === undefined
      ? { time: time as Time }
      : { time: time as Time, value: histogram, color: histogram >= 0 ? "#0ecb81" : "#f6465d" }));
  }

  function setLine(key: string, label: string, color: string, series: ISeriesApi<"Line">, points: IndicatorPoint[]) {
    const values = new Map<number, number>();
    series.setData(points.map(({ time, value }) => {
      if (value === undefined) return { time: time as Time };
      values.set(time, value);
      return { time: time as Time, value };
    }));
    readouts.set(key, { label, color, values });
  }

  function at(time?: number) {
    return Array.from(readouts.entries(), ([key, { label, color, values }]) => ({
      key, label, color, value: time === undefined ? undefined : values.get(time),
    }));
  }

  return { sync, at, markers: () => highLowMarkers, confirmation: (time: number) => swingConfirmations.get(time) };
}
