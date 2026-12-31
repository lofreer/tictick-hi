// Draw the two prices in the candle pane without changing autoscaling or order markers.
import type { CandlestickData, IChartApi, IPrimitivePaneRenderer, ISeriesApi, Logical } from "lightweight-charts";

type PricePoint = { index: number; price: number; high: boolean };
type Size = { width: number; height: number };
type Readout = { right: number; bottom: number; pricesBottom: number; indicatorsRight: number };

// Axis ticks are rounded. A price at a wick should retain sub-cent differences.
const priceLabel = new Intl.NumberFormat("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 20 });

export function visibleExtremes(
  bars: readonly Pick<CandlestickData, "high" | "low">[],
  range: { from: number; to: number } | null,
  inPane: (index: number) => boolean,
): PricePoint[] {
  if (!range || !bars.length) return [];
  let start = Math.max(0, Math.floor(range.from));
  let end = Math.min(bars.length - 1, Math.ceil(range.to));
  // A fractional edge can include a sliver of the body with its wick off screen.
  while (start <= end && !inPane(start)) start++;
  while (end >= start && !inPane(end)) end--;
  if (start > end) return [];

  let high = start;
  let low = start;
  for (let i = start + 1; i <= end; i++) {
    if (bars[i].high >= bars[high].high) high = i;
    if (bars[i].low <= bars[low].low) low = i;
  }
  const points = [{ index: high, price: bars[high].high, high: true }];
  if (bars[low].low !== bars[high].high) points.push({ index: low, price: bars[low].low, high: false });
  return points;
}

function readoutBounds(root: HTMLElement): Readout | undefined {
  const header = root.querySelector<HTMLElement>(".trading-chart__readout");
  const prices = header?.querySelector<HTMLElement>(".trading-chart__readout-prices");
  if (!header || !prices) return;
  const values = header.querySelectorAll<HTMLElement>(".trading-chart__readout-indicator > :last-child, .trading-chart__readout-toggle");
  return {
    right: header.offsetLeft + header.offsetWidth,
    bottom: header.offsetTop + header.offsetHeight,
    pricesBottom: header.offsetTop + prices.offsetTop + prices.offsetHeight,
    indicatorsRight: header.offsetLeft + Math.max(0, ...Array.from(values, el => el.offsetLeft + el.offsetWidth)),
  };
}

const inset = 5;
const textInset = 10;
const leader = 22;

function drawLabel(
  ctx: CanvasRenderingContext2D, size: Size, point: PricePoint & { x: number; y: number },
  style: CSSStyleDeclaration, header?: Readout,
) {
  const { x, y } = point;
  const text = priceLabel.format(point.price);
  const { width, height } = size;
  const textWidth = Math.min(ctx.measureText(text).width, width - 2 * inset);
  const right = x + leader + textWidth <= width - inset;
  const maxLeft = width - textWidth - inset;
  let left = Math.min(maxLeft, Math.max(inset, right ? x + leader : x - leader - textWidth));
  let center = y + (point.high ? -textInset : textInset);
  if (header && center < header.bottom + textInset && left < header.right) {
    const gap = header.pricesBottom + textInset;
    center = Math.max(center, gap);
    if (left < header.indicatorsRight + inset) {
      const beside = Math.max(x, header.indicatorsRight) + leader;
      if (center <= gap + textInset || beside > maxLeft) center = gap;
      else left = beside;
    }
  }
  center = Math.round(Math.max(textInset, Math.min(height - textInset, center))) + 0.5;

  const end = left + textWidth / 2 > x ? left - 4 : left + textWidth + 4;
  const bend = Math.sign(end - x) * Math.min(9, Math.abs(end - x) / 2);
  ctx.beginPath();
  ctx.moveTo(x, y);
  ctx.lineTo(x + bend, center);
  ctx.lineTo(end, center);
  ctx.lineWidth = 1;
  ctx.strokeStyle = style.getPropertyValue("--tt-text-soft");
  ctx.stroke();
  ctx.lineWidth = 3;
  ctx.strokeStyle = style.getPropertyValue("--tt-chart-bg");
  ctx.strokeText(text, left, center, textWidth);
  ctx.fillText(text, left, center, textWidth);
}

export function attachVisiblePriceLabels(
  chart: IChartApi, series: ISeriesApi<"Candlestick">, root: HTMLElement,
  // History paging may defer setData until pointerup. Use the snapshot drawn by the series.
  candles: () => readonly CandlestickData[],
) {
  const renderer: IPrimitivePaneRenderer = {
    draw(target) {
      target.useMediaCoordinateSpace(({ context: ctx, mediaSize: size }) => {
        if (size.width <= 2 * inset || size.height <= 2 * textInset) return;
        const scale = chart.timeScale();
        const xAt = (index: number) => scale.logicalToCoordinate(index as Logical);
        const points = visibleExtremes(candles(), scale.getVisibleLogicalRange(), index => {
          const x = xAt(index);
          return x !== null && x >= 0 && x < size.width;
        });
        if (!points.length) return;

        const style = getComputedStyle(root);
        const header = readoutBounds(root);
        ctx.font = `600 12px ${style.fontFamily}`;
        ctx.textAlign = "left";
        ctx.textBaseline = "middle";
        ctx.lineJoin = "round";
        ctx.fillStyle = style.getPropertyValue("--tt-text");
        for (const point of points) {
          const x = xAt(point.index);
          const y = series.priceToCoordinate(point.price);
          if (x === null || y === null || y < 0 || y >= size.height) continue;
          drawLabel(ctx, size, { ...point, x, y }, style, header);
        }
      });
    },
  };
  const views = [{ renderer: () => renderer }];
  series.attachPrimitive({ paneViews: () => views });
}
