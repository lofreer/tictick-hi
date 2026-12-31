<template>
  <div ref="rootRef" class="trading-chart">
    <div ref="containerRef" class="trading-chart__canvas" />
    <CandleReadout v-if="readout" :readout="readout" :indicators="indicatorReadout" :format-price="formatChartPrice" />
    <ChartPaneReadouts v-if="readout" :root="rootRef" :panes="paneReadouts" :readout="readout"
      :indicators="indicatorReadout" :macd="indicators?.macd" :format-price="formatChartPrice" />
    <div v-if="data.length === 0" class="trading-chart__empty">
      <EmptyState :title="emptyTitle" />
    </div>
  </div>
</template>

<script setup lang="ts">
import {
  CandlestickSeries,
  createChart,
  createSeriesMarkers,
  HistogramSeries,
  type MouseEventParams,
  TickMarkType,
  type CandlestickData,
  type HistogramData,
  type IChartApi,
  type ISeriesApi,
  type ISeriesMarkersPluginApi,
  type SeriesMarker,
  type Time,
} from "lightweight-charts";
import { onBeforeUnmount, onMounted, ref, shallowRef, watch } from "vue";
import EmptyState from "@/components/common/EmptyState.vue";
import CandleReadout from "./CandleReadout.vue";
import ChartPaneReadouts from "./ChartPaneReadouts.vue";
import type { ChartPaneTargets } from "./chartPaneReadouts";
import { useThemeStore } from "@/stores/theme";
import { appColors, chartAxisFontSize, chartMobileAxisFontSize, chartRightPriceScaleWidth, chartTheme } from "@/theme/tokens";
import type { ChartCandle, ChartMarker } from "@/types/app";
import { currentDevicePixelRatio, devicePixelRatioChanged, hasDistortedChartCanvasGeometry } from "./chartCanvasGeometry";
import { configureIndicatorScale, createChartIndicators } from "./chartIndicatorSeries";
import type { ResearchIndicators } from "./researchIndicators";
import { chartCandleForTime, chartReadoutFromCandle, formatChartPrice, formatChartVolume, type ChartReadout } from "./chartReadout";
import { movePointerCrosshair, pointerCrosshairOptions } from "./pointerCrosshair";
import { observeHistoryEdge } from "./chartHistoryEdge";
import { attachVisiblePriceLabels } from "./visiblePriceLabels";
import { liveChartRange } from "./liveChartRange";
import { positiveFloor, readClientHeight, readClientWidth, readPixelSize } from "./chartSizing";
import "./TradingViewChart.css";

const props = defineProps<{
  data: ChartCandle[];
  emptyTitle: string;
  markers?: ChartMarker[];
  indicators?: ResearchIndicators;
  live?: boolean;
  historyPaging?: boolean;
  latestPaging?: boolean;
  fillViewport?: boolean;
}>();

const emit = defineEmits<{ "load-earlier": []; "load-later": [] }>();
defineExpose({
  visibleEndMs() {
    const end = chart?.timeScale().getVisibleLogicalRange()?.to;
    if (end === undefined || !props.data.length) return;
    return props.data[Math.min(props.data.length - 1, Math.max(0, Math.floor(end)))].time * 1000;
  },
});
let historyEdge: ReturnType<typeof observeHistoryEdge> | undefined;
const themeStore = useThemeStore();
const rootRef = ref<HTMLDivElement | null>(null);
const containerRef = ref<HTMLDivElement | null>(null);
const readout = ref<ChartReadout | null>(null);
const paneReadouts = shallowRef<ChartPaneTargets>({});
let hoveredCandleTime: Time | undefined;
let chart: IChartApi | null = null;
let indicatorSeries: ReturnType<typeof createChartIndicators> | null = null;
const indicatorReadout = ref<ReturnType<ReturnType<typeof createChartIndicators>["at"]>>([]);
let series: ISeriesApi<"Candlestick"> | null = null;
let candleData: CandlestickData[] = [];
let volumeSeries: ISeriesApi<"Histogram"> | null = null;
let markerPlugin: ISeriesMarkersPluginApi<Time> | null = null;
let resizeObserver: ResizeObserver | null = null;
let observedResizeHost: HTMLElement | null = null;
let resizeFrame = 0;
let lastSize = { width: 0, height: 0 };
let lastDevicePixelRatio = 1;
const fallbackSize = { width: 1, height: 640 };
const minRenderHeight = 360;
const maxRenderHeight = 860;
const maxInitialVisibleBars = 320;
const minInitialVisibleBars = 80;
const targetInitialBarSpacingPixels = 4;
const minTimeAxisEdgePaddingBars = 1;
const minTimeAxisEdgePaddingPixels = 24;
const maxTimeAxisEdgePaddingPixels = 48;
const timeAxisLabelInsetBars = 0;
const timeAxisEdgePaddingRatio = 0.025;
const volumePaneIndex = 1;
const volumeUpColor = "rgba(14, 203, 129, 0.6)";
const volumeDownColor = "rgba(246, 70, 93, 0.6)";
onMounted(() => {
  if (!rootRef.value || !containerRef.value) return;

  const initialSize = readHostSize() ?? { ...fallbackSize };
  lastSize = { width: initialSize.width, height: initialSize.height };
  lastDevicePixelRatio = currentDevicePixelRatio();
  chart = createChart(containerRef.value, {
    ...responsiveChartOptions(),
    autoSize: false,
    width: initialSize.width,
    height: initialSize.height,
  });
  series = chart.addSeries(CandlestickSeries, {
    upColor: appColors.success,
    downColor: appColors.danger,
    borderVisible: false,
    wickUpColor: appColors.success,
    wickDownColor: appColors.danger,
    priceFormat: {
      type: "custom",
      formatter: formatChartPrice,
      minMove: 0.00000001,
    },
  });
  volumeSeries = chart.addSeries(HistogramSeries, {
    priceFormat: { type: "custom", formatter: formatChartVolume, minMove: 0.0001 },
    priceLineVisible: false,
    lastValueVisible: false,
    color: volumeUpColor,
    base: 0,
  }, volumePaneIndex);
  volumeSeries.getPane?.().setStretchFactor(0.48);
  configurePriceScales();
  indicatorSeries = createChartIndicators(chart);
  markerPlugin = createSeriesMarkers(series, []);
  attachVisiblePriceLabels(chart, series, rootRef.value, () => candleData);

  observedResizeHost = readResizeHost();
  if (observedResizeHost) {
    resizeObserver = new ResizeObserver(handleObservedResize);
    resizeObserver.observe(observedResizeHost);
  }
  chart.subscribeCrosshairMove(handleCrosshairMove);
  window.addEventListener("resize", handleWindowResize);

  syncData();
  if (props.historyPaging) {
    historyEdge = observeHistoryEdge(chart, rootRef.value, () => emit("load-earlier"), props.latestPaging ? {
      live: Boolean(props.live),
      lastIndex: () => props.data.length - 1,
      load: () => emit("load-later"),
    } : undefined);
  }
  scheduleResize();
});
onBeforeUnmount(() => {
  if (resizeFrame > 0) {
    window.cancelAnimationFrame(resizeFrame);
    resizeFrame = 0;
  }
  resizeObserver?.disconnect();
  resizeObserver = null;
  observedResizeHost = null;
  window.removeEventListener("resize", handleWindowResize);
  chart?.unsubscribeCrosshairMove(handleCrosshairMove);
  historyEdge?.dispose();
  chart?.remove();
  chart = null;
  indicatorSeries = null;
  series = null;
  volumeSeries = null;
  markerPlugin = null;
});
watch(() => props.data, (_, previous) => {
  if (historyEdge) historyEdge.syncWhenIdle(() => syncData(previous));
  else syncData(previous);
}, { deep: true });
watch(() => props.indicators, syncIndicators, { deep: true });
watch(() => props.markers, () => {
  if (!historyEdge?.syncPending) syncMarkers();
}, { deep: true });

watch(
  () => themeStore.mode,
  (mode) => {
    chart?.applyOptions(responsiveChartOptions(mode));
    configurePriceScales();
  },
);
function syncData(previous?: ChartCandle[]) {
  historyEdge?.reset();
  const timeScale = chart?.timeScale();
  const range = (props.live || props.historyPaging) && previous?.length ? timeScale?.getVisibleLogicalRange() : null;
  candleData = props.data.map(({ time, open, high, low, close }) => ({
    time: time as Time, open, high, low, close,
  }));
  const volumeData: HistogramData[] = props.data.map((item) => ({
    time: item.time as Time,
    value: item.volume,
    color: item.close >= item.open ? volumeUpColor : volumeDownColor,
  }));

  series?.setData(candleData);
  volumeSeries?.setData(volumeData);
  syncIndicators();
  const updated = range && previous ? liveChartRange(range, previous, props.data, Boolean(props.live)) : null;
  if (updated) timeScale?.setVisibleLogicalRange(updated);
  else fitChartContent(candleData.length);
}
function syncIndicators() {
  indicatorSeries?.sync(props.data, props.indicators);
  syncMarkers();
  scheduleResize();
  updateReadout(chartCandleForTime(props.data, hoveredCandleTime) ?? props.data.at(-1));
}
function handleCrosshairMove(param: MouseEventParams<Time>) {
  if (containerRef.value && chart) movePointerCrosshair(containerRef.value, chart, param);
  hoveredCandleTime = param.time;
  updateReadout(chartCandleForTime(props.data, hoveredCandleTime) ?? props.data.at(-1));
}
function updateReadout(candle?: ChartCandle) {
  readout.value = chartReadoutFromCandle(candle);
  indicatorReadout.value = indicatorSeries?.at(candle?.time) ?? [];
}
function configurePriceScales() {
  indicatorSeries?.configureScales();
  chart?.priceScale("right").applyOptions({
    scaleMargins: {
      top: lastSize.width <= 480 ? 0.22 : 0.08,
      bottom: 0.08,
    },
  });
  configureIndicatorScale(chart?.priceScale("right", volumePaneIndex));
}

function syncMarkers() {
  const markerData: SeriesMarker<Time>[] = (props.markers ?? []).concat(indicatorSeries?.markers() ?? []).map((marker) => ({
    ...marker,
    time: marker.time as Time,
  }));
  markerPlugin?.setMarkers(markerData.sort((left, right) => Number(left.time) - Number(right.time)));
}

function fitChartContent(dataLength: number) {
  const timeScale = chart?.timeScale();
  if (!timeScale) return;
  timeScale.fitContent();
  if (dataLength === 0) return;
  const visibleBars = initialVisibleBars(dataLength);
  const edgePadding = timeAxisEdgePaddingBars(visibleBars);
  const totalPadding = edgePadding + timeAxisLabelInsetBars;
  const left = dataLength > visibleBars ? dataLength - visibleBars - totalPadding : -totalPadding;
  timeScale.setVisibleLogicalRange({
    from: left,
    to: dataLength - 1 + totalPadding,
  });
}

function initialVisibleBars(dataLength: number) {
  if (dataLength <= minInitialVisibleBars) return dataLength;
  const barsForWidth = Math.floor(chartPlotWidth() / targetInitialBarSpacingPixels);
  return Math.min(dataLength, Math.max(minInitialVisibleBars, Math.min(maxInitialVisibleBars, barsForWidth)));
}

function timeAxisEdgePaddingBars(visibleBars: number) {
  const plotWidth = chartPlotWidth();
  const paddingPixels = Math.min(
    maxTimeAxisEdgePaddingPixels,
    Math.max(minTimeAxisEdgePaddingPixels, plotWidth * timeAxisEdgePaddingRatio),
  );
  return Math.max(minTimeAxisEdgePaddingBars, Math.ceil((paddingPixels / plotWidth) * visibleBars));
}

function chartPlotWidth() {
  return Math.max(1, lastSize.width - rightPriceScaleMinimumWidth());
}

function responsiveChartOptions(mode = themeStore.mode) {
  const theme = chartTheme(mode);
  return {
    ...theme,
    handleScroll: { vertTouchDrag: false },
    crosshair: pointerCrosshairOptions,
    layout: {
      ...theme.layout,
      fontSize: chartFontSize(),
    },
    rightPriceScale: {
      ...theme.rightPriceScale,
      alignLabels: true,
      entireTextOnly: true,
      ticksVisible: false,
      ensureEdgeTickMarksVisible: false,
      minimumWidth: rightPriceScaleMinimumWidth(),
    },
    timeScale: {
      ...theme.timeScale,
      barSpacing: 5,
      minBarSpacing: 0.75,
      rightOffsetPixels: 0,
      secondsVisible: false,
      tickMarkMaxCharacterLength: 8,
      tickMarkFormatter: formatChartTickMark,
    },
  };
}

function chartFontSize() {
  if (lastSize.width <= 480) return chartMobileAxisFontSize;
  return chartAxisFontSize;
}

function rightPriceScaleMinimumWidth() {
  if (lastSize.width <= 480) return chartRightPriceScaleWidth.mobile;
  if (lastSize.width <= 980) return chartRightPriceScaleWidth.narrowDesktop;
  return chartRightPriceScaleWidth.desktop;
}

function formatChartTickMark(time: Time, tickMarkType: TickMarkType) {
  const date = chartTimeToDate(time);
  if (!date) return null;
  if (tickMarkType === TickMarkType.Year) return `${date.getUTCFullYear().toString().slice(2)}`;
  if (tickMarkType === TickMarkType.Month) return `${date.getUTCFullYear().toString().slice(2)}-${pad2(date.getUTCMonth() + 1)}`;
  if (tickMarkType === TickMarkType.DayOfMonth) return `${pad2(date.getUTCMonth() + 1)}-${pad2(date.getUTCDate())}`;
  return `${pad2(date.getUTCHours())}:${pad2(date.getUTCMinutes())}`;
}

function chartTimeToDate(time: Time) {
  if (typeof time === "number") return new Date(time * 1000);
  if (typeof time === "string") {
    const parsed = new Date(time);
    return Number.isNaN(parsed.getTime()) ? null : parsed;
  }
  return new Date(Date.UTC(time.year, time.month - 1, time.day));
}

function pad2(value: number) {
  return value.toString().padStart(2, "0");
}

function handleObservedResize(entries: ResizeObserverEntry[]) {
  const host = observedResizeHost;
  const hostEntry = entries.find((entry) => entry.target === host);
  if (!host || !hostEntry) return;

  scheduleResize();
}

function handleWindowResize() {
  scheduleResize();
}

function scheduleResize() {
  if (resizeFrame > 0) return;
  resizeFrame = window.requestAnimationFrame(resizeChart);
}

function resizeChart() {
  resizeFrame = 0;
  if (!chart) return;

  // Pane elements are created by the chart on its next render frame.
  paneReadouts.value = { volume: volumeSeries?.getPane?.().getHTMLElement(), ...indicatorSeries?.readoutPanes() };

  const nextMeasurement = readHostSize();
  if (!nextMeasurement) return;

  const sizeChanged = nextMeasurement.width !== lastSize.width || nextMeasurement.height !== lastSize.height;
  const dprChanged = devicePixelRatioChanged(lastDevicePixelRatio);
  if (!sizeChanged && !dprChanged) {
    if (hasDistortedChartCanvasGeometry(containerRef.value)) {
      forceChartRepaint();
    }
    return;
  }
  if (!sizeChanged) {
    lastDevicePixelRatio = currentDevicePixelRatio();
    forceChartRepaint();
    return;
  }

  lastDevicePixelRatio = currentDevicePixelRatio();
  lastSize = { width: nextMeasurement.width, height: nextMeasurement.height };
  const range = props.latestPaging && !props.live ? chart.timeScale().getVisibleLogicalRange() : null;
  chart.applyOptions(responsiveChartOptions());
  chart.resize(nextMeasurement.width, nextMeasurement.height);
  configurePriceScales();
  if (range) chart.timeScale().setVisibleLogicalRange(range);
  else fitChartContent(props.data.length);
}

function forceChartRepaint() {
  if (!chart || lastSize.width <= 0 || lastSize.height <= 0) return;
  const nudgedHeight = lastSize.height > minRenderHeight ? lastSize.height - 1 : lastSize.height + 1;
  chart.applyOptions(responsiveChartOptions());
  chart.resize(lastSize.width, nudgedHeight, true);
  chart.resize(lastSize.width, lastSize.height, true);
  configurePriceScales();
  fitChartContent(props.data.length);
}

function readHostSize(): { width: number; height: number } | null {
  const host = readResizeHost();
  if (!host) return null;

  const bounds = host.getBoundingClientRect();
  const measuredWidth = readHostWidth(host, bounds);
  const measuredHeight = props.fillViewport ? readClientHeight(host) ?? bounds.height : readHostHeight(host, bounds);
  const width = measuredWidth === null ? null : positiveFloor(measuredWidth);
  const height = measuredHeight === null ? null : positiveFloor(measuredHeight);
  if (width === null && height === null) return { ...fallbackSize };
  const renderWidth = positiveFloor(width === null ? fallbackSize.width : width);
  const renderHeight = positiveFloor(height === null ? fallbackSize.height : height);
  if (renderWidth === null || renderHeight === null) return null;

  return normalizeRenderSize(renderWidth, renderHeight);
}

function readHostWidth(element: HTMLElement, bounds = element.getBoundingClientRect()) {
  return readClientWidth(element) ?? readPixelSize(element, "width") ?? positiveFloor(bounds.width);
}

function readHostHeight(element: HTMLElement, bounds = element.getBoundingClientRect()) {
  const declaredHeight = readPixelSize(element, "height");
  const declaredMaxHeight = readPixelSize(element, "maxHeight");
  if (declaredHeight !== null && declaredMaxHeight !== null) {
    return Math.min(declaredHeight, declaredMaxHeight);
  }
  return declaredHeight ?? declaredMaxHeight ?? readClientHeight(element) ?? positiveFloor(bounds.height);
}

function readResizeHost() {
  const root = rootRef.value;
  if (!root) return null;
  const fixedChartSlot = root.closest<HTMLElement>('[data-chart-viewport="fixed"]');
  if (fixedChartSlot && fixedChartSlot !== root) return fixedChartSlot;
  const parent = root.parentElement;
  if (!parent) return root;
  if (parent.hasAttribute("data-v-app") && parent.parentElement) return parent.parentElement;
  return parent;
}

function normalizeRenderSize(width: number, height: number) {
  return {
    width,
    height: props.fillViewport ? height : Math.min(maxRenderHeight, Math.max(minRenderHeight, height)),
  };
}
</script>
