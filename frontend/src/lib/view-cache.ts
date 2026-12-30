import type {
  APIToken,
  MonthlyAnalytics,
  OfframpWorkspace,
  TransactionFilterParams,
  TransactionListResult,
  TripSummary,
  YearlyAnalytics
} from "@/lib/types";

const MAX_TRANSACTION_CACHE_ENTRIES = 24;

const yearlyCache = new Map<number, YearlyAnalytics>();
const monthlyCache = new Map<string, MonthlyAnalytics>();
const transactionsCache = new Map<string, TransactionListResult>();
let tripsCache: TripSummary[] | null = null;
let apiTokensCache: APIToken[] | null = null;
let offrampCache: OfframpWorkspace | null = null;

function monthlyKey(year: number, month: number): string {
  return `${year}-${month}`;
}

export function transactionsCacheKey(params: TransactionFilterParams): string {
  return JSON.stringify([
    params.page ?? 1,
    params.pageSize ?? 50,
    params.year ?? null,
    params.month ?? null,
    params.startDate ?? "",
    params.endDate ?? "",
    params.direction ?? "",
    params.categoryId ?? null,
    params.accountId ?? null,
    params.currency ?? "",
    params.sourceType ?? "",
    params.q ?? ""
  ]);
}

export function getCachedYearly(year: number): YearlyAnalytics | null {
  return yearlyCache.get(year) ?? null;
}

export function setCachedYearly(year: number, data: YearlyAnalytics): void {
  yearlyCache.set(year, data);
}

export function getCachedMonthly(year: number, month: number): MonthlyAnalytics | null {
  return monthlyCache.get(monthlyKey(year, month)) ?? null;
}

export function setCachedMonthly(year: number, month: number, data: MonthlyAnalytics): void {
  monthlyCache.set(monthlyKey(year, month), data);
}

export function getCachedTransactions(params: TransactionFilterParams): TransactionListResult | null {
  return transactionsCache.get(transactionsCacheKey(params)) ?? null;
}

export function setCachedTransactions(
  params: TransactionFilterParams,
  data: TransactionListResult
): void {
  const key = transactionsCacheKey(params);
  if (transactionsCache.has(key)) {
    transactionsCache.delete(key);
  } else if (transactionsCache.size >= MAX_TRANSACTION_CACHE_ENTRIES) {
    const oldestKey = transactionsCache.keys().next().value;
    if (oldestKey !== undefined) {
      transactionsCache.delete(oldestKey);
    }
  }
  transactionsCache.set(key, data);
}

export function getCachedTrips(): TripSummary[] | null {
  return tripsCache;
}

export function setCachedTrips(trips: TripSummary[]): void {
  tripsCache = trips;
}

export function getCachedAPITokens(): APIToken[] | null {
  return apiTokensCache;
}

export function setCachedAPITokens(tokens: APIToken[]): void {
  apiTokensCache = tokens;
}

export function getCachedOfframp(): OfframpWorkspace | null {
  return offrampCache;
}

export function setCachedOfframp(workspace: OfframpWorkspace): void {
  offrampCache = workspace;
}

export function invalidateLedgerViewCache(): void {
  yearlyCache.clear();
  monthlyCache.clear();
  transactionsCache.clear();
  tripsCache = null;
  offrampCache = null;
}

export function clearViewCache(): void {
  invalidateLedgerViewCache();
  apiTokensCache = null;
}
