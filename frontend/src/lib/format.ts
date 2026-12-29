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
 * Format foreign currency decimal strings (up to 4 decimals), preserving
 * meaningful precision while ensuring at least 2 decimal places.
 */
export function formatForeign(amount: string | number, currency?: string | null): string {
  const raw = typeof amount === "number" ? amount.toFixed(4) : String(amount ?? "0").trim();
  const match = raw.match(/^([+-])?(\d+)(?:\.(\d+))?$/);
  if (!match) {
    return currency ? `0.00 ${currency}` : "0.00";
  }
  const sign = match[1] === "-" ? "-" : "";
  const intPart = match[2].replace(/^0+(?=\d)/, "");
  let frac = (match[3] ?? "").slice(0, 4).replace(/0+$/, "");
  if (frac.length < 2) {
    frac = frac.padEnd(2, "0");
  }
  const grouped = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  const cur = (currency ?? "").trim().toUpperCase();
  return cur ? `${sign}${grouped}.${frac} ${cur}` : `${sign}${grouped}.${frac}`;
}

/**
 * Parse a decimal string (up to 2 decimal places) into exact integer cents.
 * Returns null if invalid.
 */
export function parseDecimalToCents(raw: string): number | null {
  const cleaned = raw.trim().replace(/,/g, "");
  if (!cleaned) return null;
  const match = cleaned.match(/^([+-])?(\d+)(?:\.(\d{0,2}))?$/);
  if (!match) return null;
  const sign = match[1] === "-" ? -1 : 1;
  const whole = Number(match[2]);
  const frac = Number((match[3] ?? "").padEnd(2, "0"));
  if (!Number.isSafeInteger(whole) || !Number.isSafeInteger(frac)) return null;
  return sign * (whole * 100 + frac);
}

/**
 * Format integer cents back to exact 2-decimal string (e.g. 12345 -> "123.45").
 */
export function formatCentsToDecimal(cents: number): string {
  const sign = cents < 0 ? "-" : "";
  const abs = Math.abs(Math.round(cents));
  const whole = Math.floor(abs / 100);
  const frac = String(abs % 100).padStart(2, "0");
  return `${sign}${whole}.${frac}`;
}

/**
 * Calculate equal-split reimbursement in exact cents:
 * totalCents * (totalPeople - myShares) / totalPeople, rounded half-up.
 */
export function calculateSplitReimbursementCents(
  totalCents: number,
  totalPeople: number,
  myShares: number
): number | null {
  if (
    !Number.isFinite(totalCents) ||
    totalCents < 0 ||
    !Number.isFinite(totalPeople) ||
    totalPeople <= 0 ||
    !Number.isFinite(myShares) ||
    myShares < 0 ||
    myShares > totalPeople
  ) {
    return null;
  }
  const othersShares = totalPeople - myShares;
  return Math.round((totalCents * othersShares) / totalPeople);
}

/**
 * Parse decimal string into finite number for chart geometry / comparisons only.
 */
export function decimalToNumber(value: string | number | null | undefined): number {
  if (typeof value === "number") return Number.isFinite(value) ? value : 0;
  const parsed = Number(String(value ?? "0").trim());
  return Number.isFinite(parsed) ? parsed : 0;
}

export function isNegativeDecimal(value: string | number | null | undefined): boolean {
  return decimalToNumber(value) < 0;
}

/**
 * Compute implied exchange rate string (e.g. "1 USD ≈ ¥7.24") when foreign amount is present.
 */
export function formatImpliedRate(
  amountCny: string | number | null | undefined,
  foreignAmount: string | number | null | undefined,
  foreignCurrency: string | null | undefined
): string | null {
  const cny = decimalToNumber(amountCny);
  const foreign = decimalToNumber(foreignAmount);
  const cur = (foreignCurrency ?? "").trim().toUpperCase();
  if (!cur || cny <= 0 || foreign <= 0) return null;
  const rate = cny / foreign;
  const decimals = rate < 0.5 ? 4 : 2;
  return `1 ${cur} ≈ ¥${rate.toFixed(decimals)}`;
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

function pad2(n: number): string {
  return String(n).padStart(2, "0");
}

function parseDateSafe(input: string | Date | null | undefined): Date | null {
  if (!input) return null;
  const d = input instanceof Date ? input : new Date(input);
  return Number.isNaN(d.getTime()) ? null : d;
}

/** Format timestamp as "MM-DD HH:mm" for compact ledger rows. */
export function formatShortDateTime(iso: string | Date | null | undefined): string {
  const d = parseDateSafe(iso);
  if (!d) return "—";
  return `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

/** Format timestamp as "YYYY-MM-DD HH:mm". */
export function formatFullDateTime(iso: string | Date | null | undefined): string {
  const d = parseDateSafe(iso);
  if (!d) return "—";
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

/** Format timestamp as "YYYY-MM-DD". */
export function formatDateOnly(iso: string | Date | null | undefined): string {
  const d = parseDateSafe(iso);
  if (!d) return "—";
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

/** Format Date or ISO string into `<input type="datetime-local">` value (`YYYY-MM-DDTHH:mm`). */
export function toDateTimeLocalValue(iso?: string | Date | null): string {
  const d = parseDateSafe(iso ?? new Date()) ?? new Date();
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}T${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

/** Convert `<input type="datetime-local">` value to backend accepted `YYYY-MM-DD HH:mm:00`. */
export function fromDateTimeLocalValue(val: string): string {
  const trimmed = val.trim();
  if (!trimmed) return "";
  if (trimmed.includes("T")) {
    const [datePart, timePart] = trimmed.split("T");
    const normTime = timePart.length === 5 ? `${timePart}:00` : timePart;
    return `${datePart} ${normTime}`;
  }
  return trimmed;
}

/** Extract local "YYYY-MM" month grouping key from ISO timestamp. */
export function getMonthGroupKey(iso: string): string {
  const d = parseDateSafe(iso);
  if (!d) return "未知月份";
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}`;
}

/** Format "YYYY-MM" as "YYYY 年 M 月". */
export function formatMonthGroupLabel(key: string): string {
  const match = key.match(/^(\d{4})-(\d{2})$/);
  if (!match) return key;
  return `${match[1]} 年 ${Number(match[2])} 月`;
}

/** Format compact Y-axis ticks for charts (e.g. 12000 -> "1.2万"). */
export function formatCompactCNYAxis(value: number): string {
  const abs = Math.abs(value);
  const sign = value < 0 ? "-" : "";
  if (abs >= 10000) {
    const wan = abs / 10000;
    return `${sign}¥${wan >= 10 ? wan.toFixed(0) : wan.toFixed(1).replace(/\.0$/, "")}万`;
  }
  if (abs >= 1000) {
    const k = abs / 1000;
    return `${sign}¥${k.toFixed(1).replace(/\.0$/, "")}k`;
  }
  return `${sign}¥${Math.round(abs)}`;
}
