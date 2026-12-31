import type {
  APIToken,
  MonthlyAnalytics,
  NoteSuggestion,
  OfframpWorkspace,
  TransactionFilterParams,
  TransactionListResult,
  TripSummary,
  YearlyAnalytics
} from "@/lib/types";

// Reads and replacements both count as use. Bound retained ledger data even
// when a long-lived PWA session browses many years or combinations of filters.
function lruCache<K extends string | number, V>(capacity: number) {
  const entries = new Map<K, V>();
  return {
    get(key: K) {
      const value = entries.get(key);
      if (value === undefined) return null;
      entries.delete(key);
      entries.set(key, value);
      return value;
    },
    set(key: K, value: V) {
      entries.delete(key);
      entries.set(key, value);
      if (entries.size > capacity) {
        const oldest = entries.keys().next();
        if (!oldest.done) entries.delete(oldest.value);
      }
    },
    clear: () => entries.clear()
  };
}

const yearlyCache = lruCache<number, YearlyAnalytics>(12);
const monthlyCache = lruCache<string, MonthlyAnalytics>(24);
const transactionsCache = lruCache<string, TransactionListResult>(24);
const noteSuggestionsCache = lruCache<string, NoteSuggestion[]>(48);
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

interface NoteSuggestionParams {
  q?: string;
  direction?: string;
  categoryId?: number;
  limit?: number;
}

export function noteSuggestionsCacheKey(params: NoteSuggestionParams): string {
  return JSON.stringify([
    params.q?.trim() ?? "",
    params.direction ?? "",
    params.categoryId ?? null,
    params.limit ?? 8
  ]);
}

export function getCachedNoteSuggestions(params: NoteSuggestionParams): NoteSuggestion[] | null {
  return noteSuggestionsCache.get(noteSuggestionsCacheKey(params));
}

export function setCachedNoteSuggestions(params: NoteSuggestionParams, items: NoteSuggestion[]): void {
  noteSuggestionsCache.set(noteSuggestionsCacheKey(params), items);
}

export function getCachedYearly(year: number): YearlyAnalytics | null {
  return yearlyCache.get(year);
}

export function setCachedYearly(year: number, data: YearlyAnalytics): void {
  yearlyCache.set(year, data);
}

export function getCachedMonthly(year: number, month: number): MonthlyAnalytics | null {
  return monthlyCache.get(monthlyKey(year, month));
}

export function setCachedMonthly(year: number, month: number, data: MonthlyAnalytics): void {
  monthlyCache.set(monthlyKey(year, month), data);
}

export function getCachedTransactions(params: TransactionFilterParams): TransactionListResult | null {
  return transactionsCache.get(transactionsCacheKey(params));
}

export function setCachedTransactions(
  params: TransactionFilterParams,
  data: TransactionListResult
): void {
  transactionsCache.set(transactionsCacheKey(params), data);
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
  noteSuggestionsCache.clear();
  tripsCache = null;
  offrampCache = null;
}

export function clearViewCache(): void {
  invalidateLedgerViewCache();
  apiTokensCache = null;
}
