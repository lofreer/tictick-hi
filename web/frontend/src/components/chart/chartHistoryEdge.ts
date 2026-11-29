import type { IChartApi, LogicalRange } from "lightweight-charts";

export function observeHistoryEdge(chart: IChartApi, host: HTMLElement, load: () => void, right?: { lastIndex: () => number; load: () => void }) {
  const scale = chart.timeScale();
  let lastInteraction = -Infinity;
  let previousRange = scale.getVisibleLogicalRange();
  function recordInteraction(event: Event) {
    if (event.type !== "pointermove" || (event as PointerEvent).buttons) lastInteraction = performance.now();
  }
  function handleRange(range: LogicalRange | null) {
    const previous = previousRange;
    previousRange = range;
    if (!range || !previous || performance.now() - lastInteraction > 500) return;

    if (range.from < previous.from && range.from <= 12) load();
    if (right) {
      const edge = right.lastIndex() - 1;
      if (previous.to < edge && range.to >= edge) right.load();
    }
  }

  const events = ["pointerdown", "pointermove", "wheel"];
  for (const event of events) host.addEventListener(event, recordInteraction, { capture: true, passive: true });
  scale.subscribeVisibleLogicalRangeChange(handleRange);

  return {
    reset() { lastInteraction = -Infinity; },
    dispose() {
      scale.unsubscribeVisibleLogicalRangeChange(handleRange);
      for (const event of events) host.removeEventListener(event, recordInteraction, true);
    },
  };
}
