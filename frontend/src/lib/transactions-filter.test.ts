import { describe, expect, it } from "bun:test";

import {
  buildTransactionFilterParams,
  defaultTransactionFilterState,
  groupTransactionsByMonth,
  invalidTransactionRange,
  PAGE_SIZE,
  parseSourceFilter,
  readTransactionFiltersFromSearch,
  selectTransactionPeriod,
  selectTransactionRange,
  transactionRangeLabel,
  serializeTransactionFiltersToSearch,
  transactionFilterYears,
  transactionDrilldownFilters,
  type TransactionFilterState
} from "./transactions-filter";
import type { Transaction } from "./types";

function makeTx(overrides: Partial<Transaction>): Transaction {
  return {
    id: 1,
    direction: "expense",
    categoryId: 1,
    accountId: 1,
    amountCny: "10.00",
    occurredAt: "2026-03-15T10:00:00+08:00",
    note: "",
    sourceType: "normal",
    tripId: null,
    createdAt: "2026-03-15T10:00:00+08:00",
    updatedAt: "2026-03-15T10:00:00+08:00",
    ...overrides
  };
}

describe("transactions-filter", () => {
  const today = { year: 2026, month: 1, day: 1 };

  it("uses the current ledger month for both a fresh view and a reset", () => {
    const defaults = defaultTransactionFilterState(today);
    expect(readTransactionFiltersFromSearch("?view=transactions", today)).toEqual(defaults);
    expect(serializeTransactionFiltersToSearch(defaults)).toBe("?view=transactions&year=2026&month=1");
    expect(buildTransactionFilterParams(defaults)).toEqual({
      page: 1, pageSize: PAGE_SIZE, year: 2026, month: 1
    });
  });

  it("keeps search and non-date filters when switching from a range to a month or full year", () => {
    const initial = readTransactionFiltersFromSearch(
      "?mode=range&start=2025-09-20&end=2025-09-30&dir=expense&cat=2&acc=3&cur=HKD&q=tea&page=3", today
    );
    const monthly = selectTransactionPeriod(initial, 2024, 4);
    expect(monthly).toEqual({
      ...initial, timeMode: "ym", filterYear: "2024", filterMonth: "4", startDate: "", endDate: "", page: 1
    });
    const annual = selectTransactionPeriod(monthly, 2025);
    expect(annual.filterMonth).toBe("all");
    expect(readTransactionFiltersFromSearch(serializeTransactionFiltersToSearch(annual), today)).toEqual(annual);
  });

  it("describes a single day once and distinguishes open-ended ranges", () => {
    expect(transactionRangeLabel("2025-11-30", "2025-11-30")).toBe("2025-11-30");
    expect(transactionRangeLabel("2025-11-30", "2025-12-01")).toBe("2025-11-30 至 2025-12-01");
    expect(transactionRangeLabel("", "2025-12-01")).toBe("截至 2025-12-01");
    expect(transactionRangeLabel("2025-11-30", "")).toBe("2025-11-30 起");
    expect(transactionRangeLabel("", "")).toBe("全部时间");
  });

  it("omits only a repeated year in compact range labels", () => {
    const compact = { compact: true };
    expect(transactionRangeLabel("2026-01-01", "2026-12-31", compact)).toBe("2026-01-01 至 12-31");
    expect(transactionRangeLabel("2025-12-01", "2026-01-01", compact)).toBe("2025-12-01 至 2026-01-01");
    expect(transactionRangeLabel("", "2026-12-31", compact)).toBe("截至 2026-12-31");
  });

  it("keeps other filters when picking a date range or all dates and resets pagination", () => {
    const initial = readTransactionFiltersFromSearch("?year=2025&month=8&dir=expense&acc=2&q=tea&page=3", today);
    const range = selectTransactionRange(initial, "2025-08-01", "2025-09-01");
    expect(range).toEqual({
      ...initial, page: 1, timeMode: "range", startDate: "2025-08-01", endDate: "2025-09-01"
    });
    const all = selectTransactionRange(range, "", "");
    expect(buildTransactionFilterParams(all)).toEqual({
      page: 1, pageSize: PAGE_SIZE, direction: "expense", accountId: 2, q: "tea"
    });
    for (const filters of [range, all]) {
      const restored = readTransactionFiltersFromSearch(serializeTransactionFiltersToSearch(filters), today);
      expect(buildTransactionFilterParams(restored)).toEqual(buildTransactionFilterParams(filters));
    }
  });

  it("keeps bookmarked years available in the picker alongside recorded and current years", () => {
    expect(transactionFilterYears([2025, 2024, 2025], "2022", today)).toEqual([2026, 2025, 2024, 2022]);
    expect(transactionFilterYears([], "all", today)).toEqual([2026]);
  });

  it("rejects reversed date ranges and allows open-ended or inactive ranges", () => {
    const range = readTransactionFiltersFromSearch("?mode=range&start=2026-01-02&end=2026-01-01", today);
    expect(invalidTransactionRange(range)).toBe(true);
    expect(invalidTransactionRange({ ...range, endDate: "" })).toBe(false);
    expect(invalidTransactionRange({ ...range, timeMode: "all" })).toBe(false);
  });

  it("preserves explicit full-year filters, including the current year", () => {
    for (const year of [2025, 2026]) {
      const search = `?view=transactions&year=${year}`;
      const state = readTransactionFiltersFromSearch(search, today);
      expect(state.filterMonth).toBe("all");
      expect(serializeTransactionFiltersToSearch(state)).toBe(search);
      expect(buildTransactionFilterParams(state)).toEqual({ page: 1, pageSize: PAGE_SIZE, year });
    }
  });

  it("round-trips ym filter state through URL search params", () => {
    const state: TransactionFilterState = {
      timeMode: "ym",
      filterYear: "2025",
      filterMonth: "11",
      startDate: "",
      endDate: "",
      filterDirection: "expense",
      filterCategoryId: "7",
      filterAccountId: "3",
      filterCurrency: "JPY",
      filterSource: "recurring",
      q: "coffee",
      page: 2
    };
    const search = serializeTransactionFiltersToSearch(state);
    const parsed = readTransactionFiltersFromSearch(search, today);
    expect(parsed).toEqual(state);
  });

  it("round-trips range filter state through URL search params", () => {
    const state: TransactionFilterState = {
      ...defaultTransactionFilterState(today),
      timeMode: "range",
      startDate: "2026-01-01",
      endDate: "2026-01-31",
      filterCurrency: "foreign",
      filterSource: "trip_settlement"
    };
    const search = serializeTransactionFiltersToSearch(state);
    expect(readTransactionFiltersFromSearch(search, today)).toEqual(state);
  });

  it("sanitizes invalid URL query params to safe defaults", () => {
    const parsed = readTransactionFiltersFromSearch(
      "?mode=bogus&dir=weird&cur=usd&sourceType=unknown&page=-3",
      today
    );
    expect(parsed.timeMode).toBe("ym");
    expect(parsed.filterYear).toBe("2026");
    expect(parsed.filterMonth).toBe("1");
    expect(parsed.filterDirection).toBe("all");
    expect(parsed.filterCurrency).toBe("USD");
    expect(parsed.filterSource).toBe("all");
    expect(parsed.page).toBe(1);
    expect(parseSourceFilter("normal")).toBe("normal");
    expect(parseSourceFilter("invalid")).toBe("all");
  });

  it("keeps annual, monthly and daily drilldowns when reopening their URLs", () => {
    for (const filter of [
      { year: 2025, direction: "expense", categoryId: 8 },
      { year: 2026, month: 1, accountId: 3 },
      { year: 2026, sourceType: "trip_settlement" },
      { date: "2024-02-29" }
    ] as const) {
      const state = transactionDrilldownFilters(filter, today);
      const search = serializeTransactionFiltersToSearch(state);
      expect(readTransactionFiltersFromSearch(search, today)).toEqual(state);
      const { date, ...rest } = { date: "", ...filter };
      expect(buildTransactionFilterParams(state)).toEqual({
        page: 1, pageSize: PAGE_SIZE,
        ...(date ? { startDate: date, endDate: date } : rest)
      });
    }
  });

  it("normalizes bookmark numbers before sending requests or looking up cached results", () => {
    for (const raw of ["-1", "1.5", "1e3", "0x42", "NaN", "9007199254740992"]) {
      const state = readTransactionFiltersFromSearch(
        `?year=${raw}&month=${raw}&cat=${raw}&acc=${raw}&page=${raw}`, today
      );
      expect(state).toEqual(defaultTransactionFilterState(today));
    }
    const state = readTransactionFiltersFromSearch("?year=2025&month=02&cat=012&acc=7&page=003&q=%20tea%20", today);
    expect(buildTransactionFilterParams(state)).toEqual({
      year: 2025, month: 2, categoryId: 12, accountId: 7, q: "tea", page: 3, pageSize: PAGE_SIZE
    });
    expect(buildTransactionFilterParams(readTransactionFiltersFromSearch("?year=all&month=5", today)))
      .toEqual({ page: 1, pageSize: PAGE_SIZE });
    const dates = readTransactionFiltersFromSearch("?mode=range&start=2026-02-29&end=2026-03-01", today);
    expect(dates.startDate).toBe("");
    expect(dates.endDate).toBe("2026-03-01");
  });

  it("builds TransactionFilterParams according to timeMode", () => {
    const ymParams = buildTransactionFilterParams({
      ...defaultTransactionFilterState(today),
      filterMonth: "4",
      filterDirection: "income",
      filterCategoryId: "12",
      filterAccountId: "5",
      filterCurrency: "EUR",
      filterSource: "normal",
      q: "salary",
      page: 3
    });
    expect(ymParams).toEqual({
      page: 3,
      pageSize: PAGE_SIZE,
      year: 2026,
      month: 4,
      direction: "income",
      categoryId: 12,
      accountId: 5,
      currency: "EUR",
      sourceType: "normal",
      q: "salary"
    });

    const allParams = buildTransactionFilterParams({
      ...defaultTransactionFilterState(today),
      timeMode: "all",
      filterMonth: "4"
    });
    expect(allParams).toEqual({ page: 1, pageSize: PAGE_SIZE });

    const rangeParams = buildTransactionFilterParams({
      ...defaultTransactionFilterState(today),
      timeMode: "range",
      startDate: "2026-02-01",
      endDate: "2026-02-28"
    });
    expect(rangeParams).toEqual({
      page: 1,
      pageSize: PAGE_SIZE,
      startDate: "2026-02-01",
      endDate: "2026-02-28"
    });
  });

  it("groups the current page by ledger month and preserves transaction order", () => {
    const income = makeTx({ id: 1, occurredAt: "2026-03-20T12:00:00+08:00", direction: "income" });
    const expense = makeTx({ id: 2, occurredAt: "2026-02-28T16:00:00Z", foreignAmount: "1.25", foreignCurrency: "USD" });
    const previous = makeTx({ id: 3, occurredAt: "2026-02-28T15:59:59Z" });

    expect(groupTransactionsByMonth([income, expense, previous])).toEqual([
      { key: "2026-03", label: "2026 年 3 月", items: [income, expense] },
      { key: "2026-02", label: "2026 年 2 月", items: [previous] }
    ]);
  });
});
