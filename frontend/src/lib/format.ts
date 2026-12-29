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

/** Give adjacent monospace totals a common size, including signs and separators. */
export function maxCNYLength(first: string, ...rest: string[]): number {
  return Math.max(...[first, ...rest].map((value) => formatCNY(value).length));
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

/** Only strip commas when they form complete thousands groups. */
export function normalizeDecimal(raw: string): string | null {
  const value = raw.trim();
  if (!/^[+-]?(?:\d+|\d{1,3}(?:,\d{3})+)(?:\.\d*)?$/.test(value)) return null;
  return value.replaceAll(",", "");
}

/**
 * Parse a decimal string (up to 2 decimal places) into exact integer cents.
 * Returns null if invalid.
 */
export function parseDecimalToCents(raw: string): number | null {
  const cleaned = normalizeDecimal(raw);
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
 * Parse a decimal string (up to 4 decimal places) into exact integer ten-thousandths.
 * Returns null if invalid.
 */
export function parseDecimalToForeignUnits(raw: string): number | null {
  const cleaned = normalizeDecimal(raw);
  if (!cleaned) return null;
  const match = cleaned.match(/^([+-])?(\d+)(?:\.(\d{0,4}))?$/);
  if (!match) return null;
  const sign = match[1] === "-" ? -1 : 1;
  const whole = Number(match[2]);
  const frac = Number((match[3] ?? "").padEnd(4, "0"));
  if (!Number.isSafeInteger(whole) || !Number.isSafeInteger(frac)) return null;
  const total = whole * 10000 + frac;
  if (!Number.isSafeInteger(total)) return null;
  return sign * total;
}

/** Validate the two monetary fields shared by the main ledger and travel entries. */
export function entryAmountError(cny: string, foreign = "") {
  if ((parseDecimalToCents(cny) ?? 0) <= 0) {
    return { field: "cny", message: "人民币金额须大于 0，最多保留两位小数。" };
  }
  if (foreign.trim() && (parseDecimalToForeignUnits(foreign) ?? 0) <= 0) {
    return { field: "foreign", message: "原币金额须大于 0，最多保留四位小数。" };
  }
  return null;
}

/**
 * Format integer ten-thousandths back to an exact decimal string (keeping 2..4 decimals).
 */
export function formatForeignUnitsToDecimal(units: number): string {
  const rounded = Math.round(units);
  if (rounded === 0) return "0.00";
  const sign = rounded < 0 ? "-" : "";
  const abs = Math.abs(rounded);
  const whole = Math.floor(abs / 10000);
  let frac = String(abs % 10000).padStart(4, "0").replace(/0+$/, "");
  if (frac.length < 2) {
    frac = frac.padEnd(2, "0");
  }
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
  const parsed = Number(normalizeDecimal(value ?? "0"));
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

function ledgerFormatter(timeZone = "Asia/Shanghai"): Intl.DateTimeFormat {
  return new Intl.DateTimeFormat("en-GB", {
    timeZone, year: "numeric", month: "2-digit", day: "2-digit",
    hour: "2-digit", minute: "2-digit", hourCycle: "h23"
  });
}

function ledgerSecondsFormatter(timeZone = "Asia/Shanghai"): Intl.DateTimeFormat {
  return new Intl.DateTimeFormat("en-GB", {
    timeZone, year: "numeric", month: "2-digit", day: "2-digit",
    hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23"
  });
}

// One authenticated ledger per SPA. Configure it before initializing any view or filter.
let formatter = ledgerFormatter();
let secondsFormatter = ledgerSecondsFormatter();

export function setLedgerTimezone(timeZone?: string): void {
  formatter = ledgerFormatter(timeZone);
  secondsFormatter = ledgerSecondsFormatter(timeZone);
}

export function ledgerTimezoneLabel(): string {
  const zone = formatter.resolvedOptions().timeZone;
  return zone === Intl.DateTimeFormat().resolvedOptions().timeZone ? "" : `（${zone}）`;
}

type Timestamp = string | Date | null | undefined;

function ledgerMinute(input: Timestamp): string | null {
  if (!input) return null;
  const date = input instanceof Date ? input : new Date(input);
  if (Number.isNaN(date.getTime())) return null;
  const parts = Object.fromEntries(formatter.formatToParts(date).map(({ type, value }) => [type, value]));
  return `${parts.year}-${parts.month}-${parts.day}T${parts.hour}:${parts.minute}`;
}

export function ledgerToday(now: Date = new Date()) {
  const [year, month, day] = formatDateOnly(now).split("-").map(Number);
  return { year, month, day };
}

/** Compare calendar days in the ledger timezone, independent of DST. */
export function calculateTrackedDays(startDate: string | null | undefined, now: Date = new Date()): number {
  if (!startDate) return 0;
  const parts = startDate.split("-").map(Number);
  if (parts.length !== 3 || parts.some((n) => !Number.isFinite(n))) return 0;
  const [year, month, day] = parts;
  const startUTC = Date.UTC(year, month - 1, day);
  const today = ledgerToday(now);
  const todayUTC = Date.UTC(today.year, today.month - 1, today.day);
  return Math.max(0, Math.floor((todayUTC - startUTC) / 86_400_000));
}

export function formatShortDateTime(iso: Timestamp): string {
  return ledgerMinute(iso)?.slice(5).replace("T", " ") ?? "—";
}

export function formatFullDateTime(iso: Timestamp): string {
  return ledgerMinute(iso)?.replace("T", " ") ?? "—";
}

export function formatDateTimeWithSeconds(iso: Timestamp): string {
  if (!iso) return "—";
  const date = iso instanceof Date ? iso : new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  const parts = Object.fromEntries(secondsFormatter.formatToParts(date).map(({ type, value }) => [type, value]));
  return `${parts.year}-${parts.month}-${parts.day} ${parts.hour}:${parts.minute}:${parts.second}`;
}

export function formatDateOnly(iso: Timestamp): string {
  return ledgerMinute(iso)?.slice(0, 10) ?? "—";
}

export function toDateTimeLocalValue(iso?: Timestamp): string {
  return ledgerMinute(iso ?? new Date()) ?? "";
}

/** Preserve the exact instant (including seconds and offset) for an untouched minute field.
 * The API interprets new wall times in the configured ledger timezone. */
export function fromDateTimeLocalValue(val: string, original?: string | null): string {
  const trimmed = val.trim();
  if (!trimmed) return "";
  if (original && trimmed === ledgerMinute(original)) return original;
  if (trimmed.includes("T")) {
    const [datePart, timePart] = trimmed.split("T");
    const normTime = timePart.length === 5 ? `${timePart}:00` : timePart;
    return `${datePart} ${normTime}`;
  }
  return trimmed;
}

export function getMonthGroupKey(iso: string): string {
  return ledgerMinute(iso)?.slice(0, 7) ?? "未知月份";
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
  const [unit, suffix] = abs >= 1e8 ? [1e8, "亿"] : abs >= 1e4 ? [1e4, "万"] : [1, ""];
  const amount = Number((abs / unit).toFixed(2));
  return `${sign}¥${amount}${suffix}`;
}
