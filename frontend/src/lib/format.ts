/**
 * Format an exact decimal string (or number) as CNY with thousand separators
 * and 2 decimal places, without floating-point precision loss for string inputs.
 */
export function formatCNY(value: string | number, options: { symbol?: boolean; signed?: boolean } = {}): string {
  const { symbol = true, signed = false } = options;
  const raw = typeof value === "number" ? value.toFixed(2) : String(value ?? "0").trim();
  const match = raw.match(/^([+-])?(\d+)(?:\.(\d+))?$/);
  if (!match) {
    return symbol ? "¥0.00" : "0.00";
  }

  const sign = match[1] === "-" ? "-" : signed ? "+" : "";
  const intPart = match[2].replace(/^0+(?=\d)/, "");
  const fracRaw = (match[3] ?? "").slice(0, 2).padEnd(2, "0");
  const grouped = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  const prefix = symbol ? "¥" : "";
  return `${sign}${prefix}${grouped}.${fracRaw}`;
}

/**
 * Compute elapsed ledger tracking days between trackingStartDate (YYYY-MM-DD)
 * and reference date (defaults to today in local timezone).
 */
export function calculateTrackedDays(startDate: string, now: Date = new Date()): number {
  const parts = startDate.split("-").map((part) => Number(part));
  if (parts.length !== 3 || parts.some((n) => !Number.isFinite(n))) {
    return 0;
  }
  const [year, month, day] = parts;
  const startUTC = Date.UTC(year, month - 1, day);
  const todayUTC = Date.UTC(now.getFullYear(), now.getMonth(), now.getDate());
  const diffDays = Math.floor((todayUTC - startUTC) / 86_400_000);
  return Math.max(0, diffDays);
}
