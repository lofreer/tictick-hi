export function formatAmount(value: string): string {
  const parts = /^(-?)(\d+)(?:\.(\d+))?$/.exec(value);
  if (!parts) return value;

  const [, sign, whole, fraction = ""] = parts;
  const digits = fraction.padEnd(2, "0");
  // Round the decimal string exactly, including values beyond JS number precision.
  const cents = BigInt(whole + digits.slice(0, 2)) + (digits[2] >= "5" ? 1n : 0n);
  const rounded = cents.toString().padStart(3, "0");
  return `${cents === 0n ? "" : sign}${rounded.slice(0, -2)}.${rounded.slice(-2)}`;
}

export function formatQuantity(value: string): string {
  const parts = /^(-?\d+)(?:\.(\d+))?$/.exec(value);
  if (!parts) return value;

  const [, whole, fraction = ""] = parts;
  return `${whole}.${fraction.replace(/0+$/, "").padEnd(2, "0")}`;
}

export function groupedAmount(value: unknown): string {
  const decimal = String(value);
  if (!/^-?\d+(?:\.\d+)?$/.test(decimal)) return "—";
  const [whole, cents] = formatAmount(decimal).split(".");
  return `${whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",")}.${cents}`;
}

// Subtract at the precision of the inputs, rounding only the resulting amount.
export function netProfit(finalEquity: unknown, initialBalance: string): string {
  const inputs = [String(finalEquity), initialBalance];
  if (!inputs.every(value => /^-?\d+(?:\.\d+)?$/.test(value))) return "—";
  const parts = inputs.map(value => value.split("."));
  const scale = Math.max(2, ...parts.map(([, fraction]) => fraction?.length ?? 0));
  const [end, start] = parts.map(([whole, fraction = ""]) => BigInt(whole + fraction.padEnd(scale, "0")));
  const difference = end - start;
  const digits = difference.toString().replace("-", "").padStart(scale + 1, "0");
  return groupedAmount(`${difference < 0n ? "-" : ""}${digits.slice(0, -scale)}.${digits.slice(-scale)}`);
}
