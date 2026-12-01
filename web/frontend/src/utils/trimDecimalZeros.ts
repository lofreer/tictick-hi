// Keep the original decimal precision without converting through a JS number.
export function trimDecimalZeros(value: string): string {
  return value.replace(/^(\-?\d+\.\d*?[1-9])0+$/, "$1").replace(/^(\-?\d+)\.0+$/, "$1");
}
