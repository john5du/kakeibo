import { describe, expect, it } from "bun:test";

import {
  buildTransactionFilterParams,
  defaultTransactionFilterState,
  groupTransactionsByMonth,
  PAGE_SIZE,
  parseSourceFilter,
  readTransactionFiltersFromSearch,
  serializeTransactionFiltersToSearch,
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
    const parsed = readTransactionFiltersFromSearch(search, "2026");
    expect(parsed).toEqual(state);
  });

  it("round-trips range filter state through URL search params", () => {
    const state: TransactionFilterState = {
      ...defaultTransactionFilterState("2026"),
      timeMode: "range",
      startDate: "2026-01-01",
      endDate: "2026-01-31",
      filterCurrency: "foreign",
      filterSource: "trip_settlement"
    };
    const search = serializeTransactionFiltersToSearch(state);
    expect(readTransactionFiltersFromSearch(search, "2026")).toEqual(state);
  });

  it("sanitizes invalid URL query params to safe defaults", () => {
    const parsed = readTransactionFiltersFromSearch(
      "?mode=bogus&dir=weird&cur=usd&sourceType=unknown&page=-3",
      "2026"
    );
    expect(parsed.timeMode).toBe("ym");
    expect(parsed.filterYear).toBe("2026");
    expect(parsed.filterMonth).toBe("all");
    expect(parsed.filterDirection).toBe("all");
    expect(parsed.filterCurrency).toBe("USD");
    expect(parsed.filterSource).toBe("all");
    expect(parsed.page).toBe(1);
    expect(parseSourceFilter("normal")).toBe("normal");
    expect(parseSourceFilter("invalid")).toBe("all");
  });

  it("builds TransactionFilterParams according to timeMode", () => {
    const ymParams = buildTransactionFilterParams({
      ...defaultTransactionFilterState("2026"),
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
      ...defaultTransactionFilterState("2026"),
      timeMode: "all",
      filterMonth: "4"
    });
    expect(allParams).toEqual({ page: 1, pageSize: PAGE_SIZE });

    const rangeParams = buildTransactionFilterParams({
      ...defaultTransactionFilterState("2026"),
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

  it("groups transactions by month with exact CNY and foreign summaries", () => {
    const groups = groupTransactionsByMonth([
      makeTx({
        id: 1,
        occurredAt: "2026-03-20T12:00:00+08:00",
        direction: "income",
        amountCny: "100.25",
        foreignAmount: "2000",
        foreignCurrency: "jpy"
      }),
      makeTx({
        id: 2,
        occurredAt: "2026-03-05T12:00:00+08:00",
        direction: "expense",
        amountCny: "40.10",
        foreignAmount: "500.5",
        foreignCurrency: "JPY"
      }),
      makeTx({
        id: 3,
        occurredAt: "2026-03-01T12:00:00+08:00",
        direction: "expense",
        amountCny: "7.00",
        foreignAmount: "1.25",
        foreignCurrency: "USD"
      }),
      makeTx({
        id: 4,
        occurredAt: "2026-02-18T12:00:00+08:00",
        direction: "expense",
        amountCny: "19.99"
      })
    ]);

    expect(groups).toHaveLength(2);
    expect(groups[0].key).toBe("2026-03");
    expect(groups[0].incomeCny).toBe("100.25");
    expect(groups[0].expenseCny).toBe("47.10");
    expect(groups[0].balanceCny).toBe("53.15");
    expect(groups[0].foreignSummaries).toEqual([
      { currency: "JPY", income: "2000.00", expense: "500.50", net: "1499.50", count: 2 },
      { currency: "USD", income: "0.00", expense: "1.25", net: "-1.25", count: 1 }
    ]);
    expect(groups[1].key).toBe("2026-02");
    expect(groups[1].expenseCny).toBe("19.99");
    expect(groups[1].foreignSummaries).toEqual([]);
  });
});
