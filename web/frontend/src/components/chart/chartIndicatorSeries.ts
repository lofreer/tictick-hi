import { HistogramSeries, LineSeries, LineStyle, type IChartApi, type IPriceScaleApi, type ISeriesApi, type Time } from "lightweight-charts";

import type { ChartCandle, ChartMarker } from "@/types/app";
import { formatChartPrice } from "./chartReadout";
import { calculateHighLow } from "./highLowIndicator";
import { calculateIndicator, calculateMACD, movingAveragePresets, type IndicatorPoint, type ResearchIndicators } from "./researchIndicators";

const macdColor = "#6366f1";
const signalColor = "#d99117";
const priceFormat = { type: "custom", formatter: formatChartPrice, minMove: 0.01 } as const;

const definitions = [
  ...movingAveragePresets.map(({ key, color }) => ({ key, color, kind: "ma", name: "MA", pane: 0 } as const)),
  { key: "rsi", kind: "rsi", name: "RSI", color: "#a855f7", pane: 1 },
] as const;

type IndicatorKey = (typeof definitions)[number]["key"];

export function configureIndicatorScale(scale?: IPriceScaleApi) {
  scale?.applyOptions({
    visible: true,
    ticksVisible: true,
    tickMarkDensity: 1.3,
    // Use the regular linear tick sequence without inserting off-step edge labels.
    ensureEdgeTickMarksVisible: false,
    scaleMargins: { top: 0.1, bottom: 0.1 },
  });
}

export function createChartIndicators(chart: IChartApi) {
  const seriesByKey = new Map<IndicatorKey, ISeriesApi<"Line">>();
  let highLowLine: ISeriesApi<"Line"> | undefined;
  let highLowMarkers: ChartMarker[] = [];
  let macdSeries: {
    macd: ISeriesApi<"Line">;
    signal: ISeriesApi<"Line">;
    histogram: ISeriesApi<"Histogram">;
  } | undefined;
  let histogramValues = new Map<number, number>();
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
          color, lineWidth: 1, priceLineVisible: false, lastValueVisible: false, priceFormat,
          ...(pane === 1 ? { autoscaleInfoProvider: () => ({ priceRange: { minValue: 0, maxValue: 100 } }) } : {}),
        }, paneIndex);
        seriesByKey.set(key, series);
        if (pane === 1) {
          series.getPane().setStretchFactor(0.46);
          configureIndicatorScale(series.priceScale());
          for (const price of [30, 70]) {
            series.createPriceLine({ price, color: "#787f8b", lineWidth: 1, lineStyle: LineStyle.Dashed, axisLabelVisible: false });
          }
        }
      }

      setLine(key, label, color, series, calculateIndicator(candles, options.interval, period, kind, options.previewLast));
    }
    syncMACD(candles, options);
    if (options?.highLow) {
      const highLow = calculateHighLow(candles, options.interval);
      highLowLine ??= chart.addSeries(LineSeries, { color: "#f0b90b", lineWidth: 1, priceLineVisible: false, lastValueVisible: false });
      highLowLine.setData(highLow.line.map(({ time, value }) => value === undefined ? { time: time as Time } : { time: time as Time, value }));
      highLowMarkers = highLow.markers;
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
      histogramValues.clear();
      return;
    }

    if (!macdSeries) {
      const paneIndex = chart.panes().length;
      const lineOptions = { lineWidth: 1, priceLineVisible: false, lastValueVisible: false, priceFormat } as const;
      macdSeries = {
        histogram: chart.addSeries(HistogramSeries, { priceLineVisible: false, lastValueVisible: false, priceFormat }, paneIndex),
        macd: chart.addSeries(LineSeries, { ...lineOptions, color: macdColor }, paneIndex),
        signal: chart.addSeries(LineSeries, { ...lineOptions, color: signalColor }, paneIndex),
      };
      macdSeries.macd.getPane().setStretchFactor(0.52);
      configureIndicatorScale(macdSeries.macd.priceScale());
    }

    const points = calculateMACD(candles, options.interval, options.macd, options.previewLast);
    setLine("macd", "MACD", macdColor, macdSeries.macd, points.map(({ time, macd }) => ({ time, value: macd })));
    setLine("macdSignal", "Signal", signalColor, macdSeries.signal, points.map(({ time, signal }) => ({ time, value: signal })));
    histogramValues = new Map(points.flatMap(({ time, histogram }) => histogram === undefined ? [] : [[time, histogram]]));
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
    const values = Array.from(readouts.entries(), ([key, { label, color, values }]) => ({
      key, label, color, value: time === undefined ? undefined : values.get(time),
    }));
    if (macdSeries) {
      const histogram = time === undefined ? undefined : histogramValues.get(time);
      values.push({ key: "macdHistogram", label: "Hist", color: (histogram ?? 0) >= 0 ? "#0ecb81" : "#f6465d", value: histogram });
    }
    return values;
  }

  function readoutPanes() {
    return {
      macd: macdSeries?.macd.getPane().getHTMLElement(),
      rsi: seriesByKey.get("rsi")?.getPane().getHTMLElement(),
    };
  }

  function configureScales() {
    configureIndicatorScale(seriesByKey.get("rsi")?.priceScale());
    configureIndicatorScale(macdSeries?.macd.priceScale());
  }

  return { sync, at, readoutPanes, configureScales, markers: () => highLowMarkers };
}
