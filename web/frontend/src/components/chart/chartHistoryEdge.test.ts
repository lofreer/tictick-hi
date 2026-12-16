// 验证回测拖动在松手后更新图表，实时行情仍按原来的边界触发刷新。
import type { IChartApi, LogicalRange } from "lightweight-charts";
import { expect, it, vi } from "vitest";

import { observeHistoryEdge } from "./chartHistoryEdge";

function observe(live: boolean) {
  const host = document.createElement("div");
  let notify!: (range: LogicalRange) => void;
  const scale = {
    getVisibleLogicalRange: () => ({ from: 700, to: 1007 }),
    subscribeVisibleLogicalRangeChange: (fn: typeof notify) => { notify = fn; },
    unsubscribeVisibleLogicalRangeChange: vi.fn(),
  };
  const chart = { timeScale: () => scale } as unknown as IChartApi;
  const earlier = vi.fn();
  const later = vi.fn();
  const edge = observeHistoryEdge(chart, host, earlier, { lastIndex: () => 999, load: later, live });
  const move = (from: number) => notify({ from, to: from + 307 } as LogicalRange);
  return { edge, host, move, earlier, later };
}

it("prefetches from an already visible right edge but keeps the drag origin stable until release", () => {
  const { edge, host, move, earlier, later } = observe(false);
  const sync = vi.fn();
  try {
    move(710);
    expect(later).not.toHaveBeenCalled();
    host.dispatchEvent(new Event("pointerdown"));
    move(720);
    expect(later).toHaveBeenCalledTimes(1);
    edge.syncWhenIdle(sync);
    move(750);
    expect(sync).not.toHaveBeenCalled();
    expect(later).toHaveBeenCalledTimes(1);
    window.dispatchEvent(new Event("pointerup"));
    expect(sync).toHaveBeenCalledTimes(1);
    edge.reset();
    move(5);
    expect(earlier).not.toHaveBeenCalled();
    host.dispatchEvent(new Event("wheel"));
    move(3);
    expect(earlier).toHaveBeenCalledTimes(1);
    edge.syncWhenIdle(sync);
    expect(sync).toHaveBeenCalledTimes(2);
  } finally {
    edge.dispose();
  }
});

it("only refreshes live data when returning to the latest edge", () => {
  const { edge, host, move, later } = observe(true);
  try {
    host.dispatchEvent(new Event("wheel"));
    move(710);
    expect(later).not.toHaveBeenCalled();
    move(670);
    move(695);
    move(700);
    expect(later).toHaveBeenCalledTimes(1);
  } finally {
    edge.dispose();
  }
});
