import { expect, test } from "bun:test";
import {
  clearViewCache,
  getCachedAPITokens,
  getCachedMonthly,
  getCachedOfframp,
  getCachedTransactions,
  getCachedTrips,
  getCachedYearly,
  invalidateLedgerViewCache,
  setCachedAPITokens,
  setCachedMonthly,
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

test("invalidateLedgerViewCache clears ledger caches without clearing API tokens", () => {
  setCachedYearly(2026, {} as any);
  setCachedMonthly(2026, 12, {} as any);
  setCachedTransactions({ year: 2026 }, {} as any);
  setCachedTrips([]);
  setCachedOfframp({} as any);
  setCachedAPITokens([]);

  invalidateLedgerViewCache();

  expect(getCachedYearly(2026)).toBeNull();
  expect(getCachedMonthly(2026, 12)).toBeNull();
  expect(getCachedTransactions({ year: 2026 })).toBeNull();
  expect(getCachedTrips()).toBeNull();
  expect(getCachedOfframp()).toBeNull();
  expect(getCachedAPITokens()).toEqual([]);

  clearViewCache();
  expect(getCachedAPITokens()).toBeNull();
});
