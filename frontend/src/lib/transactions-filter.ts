import {
  formatCentsToDecimal,
  formatForeignUnitsToDecimal,
  formatMonthGroupLabel,
  getMonthGroupKey,
  ledgerToday,
  parseDecimalToCents,
  parseDecimalToForeignUnits
} from "@/lib/format";
import type {
  CurrencySummary,
  Transaction,
  TransactionFilterParams,
  TransactionSourceType
} from "@/lib/types";

export type TimeMode = "ym" | "range" | "all";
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
  incomeCny: string;
  expenseCny: string;
  balanceCny: string;
  foreignSummaries: CurrencySummary[];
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
  const year = p.get("year");
  const filterYear = year || defaults.filterYear;
  const filterMonth = p.get("month") || (year ? "all" : defaults.filterMonth);
  const startDate = p.get("start") || "";
  const endDate = p.get("end") || "";
  const rawDir = p.get("dir");
  const filterDirection = rawDir === "expense" || rawDir === "income" ? rawDir : "all";
  const filterCategoryId = p.get("cat") || "all";
  const filterAccountId = p.get("acc") || "all";
  const rawCur = (p.get("cur") || "all").trim();
  const filterCurrency =
    rawCur === "" || rawCur.toLowerCase() === "all"
      ? "all"
      : rawCur.toLowerCase() === "foreign"
        ? "foreign"
        : rawCur.toUpperCase();
  const q = p.get("q") || "";
  const parsedPage = Number(p.get("page"));
  const page = Number.isFinite(parsedPage) && parsedPage >= 1 ? Math.floor(parsedPage) : 1;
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
  const groups: MonthGroup[] = [];
  const map = new Map<
    string,
    {
      items: Transaction[];
      incomeCents: number;
      expenseCents: number;
      foreignMap: Map<string, { incomeUnits: number; expenseUnits: number; count: number }>;
    }
  >();

  for (const item of items) {
    const key = getMonthGroupKey(item.occurredAt);
    let entry = map.get(key);
    if (!entry) {
      entry = { items: [], incomeCents: 0, expenseCents: 0, foreignMap: new Map() };
      map.set(key, entry);
    }
    entry.items.push(item);
    const cents = parseDecimalToCents(item.amountCny) ?? 0;
    if (item.direction === "income") {
      entry.incomeCents += cents;
    } else {
      entry.expenseCents += cents;
    }
    if (item.foreignAmount && item.foreignCurrency) {
      const cur = item.foreignCurrency.trim().toUpperCase();
      if (cur) {
        let fEntry = entry.foreignMap.get(cur);
        if (!fEntry) {
          fEntry = { incomeUnits: 0, expenseUnits: 0, count: 0 };
          entry.foreignMap.set(cur, fEntry);
        }
        const units = parseDecimalToForeignUnits(item.foreignAmount) ?? 0;
        fEntry.count += 1;
        if (item.direction === "income") {
          fEntry.incomeUnits += units;
        } else {
          fEntry.expenseUnits += units;
        }
      }
    }
  }

  for (const [key, entry] of map.entries()) {
    const foreignSummaries: CurrencySummary[] = [...entry.foreignMap.entries()]
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([currency, f]) => ({
        currency,
        income: formatForeignUnitsToDecimal(f.incomeUnits),
        expense: formatForeignUnitsToDecimal(f.expenseUnits),
        net: formatForeignUnitsToDecimal(f.incomeUnits - f.expenseUnits),
        count: f.count
      }));
    groups.push({
      key,
      label: formatMonthGroupLabel(key),
      items: entry.items,
      incomeCny: formatCentsToDecimal(entry.incomeCents),
      expenseCny: formatCentsToDecimal(entry.expenseCents),
      balanceCny: formatCentsToDecimal(entry.incomeCents - entry.expenseCents),
      foreignSummaries
    });
  }
  return groups;
}
