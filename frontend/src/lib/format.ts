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

// NUMERIC(12,2) and NUMERIC(12,4) have the same limit in their smallest
// units. Apply this to individual entries, never to report or trip totals.
export const MAX_ENTRY_UNITS = 999_999_999_999;

/** Only strip commas when they form complete thousands groups. */
export function normalizeDecimal(raw: string): string | null {
  const value = raw.trim();
  if (!/^[+-]?(?:(?:\d+|\d{1,3}(?:,\d{3})+)(?:\.\d*)?|\.\d+)$/.test(value)) return null;
  return value.replaceAll(",", "").replace(/^\+/, "").replace(/\.$/, "")
    .replace(/^(-?)\./, (_, sign) => `${sign}0.`);
}

function parseDecimalUnits(raw: string, scale: 2 | 4): number | null {
  const cleaned = normalizeDecimal(raw);
  if (!cleaned) return null;
  const sign = cleaned.startsWith("-") ? -1 : 1;
  const [whole, fraction = ""] = cleaned.replace(/^[+-]/, "").split(".");
  if (/[1-9]/.test(fraction.slice(scale))) return null;
  const units = Number(whole + fraction.slice(0, scale).padEnd(scale, "0"));
  return Number.isSafeInteger(units) ? sign * units : null;
}

export function parseDecimalToCents(raw: string): number | null {
  return parseDecimalUnits(raw, 2);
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

export function parseDecimalToForeignUnits(raw: string): number | null {
  return parseDecimalUnits(raw, 4);
}

/** Validate the monetary fields shared by the main ledger and travel entries. */
export function entryAmountError(cny: string, foreign = "", fee = "") {
  const cnyCents = parseDecimalToCents(cny);
  if (cnyCents === null || cnyCents <= 0) {
    return { field: "cny" as const, message: "人民币金额须大于 0，最多保留两位小数。" };
  }
  if (cnyCents > MAX_ENTRY_UNITS) {
    return { field: "cny" as const, message: "单笔人民币金额不能超过 9,999,999,999.99 元。" };
  }
  if (fee.trim()) {
    const feeCents = parseDecimalToCents(fee);
    if (feeCents === null || feeCents < 0) {
      return { field: "fee" as const, message: "手续费须为非负数字，最多保留两位小数。" };
    }
    if (feeCents >= cnyCents) {
      return { field: "fee" as const, message: "手续费必须小于总金额。" };
    }
  }
  if (foreign.trim()) {
    const units = parseDecimalToForeignUnits(foreign);
    if (units === null || units <= 0) {
      return { field: "foreign" as const, message: "原币金额须大于 0，最多保留四位小数。" };
    }
    if (units > MAX_ENTRY_UNITS) {
      return { field: "foreign" as const, message: "单笔原币金额不能超过 99,999,999.9999。" };
    }
  }
  return null;
}

const FEE_RATE_SCALE = 1_000_000;

/**
 * Parse a fee rate expressed either as a decimal fraction (e.g. "0.03") or
 * percentage (e.g. "3%", "1.5%") into exact millionths in [0, 999999].
 */
export function parseFeeRateToScaled(raw: string): number | null {
  const trimmed = raw.trim();
  if (!trimmed) return 0;
  const isPct = trimmed.endsWith("%");
  const numPart = isPct ? trimmed.slice(0, -1).trim() : trimmed;
  const cleaned = normalizeDecimal(numPart);
  if (!cleaned || cleaned.startsWith("-")) return null;
  const unsigned = cleaned.replace(/^\+/, "");
  const [whole, fraction = ""] = unsigned.split(".");
  const maxFrac = isPct ? 4 : 6;
  const trimmedFrac = fraction.replace(/0+$/, "");
  if (trimmedFrac.length > maxFrac) return null;
  const padded = trimmedFrac.padEnd(maxFrac, "0");
  const digits = whole + padded;
  const scaled = Number(digits);
  if (!Number.isSafeInteger(scaled) || scaled < 0 || scaled >= FEE_RATE_SCALE) {
    return null;
  }
  return scaled;
}

/** Format a stored decimal fee rate (e.g. "0.030000") as a compact percentage ("3%", "1.5%"). */
export function formatFeeRatePercent(raw: string | null | undefined): string {
  return `${feeRateToPercentInput(raw) || "0"}%`;
}

/** Convert a stored decimal fee rate ("0.030000") to an input string in percent ("3", "1.5"). */
export function feeRateToPercentInput(raw: string | null | undefined): string {
  const scaled = parseFeeRateToScaled(raw ?? "");
  if (!scaled || scaled <= 0) return "";
  const whole = Math.floor(scaled / 10_000);
  const frac = scaled % 10_000;
  if (frac === 0) return String(whole);
  const fracStr = String(frac).padStart(4, "0").replace(/0+$/, "");
  return `${whole}.${fracStr}`;
}

/** Compact badge summary for an account's fee rule (e.g. ">¥200 收 3%" or "手续费 3%"). */
export function formatAccountFeeBadge(account?: {
  feeEnabled?: boolean;
  feeRate?: string;
  feeThresholdCny?: string;
} | null): string | null {
  if (!account?.feeEnabled) return null;
  const scaled = parseFeeRateToScaled(account.feeRate ?? "");
  if (!scaled || scaled <= 0) return null;
  const rateText = formatFeeRatePercent(account.feeRate);
  const thresholdCents = parseDecimalToCents(account.feeThresholdCny ?? "0") ?? 0;
  if (thresholdCents > 0) {
    const thresholdLabel =
      thresholdCents % 100 === 0
        ? `¥${Math.floor(thresholdCents / 100).toLocaleString("en-US")}`
        : formatCNY(formatCentsToDecimal(thresholdCents));
    return `>${thresholdLabel} 收 ${rateText}`;
  }
  return `手续费 ${rateText}`;
}

/**
 * Exact reverse fee split matching backend domain.CalculateAccountFeeCents:
 *   actual = roundHalfUp(total / (1 + rate))
 *   if actual > threshold -> fee = total - actual
 *   else -> fee = 0, actual = total
 */
export function calculateAccountFeeCents(
  totalCents: number,
  config?: { feeEnabled?: boolean; feeRate?: string; feeThresholdCny?: string } | null
): { feeCents: number; actualCents: number } {
  if (!config?.feeEnabled || !Number.isSafeInteger(totalCents) || totalCents <= 0) {
    return { feeCents: 0, actualCents: Math.max(0, Math.trunc(totalCents || 0)) };
  }
  const rateScaled = parseFeeRateToScaled(config.feeRate ?? "");
  if (!rateScaled || rateScaled <= 0) {
    return { feeCents: 0, actualCents: totalCents };
  }
  const thresholdCents = config.feeThresholdCny?.trim()
    ? (parseDecimalToCents(config.feeThresholdCny) ?? -1)
    : 0;
  if (thresholdCents < 0) {
    return { feeCents: 0, actualCents: totalCents };
  }

  const scale = BigInt(FEE_RATE_SCALE);
  const denom = scale + BigInt(rateScaled);
  const actualBig = (2n * BigInt(totalCents) * scale + denom) / (2n * denom);
  const actualCents = Number(actualBig);

  if (actualCents <= thresholdCents || actualCents <= 0) {
    return { feeCents: 0, actualCents: totalCents };
  }
  const feeCents = totalCents - actualCents;
  if (feeCents <= 0) {
    return { feeCents: 0, actualCents: totalCents };
  }
  return { feeCents, actualCents };
}

export function hasPaymentFee(feeCny?: string | null): boolean {
  return (parseDecimalToCents(feeCny ?? "0") ?? 0) > 0;
}

export function grossSpendWithFee(spendCny: string, feeCny: string): string | null {
  const spend = parseDecimalToCents(spendCny);
  const fee = parseDecimalToCents(feeCny);
  if (spend === null || spend <= 0 || fee === null || fee <= 0) return null;
  return formatCentsToDecimal(spend + fee);
}

/** Split a transaction's total CNY and fee CNY into exact principal + fee values. */
export function splitTransactionFee(amountCny: string, feeCny?: string | null): {
  totalCents: number;
  feeCents: number;
  actualCents: number;
  hasFee: boolean;
  actualCny: string;
  feeCny: string;
} | null {
  const totalCents = parseDecimalToCents(amountCny);
  if (totalCents === null || totalCents < 0) return null;
  const feeCents = feeCny?.trim() ? parseDecimalToCents(feeCny) : 0;
  if (feeCents === null || feeCents < 0 || (feeCents > 0 && feeCents >= totalCents)) return null;
  const actualCents = totalCents - feeCents;
  return {
    totalCents,
    feeCents,
    actualCents,
    hasFee: feeCents > 0 && actualCents > 0,
    actualCny: formatCentsToDecimal(actualCents),
    feeCny: formatCentsToDecimal(feeCents)
  };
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
 * Half-shares are the smallest selectable split. Double both sides of the
 * ratio and round once to cents without losing precision in the product.
 */
export function calculateSplitReimbursementCents(
  totalCents: number,
  totalPeople: number,
  myShares: number
): number | null {
  if (
    !Number.isSafeInteger(totalCents) ||
    totalCents < 0 ||
    !Number.isSafeInteger(totalPeople) ||
    totalPeople <= 0 ||
    !Number.isSafeInteger(myShares * 2) ||
    myShares < 0 ||
    myShares > totalPeople
  ) {
    return null;
  }
  const shares = 2n * BigInt(totalPeople);
  const others = shares - BigInt(myShares * 2);
  return Number((BigInt(totalCents) * others + shares / 2n) / shares);
}

export function settlementAmountError(totalCents: number | null, splitCents: number | null): string | null {
  if (totalCents === null) return "旅行总花费超出可结账范围。";
  if (splitCents === null) return "请输入金额，最多保留两位小数。";
  if (splitCents < 0) return "返还金额不能为负数。";
  if (splitCents > totalCents) return `返还金额不能超过总花费 ${formatCNY(formatCentsToDecimal(totalCents))}。`;
  if (splitCents > MAX_ENTRY_UNITS) return "返还金额不能超过 9,999,999,999.99 元。";
  if (totalCents - splitCents > MAX_ENTRY_UNITS) return "入主账金额不能超过 9,999,999,999.99 元。";
  return null;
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
    hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23"
  });
}

// One authenticated ledger per SPA. Configure it before initializing any view or filter.
let formatter = ledgerFormatter();

export function setLedgerTimezone(timeZone?: string): void {
  formatter = ledgerFormatter(timeZone);
}

export function ledgerTimezoneLabel(): string {
  const zone = formatter.resolvedOptions().timeZone;
  return zone === Intl.DateTimeFormat().resolvedOptions().timeZone ? "" : `（${zone}）`;
}

type Timestamp = string | Date | null | undefined;

function ledgerTimestamp(input: Timestamp): string | null {
  if (!input) return null;
  const date = input instanceof Date ? input : new Date(input);
  if (Number.isNaN(date.getTime())) return null;
  const parts = Object.fromEntries(formatter.formatToParts(date).map(({ type, value }) => [type, value]));
  return `${parts.year}-${parts.month}-${parts.day}T${parts.hour}:${parts.minute}:${parts.second}`;
}

function ledgerMinute(input: Timestamp): string | null {
  return ledgerTimestamp(input)?.slice(0, -3) ?? null;
}

export function ledgerToday(now: Date = new Date()) {
  const [year, month, day] = formatDateOnly(now).split("-").map(Number);
  return { year, month, day };
}

export function formatShortDateTime(iso: Timestamp): string {
  return ledgerMinute(iso)?.slice(5).replace("T", " ") ?? "—";
}

export function formatFullDateTime(iso: Timestamp): string {
  return ledgerMinute(iso)?.replace("T", " ") ?? "—";
}

export function formatDateTimeWithSeconds(iso: Timestamp): string {
  return ledgerTimestamp(iso)?.replace("T", " ") ?? "—";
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

export function getMonthGroupKey(iso: Timestamp): string {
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
