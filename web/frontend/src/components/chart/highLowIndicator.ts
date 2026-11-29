import type { ChartCandle, ChartMarker } from "@/types/app";
import { calculateIndicator, type IndicatorPoint } from "./researchIndicators";

const averagePeriod = 100;
const deviation = 0.03;
const neutralLimit = 80;
const minimumSwing = 0.005;

type Point = { time: number; price: number; high: boolean };

function extreme(previous: Point | undefined, candle: ChartCandle, high: boolean): Point {
  const price = high ? candle.high : candle.low;
  if (previous && (high ? previous.price >= price : previous.price <= price)) return previous;
  return { time: candle.time, price, high };
}

// Port of tictickbot's chart indicator in useHL.ts (0824b8e).
export function calculateHighLow(candles: readonly ChartCandle[], interval: string) {
  const average = calculateIndicator(candles, interval, averagePeriod, "ma");
  const line: IndicatorPoint[] = [];
  const markers: ChartMarker[] = [];
  let swings: Point[] = [];
  let state = 0;
  let lastDirection = 0;
  let running: Point | undefined;
  let neutralHigh: Point | undefined;
  let neutralLow: Point | undefined;
  let neutralCount = 0;

  function resetNeutral() {
    neutralHigh = neutralLow = undefined;
    neutralCount = 0;
  }

  function emit(point: Point | undefined) {
    if (!point) return;
    const last = swings.at(-1);
    if (!last || (point.high !== last.high && Math.abs(point.price - last.price) / last.price >= minimumSwing)) {
      swings.push(point);
    } else if (point.high === last.high && (point.high ? point.price > last.price : point.price < last.price)) {
      swings[swings.length - 1] = point;
    }
  }

  function flush() {
    for (const point of swings) {
      markers.push({
        time: point.time,
        position: point.high ? "aboveBar" : "belowBar",
        shape: point.high ? "arrowDown" : "arrowUp",
        color: point.high ? "#f6465d" : "#0ecb81",
        text: point.high ? "▼" : "▲",
        size: 2,
      });
    }
    swings = [];
  }

  average.forEach(({ time, value }, index) => {
    if (value === undefined || average[index - 1]?.value === undefined) {
      flush();
      state = lastDirection = 0;
      running = undefined;
      resetNeutral();
      line.push({ time });
      return;
    }

    line.push({ time, value });
    const candle = candles[index];
    const direction = candle.close > value * (1 + deviation) ? 1 : candle.close < value * (1 - deviation) ? -1 : 0;
    if (direction !== state) {
      if (state) {
        emit(running);
        lastDirection = state;
      }
      state = direction;
      running = state ? extreme(undefined, candle, state > 0) : undefined;
      resetNeutral();
      return;
    }
    if (state) {
      running = extreme(running, candle, state > 0);
      return;
    }

    neutralHigh = extreme(neutralHigh, candle, true);
    neutralLow = extreme(neutralLow, candle, false);
    if (++neutralCount >= neutralLimit) {
      emit(lastDirection < 0 ? neutralHigh : neutralLow);
      lastDirection = lastDirection < 0 ? 1 : -1;
      resetNeutral();
    }
  });
  flush();
  return { line, markers };
}
