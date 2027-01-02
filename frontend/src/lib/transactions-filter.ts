import { daysInMonth } from "@/lib/entry";
import { formatMonthGroupLabel, getMonthGroupKey, ledgerToday } from "@/lib/format";
import type { Transaction, TransactionDrilldown, TransactionFilterParams, TransactionSourceType } from "@/lib/types";

type TimeMode = "ym" | "range" | "all";
export type SourceFilter = TransactionSourceType | "all";

export const SOURCE_LABELS: Record<SourceFilter, string> = {
  all: "全部来源",
  recurring: "自动记账",
  normal: "普通流水",
  trip_settlement: "旅行结账"
};

export const PAGE_SIZE = 50;

export interface TransactionFilterState {
  timeMode: TimeMode;
  filterYear: string;
  filterMonth: string;
  startDate: string;
  endDate: string;
  filterDirection: string;
  filterCategoryId: string;
  filterAccountId: string;
  filterCurrency: string;
  filterSource: SourceFilter;
  q: string;
  page: number;
}

export interface MonthGroup {
  key: string;
  label: string;
  items: Transaction[];
}

export function parseSourceFilter(value: string | null): SourceFilter {
  return value && Object.hasOwn(SOURCE_LABELS, value) ? (value as SourceFilter) : "all";
}

export function defaultTransactionFilterState(today = ledgerToday()): TransactionFilterState {
  return {
    timeMode: "ym",
    filterYear: String(today.year),
    filterMonth: String(today.month),
    startDate: "",
    endDate: "",
    filterDirection: "all",
    filterCategoryId: "all",
    filterAccountId: "all",
    filterCurrency: "all",
    filterSource: "all",
    q: "",
    page: 1
  };
}

export function transactionRangeLabel(startDate: string, endDate: string, { compact = false } = {}): string {
  if (!startDate && !endDate) return "全部时间";
  if (startDate === endDate) return startDate;
  if (!startDate) return `截至 ${endDate}`;
  if (!endDate) return `${startDate} 起`;
  const sameYear = startDate.slice(0, 4) === endDate.slice(0, 4);
  return `${startDate} 至 ${compact && sameYear ? endDate.slice(5) : endDate}`;
}

export function selectTransactionRange(
  filters: TransactionFilterState, startDate: string, endDate: string
): TransactionFilterState {
  return {
    ...filters,
    timeMode: startDate || endDate ? "range" : "all",
    startDate,
    endDate,
    page: 1
  };
}

export function invalidTransactionRange({ timeMode, startDate, endDate }: Pick<TransactionFilterState, "timeMode" | "startDate" | "endDate">) {
  return timeMode === "range" && Boolean(startDate && endDate && startDate > endDate);
}

export function transactionFilterYears(availableYears: number[], selected: string, today = ledgerToday()): number[] {
  const years = new Set([today.year, ...availableYears]);
  const year = Number(selected);
  if (Number.isInteger(year) && year >= 1970) years.add(year);
  return [...years].sort((a, b) => b - a);
}

export function selectTransactionPeriod(
  filters: TransactionFilterState, year: number, month?: number
): TransactionFilterState {
  return {
    ...filters,
    timeMode: "ym",
    filterYear: String(year),
    filterMonth: month ? String(month) : "all",
    startDate: "",
    endDate: "",
    page: 1
  };
}

export function transactionDrilldownFilters(
  filter: TransactionDrilldown,
  today = ledgerToday()
): TransactionFilterState {
  const defaults = defaultTransactionFilterState(today);
  return {
    ...defaults,
    timeMode: filter.date ? "range" : filter.year ? "ym" : "all",
    filterYear: filter.year ? String(filter.year) : defaults.filterYear,
    filterMonth: filter.month ? String(filter.month) : filter.year ? "all" : defaults.filterMonth,
    startDate: filter.date ?? "",
    endDate: filter.date ?? "",
    filterDirection: filter.direction ?? "all",
    filterCategoryId: filter.categoryId ? String(filter.categoryId) : "all",
    filterAccountId: filter.accountId ? String(filter.accountId) : "all",
    filterSource: filter.sourceType ?? "all"
  };
}

function positiveInteger(raw: string | null, min = 1, max = Number.MAX_SAFE_INTEGER) {
  if (!raw || !/^\d+$/.test(raw)) return null;
  const value = Number(raw);
  return Number.isSafeInteger(value) && value >= min && value <= max ? String(value) : null;
}

function calendarDate(raw: string | null) {
  if (!raw || !/^\d{4}-\d{2}-\d{2}$/.test(raw)) return "";
  const [year, month, day] = raw.split("-").map(Number);
  return month >= 1 && month <= 12 && day >= 1 && day <= daysInMonth(year, month) ? raw : "";
}

export function readTransactionFiltersFromSearch(
  search: string,
  today = ledgerToday()
): TransactionFilterState {
  const p = new URLSearchParams(search);
  const defaults = defaultTransactionFilterState(today);
  const rawMode = p.get("mode");
  const timeMode: TimeMode =
    rawMode === "range" || rawMode === "all" || rawMode === "ym" ? rawMode : "ym";
  // A year without a month is an explicit full-year filter.
  const year = positiveInteger(p.get("year"), 1970, 2100);
  const month = p.get("month");
  const filterYear = p.get("year") === "all" ? "all" : year ?? defaults.filterYear;
  const filterMonth = filterYear === "all" || month === "all" || (!month && year)
    ? "all"
    : positiveInteger(month, 1, 12) ?? defaults.filterMonth;
  const startDate = calendarDate(p.get("start"));
  const endDate = calendarDate(p.get("end"));
  const rawDir = p.get("dir");
  const filterDirection = rawDir === "expense" || rawDir === "income" ? rawDir : "all";
  const filterCategoryId = positiveInteger(p.get("cat")) ?? "all";
  const filterAccountId = positiveInteger(p.get("acc")) ?? "all";
  const rawCur = (p.get("cur") || "all").trim();
  const filterCurrency =
    rawCur === "" || rawCur.toLowerCase() === "all"
      ? "all"
      : rawCur.toLowerCase() === "foreign"
        ? "foreign"
        : rawCur.toUpperCase();
  const q = p.get("q")?.trim() ?? "";
  const page = Number(positiveInteger(p.get("page")) ?? 1);
  return {
    timeMode,
    filterYear,
    filterMonth,
    startDate,
    endDate,
    filterDirection,
    filterCategoryId,
    filterAccountId,
    filterCurrency,
    filterSource: parseSourceFilter(p.get("sourceType")),
    q,
    page
  };
}

export function serializeTransactionFiltersToSearch(state: TransactionFilterState): string {
  const params = new URLSearchParams();
  params.set("view", "transactions");
  if (state.timeMode !== "ym") params.set("mode", state.timeMode);
  if (state.timeMode === "ym") {
    params.set("year", state.filterYear);
    if (state.filterMonth !== "all") params.set("month", state.filterMonth);
  } else if (state.timeMode === "range") {
    if (state.startDate) params.set("start", state.startDate);
    if (state.endDate) params.set("end", state.endDate);
  }
  if (state.filterDirection !== "all") params.set("dir", state.filterDirection);
  if (state.filterCategoryId !== "all") params.set("cat", state.filterCategoryId);
  if (state.filterAccountId !== "all") params.set("acc", state.filterAccountId);
  if (state.filterCurrency !== "all") params.set("cur", state.filterCurrency);
  if (state.filterSource !== "all") params.set("sourceType", state.filterSource);
  if (state.q) params.set("q", state.q);
  if (state.page > 1) params.set("page", String(state.page));
  return `?${params.toString()}`;
}

export function buildTransactionFilterParams(
  state: TransactionFilterState,
  pageSize = PAGE_SIZE
): TransactionFilterParams {
  const params: TransactionFilterParams = {
    page: state.page,
    pageSize
  };
  if (state.timeMode === "ym") {
    if (state.filterYear !== "all") {
      params.year = Number(state.filterYear);
      if (state.filterMonth !== "all") {
        params.month = Number(state.filterMonth);
      }
    }
  } else if (state.timeMode === "range") {
    if (state.startDate) params.startDate = state.startDate;
    if (state.endDate) params.endDate = state.endDate;
  }
  if (state.filterDirection === "expense" || state.filterDirection === "income") {
    params.direction = state.filterDirection;
  }
  if (state.filterCategoryId !== "all") {
    params.categoryId = Number(state.filterCategoryId);
  }
  if (state.filterAccountId !== "all") {
    params.accountId = Number(state.filterAccountId);
  }
  if (state.filterCurrency !== "all") {
    params.currency = state.filterCurrency;
  }
  if (state.filterSource !== "all") {
    params.sourceType = state.filterSource;
  }
  if (state.q) {
    params.q = state.q;
  }
  return params;
}

export function groupTransactionsByMonth(items: Transaction[]): MonthGroup[] {
  const groups = new Map<string, MonthGroup>();
  for (const item of items) {
    const key = getMonthGroupKey(item.occurredAt);
    let group = groups.get(key);
    if (!group) {
      group = { key, label: formatMonthGroupLabel(key), items: [] };
      groups.set(key, group);
    }
    group.items.push(item);
  }
  return [...groups.values()];
}
