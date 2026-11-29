/**
 * 原版高低点指标，移植自 tictickbot 的 useHL.ts（0824b8e）。
 *
 * 用连续已收盘 K 线的收盘价计算 MA100。收盘价高于 MA100 的 103% 为上行区，
 * 低于 97% 为下行区，其余为中性区。上行区追踪最高价，下行区追踪最低价，
 * 离开对应区间时才确认极值，标记画在极值所在的 K 线上。
 *
 * 中性区累计 80 根后补标一个与上次方向相反的极值，无此前方向时先标低点。
 * 同向候选只保留更极端的点，反向候选与上一点的价差至少为 0.5% 才保留。
 * 遇到缺口或未收盘 K 线时重置并重新预热，未确认的波段极值不标记。
 */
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
