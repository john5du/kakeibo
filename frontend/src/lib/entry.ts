import { normalizeDecimal, parseDecimalToCents } from "@/lib/format";
import type { Account, Category, Direction, RecurringRule, Transaction, TripExpense } from "@/lib/types";

const FOREIGN_CURRENCIES = ["USD", "HKD"];
export const CURRENCY_OPTIONS = ["CNY", ...FOREIGN_CURRENCIES];

export function currencyOptions(...extra: (string | null | undefined)[]): string[] {
  const currencies = new Set(CURRENCY_OPTIONS);
  for (const code of extra) {
    const currency = code?.trim().toUpperCase();
    if (currency) currencies.add(currency);
  }
  return [...currencies];
}

export function foreignCurrencies(accounts: Account[], ...extra: (string | null | undefined)[]): string[] {
  const currencies = new Set(FOREIGN_CURRENCIES);
  for (const code of [...accounts.map((account) => account.defaultCurrency), ...extra]) {
    const currency = code?.trim().toUpperCase();
    if (currency && currency !== "CNY") currencies.add(currency);
  }
  return [...currencies];
}

// Retain disabled choices when editing their historical entries.
export function entryOptions<T extends Account | Category>(items: T[], currentId?: number | null): T[] {
  return items.filter((item) => item.isActive || item.id === currentId)
    .sort((a, b) => a.sortOrder - b.sortOrder);
}

export function preferredForeignCurrency(account?: Account) {
  const currency = account?.defaultCurrency.toUpperCase();
  return currency && currency !== "CNY" ? currency : undefined;
}

export function entryDraft(
  entry?: Transaction | RecurringRule | TripExpense | null,
  firstCategory?: Category,
  firstAccount?: Account
) {
  // An edited entry may intentionally have no foreign amount on a foreign account.
  const defaultCurrency = entry ? undefined : preferredForeignCurrency(firstAccount);
  const existingFeeCents = entry?.feeCny ? (parseDecimalToCents(entry.feeCny) ?? 0) : 0;
  return {
    categoryId: String(entry?.categoryId ?? firstCategory?.id ?? ""),
    accountId: String((entry ? entry.accountId : firstAccount?.id) ?? ""),
    amountCny: entry?.amountCny ?? "",
    feeEnabled: existingFeeCents > 0,
    feeCny: existingFeeCents > 0 ? (entry?.feeCny ?? "") : "",
    feeAuto: !entry,
    note: entry?.note ?? "",
    showForeign: entry ? Boolean(entry.foreignAmount && entry.foreignCurrency) : Boolean(defaultCurrency),
    foreignAmount: entry?.foreignAmount ?? "",
    foreignCurrency: entry?.foreignCurrency ?? defaultCurrency ?? "USD"
  };
}

export type EntryDraft = ReturnType<typeof entryDraft>;

// Preserve malformed input for validation instead of silently turning it
// into zero, while sending accepted forms like "1,234." as plain decimals.
function entryDecimal(raw: string) {
  return normalizeDecimal(raw) ?? raw.trim();
}

export function entryPayload(draft: EntryDraft, direction: Direction = "expense") {
  const foreignAmount = draft.showForeign ? entryDecimal(draft.foreignAmount) : "";
  const feeCny = direction === "expense" && draft.feeEnabled && draft.feeCny.trim()
    ? entryDecimal(draft.feeCny)
    : "0.00";
  return {
    categoryId: Number(draft.categoryId),
    amountCny: entryDecimal(draft.amountCny),
    feeCny,
    accountId: Number(draft.accountId),
    note: draft.note.trim(),
    foreignAmount,
    foreignCurrency: foreignAmount ? draft.foreignCurrency.trim().toUpperCase() : ""
  };
}

export function clampDayOfMonth(day: number): number {
  if (!Number.isFinite(day)) return 1;
  return Math.min(31, Math.max(1, Math.trunc(day)));
}

export function parseTimeOfDay(value: string): { hour: number; minute: number } {
  const match = value.trim().match(/^(\d{1,2}):(\d{1,2})$/);
  if (!match) return { hour: 9, minute: 0 };
  const hour = Number(match[1]);
  const minute = Number(match[2]);
  if (hour < 0 || hour > 23 || minute < 0 || minute > 59) {
    return { hour: 9, minute: 0 };
  }
  return { hour, minute };
}

export function formatTimeOfDay(hour: number, minute: number): string {
  const safeHour = Math.min(23, Math.max(0, Math.trunc(Number.isFinite(hour) ? hour : 9)));
  const safeMinute = Math.min(59, Math.max(0, Math.trunc(Number.isFinite(minute) ? minute : 0)));
  return `${String(safeHour).padStart(2, "0")}:${String(safeMinute).padStart(2, "0")}`;
}

export interface DateTimeLocalParts {
  year: number;
  month: number;
  day: number;
  hour: number;
  minute: number;
}

export function daysInMonth(year: number, month: number): number {
  return new Date(Date.UTC(year, month, 0)).getUTCDate();
}

/** Monday-first offset (0 = Mon .. 6 = Sun) for the 1st day of the given month. */
export function firstWeekdayOfMonth(year: number, month: number): number {
  return (new Date(Date.UTC(year, month - 1, 1)).getUTCDay() + 6) % 7;
}

export function shiftCalendarDate(year: number, month: number, day: number, deltaDays: number) {
  const date = new Date(Date.UTC(year, month - 1, day + deltaDays));
  return {
    year: date.getUTCFullYear(),
    month: date.getUTCMonth() + 1,
    day: date.getUTCDate()
  };
}

export function shiftCalendarMonth(year: number, month: number, deltaMonths: number) {
  const total = year * 12 + (month - 1) + deltaMonths;
  return {
    year: Math.floor(total / 12),
    month: (((total % 12) + 12) % 12) + 1
  };
}

export function parseDateTimeLocal(value: string): DateTimeLocalParts | null {
  const match = value.trim().match(/^(\d{4})-(\d{2})-(\d{2})[T ](\d{2}):(\d{2})/);
  if (!match) return null;
  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  const hour = Number(match[4]);
  const minute = Number(match[5]);
  if (month < 1 || month > 12 || hour < 0 || hour > 23 || minute < 0 || minute > 59) return null;
  const maxDay = daysInMonth(year, month);
  if (day < 1 || day > maxDay) return null;
  return { year, month, day, hour, minute };
}

export function formatDateTimeLocal(parts: DateTimeLocalParts): string {
  const year = Math.min(2100, Math.max(1970, Math.trunc(parts.year)));
  const month = Math.min(12, Math.max(1, Math.trunc(parts.month)));
  const day = Math.min(daysInMonth(year, month), Math.max(1, Math.trunc(parts.day)));
  const time = formatTimeOfDay(parts.hour, parts.minute);
  return `${String(year).padStart(4, "0")}-${String(month).padStart(2, "0")}-${String(day).padStart(2, "0")}T${time}`;
}


