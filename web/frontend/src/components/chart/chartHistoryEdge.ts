import type { IChartApi, LogicalRange } from "lightweight-charts";

export function observeHistoryEdge(chart: IChartApi, host: HTMLElement, load: () => void) {
  const scale = chart.timeScale();
  let lastInteraction = -Infinity;
  let previousFrom = scale.getVisibleLogicalRange()?.from;
  function recordInteraction(event: Event) {
    if (event.type !== "pointermove" || (event as PointerEvent).buttons) lastInteraction = performance.now();
  }
  function handleRange(range: LogicalRange | null) {
    const from = range?.from;
    const movedLeft = from !== undefined && previousFrom !== undefined && from < previousFrom;
    previousFrom = from;
    if (movedLeft && from <= 12 && performance.now() - lastInteraction <= 500) load();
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
