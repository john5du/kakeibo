import { expect, test } from "bun:test";
import type { MonthlyAnalytics, TransactionListResult, YearlyAnalytics } from "@/lib/types";
import {
  clearViewCache,
  getCachedAPITokens,
  getCachedMonthly,
  getCachedNoteSuggestions,
  getCachedOfframp,
  getCachedTransactions,
  getCachedTrips,
  getCachedYearly,
  invalidateLedgerViewCache,
  noteSuggestionsCacheKey,
  setCachedAPITokens,
  setCachedMonthly,
  setCachedNoteSuggestions,
  setCachedOfframp,
  setCachedTransactions,
  setCachedTrips,
  setCachedYearly,
  transactionsCacheKey
} from "@/lib/view-cache";

test("transaction source filters use separate cached results", () => {
  const filters = { year: 2027, month: 2, page: 1 };
  const all = transactionsCacheKey(filters);
  const recurring = transactionsCacheKey({ ...filters, sourceType: "recurring" });
  expect(recurring).not.toBe(all);
  expect(recurring).not.toBe(transactionsCacheKey({ ...filters, sourceType: "normal" }));
  expect(transactionsCacheKey({ ...filters, sourceType: "" })).toBe(all);
});

test("note suggestions cache keys normalize empty query and evict on invalidation", () => {
  const params = { direction: "expense", categoryId: 3, limit: 8 };
  expect(noteSuggestionsCacheKey(params)).toBe(noteSuggestionsCacheKey({ ...params, q: "  " }));
  expect(noteSuggestionsCacheKey(params)).not.toBe(noteSuggestionsCacheKey({ ...params, categoryId: 4 }));
  expect(noteSuggestionsCacheKey(params)).not.toBe(noteSuggestionsCacheKey({ ...params, q: "午餐" }));

  const sample = [{ note: "午餐", count: 5 }];
  setCachedNoteSuggestions(params, sample);
  expect(getCachedNoteSuggestions({ ...params, q: "" })).toEqual(sample);

  invalidateLedgerViewCache();
  expect(getCachedNoteSuggestions(params)).toBeNull();
});

test("note suggestions cache respects LRU capacity", () => {
  clearViewCache();
  for (let i = 1; i <= 50; i++) {
    setCachedNoteSuggestions(
      { direction: "expense", categoryId: i, limit: 8 },
      [{ note: `item-${i}`, count: 1 }]
    );
  }
  expect(getCachedNoteSuggestions({ direction: "expense", categoryId: 1, limit: 8 })).toBeNull();
  expect(getCachedNoteSuggestions({ direction: "expense", categoryId: 2, limit: 8 })).toBeNull();
  expect(getCachedNoteSuggestions({ direction: "expense", categoryId: 3, limit: 8 })).not.toBeNull();
  expect(getCachedNoteSuggestions({ direction: "expense", categoryId: 50, limit: 8 })).not.toBeNull();
  clearViewCache();
});

test("invalidateLedgerViewCache clears ledger caches without clearing API tokens", () => {
  setCachedYearly(2026, {} as any);
  setCachedMonthly(2026, 12, {} as any);
  setCachedTransactions({ year: 2026 }, {} as any);
  setCachedNoteSuggestions({ direction: "expense", limit: 8 }, []);
  setCachedTrips([]);
  setCachedOfframp({} as any);
  setCachedAPITokens([]);

  invalidateLedgerViewCache();

  expect(getCachedYearly(2026)).toBeNull();
  expect(getCachedMonthly(2026, 12)).toBeNull();
  expect(getCachedTransactions({ year: 2026 })).toBeNull();
  expect(getCachedNoteSuggestions({ direction: "expense", limit: 8 })).toBeNull();
  expect(getCachedTrips()).toBeNull();
  expect(getCachedOfframp()).toBeNull();
  expect(getCachedAPITokens()).toEqual([]);

  clearViewCache();
  expect(getCachedAPITokens()).toBeNull();
});

test("reports and transactions evict the least recently read result", () => {
  clearViewCache();
  const list = {} as TransactionListResult;
  const month = {} as MonthlyAnalytics;
  const year = {} as YearlyAnalytics;
  for (let i = 1; i <= 24; i++) {
    setCachedTransactions({ page: i }, list);
    setCachedMonthly(2023 + Math.floor((i - 1) / 12), ((i - 1) % 12) + 1, month);
    if (i <= 12) setCachedYearly(2000 + i, year);
  }
  expect(getCachedTransactions({ page: 1 })).toBe(list);
  expect(getCachedMonthly(2023, 1)).toBe(month);
  expect(getCachedYearly(2001)).toBe(year);
  setCachedTransactions({ page: 25 }, list);
  setCachedMonthly(2025, 1, month);
  setCachedYearly(2013, year);
  expect(getCachedTransactions({ page: 2 })).toBeNull();
  expect(getCachedMonthly(2023, 2)).toBeNull();
  expect(getCachedYearly(2002)).toBeNull();
  expect(getCachedTransactions({ page: 1 })).toBe(list);
  expect(getCachedMonthly(2023, 1)).toBe(month);
  expect(getCachedYearly(2001)).toBe(year);
  clearViewCache();
});
