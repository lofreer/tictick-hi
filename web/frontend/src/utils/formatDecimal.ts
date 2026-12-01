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
