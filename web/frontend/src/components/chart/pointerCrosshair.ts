import { CrosshairMode, type IChartApi, type MouseEventParams } from "lightweight-charts";

export const pointerCrosshairOptions = {
  mode: CrosshairMode.Normal,
  vertLine: { visible: false },
  horzLine: { visible: false },
};

// The chart library snaps the vertical line to the bar center even in Normal mode.
export function movePointerCrosshair(host: HTMLElement, chart: IChartApi, event: MouseEventParams) {
  if (!event.point || !event.sourceEvent) {
    host.classList.remove("trading-chart__canvas--crosshair");
    return;
  }

  const { left, top } = host.getBoundingClientRect();
  const { clientX, clientY } = event.sourceEvent;
  host.style.setProperty("--crosshair-x", `${clientX - left}px`);
  host.style.setProperty("--crosshair-y", `${clientY - top}px`);
  host.style.setProperty("--crosshair-left", `${clientX - left - event.point.x}px`);
  host.style.setProperty("--crosshair-width", `${chart.timeScale().width()}px`);
  host.style.setProperty("--crosshair-height", `${chart.panes().reduce((height, pane) => height + pane.getHeight(), 0)}px`);
  host.classList.add("trading-chart__canvas--crosshair");
}
