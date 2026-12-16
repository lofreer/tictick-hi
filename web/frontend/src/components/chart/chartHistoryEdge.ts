import type { IChartApi, LogicalRange } from "lightweight-charts";

type RightEdge = { lastIndex: () => number; load: () => void; live: boolean };
const preloadBars = 12;

export function observeHistoryEdge(chart: IChartApi, host: HTMLElement, load: () => void, right?: RightEdge) {
  const scale = chart.timeScale();
  let lastInteraction = -Infinity;
  let previousRange = scale.getVisibleLogicalRange();
  let dragging = false;
  let pendingSync: (() => void) | undefined;
  function recordInteraction(event: Event) {
    if (event.type === "pointerdown" && right && !right.live) dragging = true;
    if (event.type !== "pointermove" || (event as PointerEvent).buttons) lastInteraction = performance.now();
  }
  function finishDrag() {
    dragging = false;
    const sync = pendingSync;
    pendingSync = undefined;
    sync?.();
  }
  function handleRange(range: LogicalRange | null) {
    const previous = previousRange;
    previousRange = range;
    if (!range || !previous || pendingSync || performance.now() - lastInteraction > 500) return;

    if (range.from < previous.from && range.from <= preloadBars) load();
    if (right) {
      const edge = right.lastIndex() - (right.live ? 1 : preloadBars);
      // A historical page opens with the right edge already visible.
      if (range.to >= edge && (right.live ? previous.to < edge : range.to > previous.to)) right.load();
    }
  }

  const events = ["pointerdown", "pointermove", "wheel"];
  const endEvents = right && !right.live ? ["pointerup", "pointercancel", "blur"] : [];
  for (const event of events) host.addEventListener(event, recordInteraction, { capture: true, passive: true });
  for (const event of endEvents) window.addEventListener(event, finishDrag, true);
  scale.subscribeVisibleLogicalRangeChange(handleRange);

  return {
    syncWhenIdle(sync: () => void) {
      // Lightweight Charts measures a drag relative to the last bar at pointerdown.
      // Replacing that bar mid-drag shifts the next move by an entire page.
      if (dragging) pendingSync ??= sync;
      else sync();
    },
    get syncPending() { return Boolean(pendingSync); },
    reset() { lastInteraction = -Infinity; },
    dispose() {
      scale.unsubscribeVisibleLogicalRangeChange(handleRange);
      for (const event of events) host.removeEventListener(event, recordInteraction, true);
      for (const event of endEvents) window.removeEventListener(event, finishDrag, true);
    },
  };
}
