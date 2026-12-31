import { getAdminToken } from "@/lib/admin-token";
import type {
  Account,
  APIToken,
  AuthVerifyResponse,
  BootstrapData,
  Category,
  CreateAccountPayload,
  CreateCategoryPayload,
  CreatedAPIToken,
  CreateTransactionResponse,
  Direction,
  LedgerSettings,
  MonthlyAnalytics,
  NoteSuggestion,
  OfframpBatch,
  OfframpCashbackReconciliation,
  OfframpCashbackRule,
  OfframpChannel,
  OfframpCostPeriod,
  OfframpHKDUsage,
  OfframpLedgerSyncPreview,
  OfframpSettings,
  OfframpUSDTUsage,
  OfframpWorkspace,
  OperationLogFilterParams,
  OperationLogListResult,
  RecurringRule,
  RecurringRulePayload,
  SaveOfframpBatchPayload,
  SaveOfframpCashbackRulePayload,
  SaveOfframpChannelPayload,
  SaveOfframpCostPeriodPayload,
  SaveOfframpHKDUsagePayload,
  SaveOfframpReconciliationPayload,
  SaveOfframpUSDTUsagePayload,
  SettleTripPayload,
  Transaction,
  TransactionFilterParams,
  TransactionListResult,
  TransactionPayload,
  TripDetail,
  TripExpense,
  TripExpensePayload,
  TripSummary,
  UpdateAccountPayload,
  UpdateCategoryPayload,
  UpdateSettingsPayload,
  YearlyAnalytics
} from "@/lib/types";

export function resolveApiBase(envBase?: string, locationPort?: string): string {
  const configured = (envBase ?? import.meta.env.VITE_API_BASE ?? "").trim();
  if (configured) {
    return configured.replace(/\/+$/, "");
  }

  const port = locationPort ?? (typeof window !== "undefined" ? window.location.port : "");
  if (port === "3310") {
    return "http://localhost:9310";
  }

  return "";
}

export function buildApiURL(path: string, envBase?: string, locationPort?: string): string {
  return `${resolveApiBase(envBase, locationPort)}${path}`;
}

function buildQuery(params: Record<string, string | number | boolean | undefined | null>): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === "") continue;
    search.set(key, String(value));
  }
  const qs = search.toString();
  return qs ? `?${qs}` : "";
}

let unauthorizedHandler: (() => void) | null = null;

export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler;
}

// These messages appear in both inline error panels and action toasts.
async function fetchFromAPI(path: string, init?: RequestInit): Promise<Response> {
  try {
    return await fetch(buildApiURL(path), init);
  } catch (error) {
    if (!(error instanceof TypeError) || init?.signal?.aborted) throw error;
    throw new Error("未收到服务响应，请检查网络连接和服务状态。", { cause: error });
  }
}

async function apiResponse(path: string, init: RequestInit, failure: string): Promise<Response> {
  const token = getAdminToken();
  const headers = new Headers(init.headers);
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  if (init.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  const response = await fetchFromAPI(path, { ...init, headers });
  if (!response.ok) {
    if (response.status === 401 && !init.signal?.aborted && token === getAdminToken()) {
      unauthorizedHandler?.();
    }
    let message = `${failure}（HTTP ${response.status}）`;
    try {
      const payload = (await response.json()) as { error?: string };
      if (payload?.error) {
        message = payload.error;
      }
    } catch {
      // keep fallback HTTP message
    }
    throw new Error(message);
  }
  return response;
}

async function apiRequest<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await apiResponse(path, init, "请求失败");
  return response.json();
}

function sendJSON<T>(path: string, method: "POST" | "PUT", payload: unknown): Promise<T> {
  return apiRequest(path, { method, body: JSON.stringify(payload) });
}

function deleteResource(path: string): Promise<{ deleted: boolean }> {
  return apiRequest(path, { method: "DELETE" });
}

function resourceWrites<Payload, Result>(path: string) {
  return {
    save(payload: Payload, id?: number): Promise<Result> {
      return id ? sendJSON(`${path}/${id}`, "PUT", payload) : sendJSON(path, "POST", payload);
    },
    remove(id: number) {
      return deleteResource(`${path}/${id}`);
    }
  };
}

async function fetchItems<T>(path: string, signal?: AbortSignal): Promise<T[]> {
  const result = await apiRequest<{ items: T[] }>(path, { signal });
  return result.items ?? [];
}

async function apiDownload(path: string, fallbackFilename: string): Promise<string> {
  const response = await apiResponse(path, {}, "导出失败");
  const disposition = response.headers.get("Content-Disposition") ?? "";
  const match = disposition.match(/filename="?([^"]+)"?/i);
  const filename = match?.[1] ?? fallbackFilename;

  const blob = await response.blob();
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  return filename;
}

type AuthProbeResult =
  | { mode: "open"; meta: AuthVerifyResponse }
  | { mode: "protected" }
  | { mode: "error"; message: string };

export async function probeAPIAuth(): Promise<AuthProbeResult> {
  try {
    const response = await fetchFromAPI("/api/v1/auth/verify");
    if (response.status === 401) {
      return { mode: "protected" };
    }
    if (response.ok) {
      const meta = (await response.json()) as AuthVerifyResponse;
      return { mode: "open", meta };
    }
    return { mode: "error", message: `后端响应异常（HTTP ${response.status}）` };
  } catch (error) {
    return {
      mode: "error",
      message: error instanceof Error ? error.message : "无法连接到后端服务"
    };
  }
}

export async function validateAdminToken(token: string): Promise<AuthVerifyResponse | null> {
  const response = await fetchFromAPI("/api/v1/auth/verify", {
    headers: { Authorization: `Bearer ${token.trim()}` }
  });
  if (response.status === 401 || response.status === 403) return null;
  if (!response.ok) throw new Error(`后端响应异常（HTTP ${response.status}）`);
  return response.json();
}

export function fetchLedgerSettings(signal?: AbortSignal): Promise<BootstrapData["settings"]> {
  return apiRequest("/api/v1/settings", { signal });
}

export async function fetchBootstrapData(signal?: AbortSignal): Promise<BootstrapData> {
  const [settings, categories, accounts] = await Promise.all([
    fetchLedgerSettings(signal),
    fetchItems<Category>("/api/v1/categories?includeInactive=true", signal),
    fetchItems<Account>("/api/v1/accounts?includeInactive=true", signal)
  ]);
  return { settings, categories, accounts };
}

// --- Analytics ---

export function fetchYearlyAnalytics(year?: number, signal?: AbortSignal): Promise<YearlyAnalytics> {
  return apiRequest(`/api/v1/analytics/yearly${buildQuery({ year })}`, { signal });
}

export function fetchMonthlyAnalytics(year: number, month: number, signal?: AbortSignal): Promise<MonthlyAnalytics> {
  return apiRequest(`/api/v1/analytics/monthly${buildQuery({ year, month })}`, { signal });
}

// --- Transactions ---

export function fetchTransactions(
  params: TransactionFilterParams = {},
  signal?: AbortSignal
): Promise<TransactionListResult> {
  return apiRequest(`/api/v1/transactions${buildQuery({ ...params })}`, { signal });
}

export function createTransaction(payload: TransactionPayload): Promise<CreateTransactionResponse> {
  return sendJSON("/api/v1/transactions", "POST", payload);
}

export function updateTransaction(id: number, payload: TransactionPayload): Promise<Transaction> {
  return sendJSON(`/api/v1/transactions/${id}`, "PUT", payload);
}

export function deleteTransaction(id: number): Promise<{ deleted: boolean }> {
  return deleteResource(`/api/v1/transactions/${id}`);
}

export function fetchNoteSuggestions(params: {
  q?: string;
  direction?: Direction;
  categoryId?: number;
  limit?: number;
}, signal?: AbortSignal): Promise<NoteSuggestion[]> {
  return fetchItems(`/api/v1/transactions/note-suggestions${buildQuery(params)}`, signal);
}

// --- Monthly recurring transactions ---

export function fetchRecurringRules(signal?: AbortSignal): Promise<RecurringRule[]> {
  return fetchItems("/api/v1/recurring-rules", signal);
}

export const { save: saveRecurringRule, remove: deleteRecurringRule } =
  resourceWrites<RecurringRulePayload, RecurringRule>("/api/v1/recurring-rules");

// --- Trips ---

export function fetchTrips(signal?: AbortSignal): Promise<TripSummary[]> {
  return fetchItems("/api/v1/trips", signal);
}

export function fetchTripDetail(
  tripId: number,
  order: "asc" | "desc" = "desc",
  signal?: AbortSignal
): Promise<TripDetail> {
  return apiRequest(`/api/v1/trips/${tripId}${buildQuery({ order })}`, { signal });
}

export function createTrip(payload: { name: string; note?: string }): Promise<TripSummary> {
  return sendJSON("/api/v1/trips", "POST", payload);
}

export function updateTrip(tripId: number, payload: { name?: string; note?: string }): Promise<TripSummary> {
  return sendJSON(`/api/v1/trips/${tripId}`, "PUT", payload);
}

export function deleteTrip(tripId: number, force = false): Promise<{ deleted: boolean }> {
  return deleteResource(`/api/v1/trips/${tripId}${buildQuery({ force: force ? "true" : undefined })}`);
}

export function createTripExpense(tripId: number, payload: TripExpensePayload): Promise<TripExpense> {
  return sendJSON(`/api/v1/trips/${tripId}/expenses`, "POST", payload);
}

export function updateTripExpense(
  tripId: number,
  expenseId: number,
  payload: TripExpensePayload
): Promise<TripExpense> {
  return sendJSON(`/api/v1/trips/${tripId}/expenses/${expenseId}`, "PUT", payload);
}

export function deleteTripExpense(tripId: number, expenseId: number): Promise<{ deleted: boolean }> {
  return deleteResource(`/api/v1/trips/${tripId}/expenses/${expenseId}`);
}

export function settleTrip(tripId: number, payload: SettleTripPayload): Promise<TripDetail> {
  return sendJSON(`/api/v1/trips/${tripId}/settle`, "POST", payload);
}

export function unsettleTrip(tripId: number): Promise<TripDetail> {
  return apiRequest(`/api/v1/trips/${tripId}/unsettle`, {
    method: "POST"
  });
}

// --- Settings, Categories, Accounts, API Tokens ---

export function updateSettings(payload: UpdateSettingsPayload): Promise<LedgerSettings> {
  return sendJSON("/api/v1/settings", "PUT", payload);
}

export function createCategory(payload: CreateCategoryPayload): Promise<Category> {
  return sendJSON("/api/v1/categories", "POST", payload);
}

export function updateCategory(id: number, payload: UpdateCategoryPayload): Promise<Category> {
  return sendJSON(`/api/v1/categories/${id}`, "PUT", payload);
}

export function deleteCategory(id: number): Promise<{ deleted: boolean }> {
  return deleteResource(`/api/v1/categories/${id}`);
}

export function reorderCategories(direction: Direction, ids: number[]): Promise<{ ok: boolean }> {
  return sendJSON("/api/v1/categories/reorder", "PUT", { direction, ids });
}

export function createAccount(payload: CreateAccountPayload): Promise<Account> {
  return sendJSON("/api/v1/accounts", "POST", payload);
}

export function updateAccount(id: number, payload: UpdateAccountPayload): Promise<Account> {
  return sendJSON(`/api/v1/accounts/${id}`, "PUT", payload);
}

export function deleteAccount(id: number): Promise<{ deleted: boolean }> {
  return deleteResource(`/api/v1/accounts/${id}`);
}

export function reorderAccounts(ids: number[]): Promise<{ ok: boolean }> {
  return sendJSON("/api/v1/accounts/reorder", "PUT", { ids });
}

export function fetchAPITokens(signal?: AbortSignal): Promise<APIToken[]> {
  return fetchItems("/api/v1/tokens", signal);
}

export function createAPIToken(name: string): Promise<CreatedAPIToken> {
  return sendJSON("/api/v1/tokens", "POST", { name });
}

export function revokeAPIToken(id: number): Promise<APIToken> {
  return apiRequest(`/api/v1/tokens/${id}/revoke`, {
    method: "POST"
  });
}

export function deleteAPIToken(id: number): Promise<{ deleted: boolean }> {
  return deleteResource(`/api/v1/tokens/${id}`);
}

// --- Operation Logs ---

export function fetchOperationLogs(
  params: OperationLogFilterParams = {},
  signal?: AbortSignal
): Promise<OperationLogListResult> {
  return apiRequest(`/api/v1/operation-logs${buildQuery({ ...params })}`, { signal });
}

// --- Exports ---

export function downloadTransactionsCSV(params: TransactionFilterParams = {}): Promise<string> {
  // Downloads cover the entire filtered result, independent of the visible page.
  const qs = buildQuery({ ...params, page: undefined, pageSize: undefined });
  return apiDownload(`/api/v1/export/csv${qs}`, "kakeibo-transactions.csv");
}

export function downloadFullBackupJSON(): Promise<string> {
  return apiDownload("/api/v1/export/json", "kakeibo-backup.json");
}

// --- Offramp / Cost Pool & FX Allocation ---

export function fetchOfframpWorkspace(signal?: AbortSignal): Promise<OfframpWorkspace> {
  return apiRequest("/api/v1/offramp/workspace", { signal });
}

export function fetchOfframpLedgerSync(
  params: {
    channelCode?: string;
    accountId?: number;
    period?: string;
    startDate?: string;
    endDate?: string;
    includeTrips?: boolean;
  },
  signal?: AbortSignal
): Promise<OfframpLedgerSyncPreview> {
  return apiRequest(`/api/v1/offramp/ledger-sync${buildQuery(params)}`, { signal });
}

export function updateOfframpSettings(monthlyFxLossAllowanceCny: string): Promise<OfframpSettings> {
  return sendJSON("/api/v1/offramp/settings", "PUT", { monthlyFxLossAllowanceCny });
}

export const { save: saveOfframpChannel, remove: deleteOfframpChannel } =
  resourceWrites<SaveOfframpChannelPayload, OfframpChannel>("/api/v1/offramp/channels");

export const { save: saveOfframpCashbackRule, remove: deleteOfframpCashbackRule } =
  resourceWrites<SaveOfframpCashbackRulePayload, OfframpCashbackRule>("/api/v1/offramp/cashback-rules");

export const { save: saveOfframpCostPeriod, remove: deleteOfframpCostPeriod } =
  resourceWrites<SaveOfframpCostPeriodPayload, OfframpCostPeriod>("/api/v1/offramp/cost-periods");

export const { save: saveOfframpBatch, remove: deleteOfframpBatch } =
  resourceWrites<SaveOfframpBatchPayload, OfframpBatch>("/api/v1/offramp/batches");

function usageWrites<Payload, Result>(path: string) {
  return {
    ...resourceWrites<Payload, Result>(path),
    async batchCreate(items: Payload[]): Promise<Result[]> {
      const result = await sendJSON<{ items: Result[] }>(`${path}/batch`, "POST", { items });
      return result.items ?? [];
    }
  };
}

export const {
  save: saveOfframpHKDUsage,
  remove: deleteOfframpHKDUsage,
  batchCreate: batchCreateOfframpHKDUsages
} = usageWrites<SaveOfframpHKDUsagePayload, OfframpHKDUsage>("/api/v1/offramp/hkd-usages");

export const {
  save: saveOfframpUSDTUsage,
  remove: deleteOfframpUSDTUsage,
  batchCreate: batchCreateOfframpUSDTUsages
} = usageWrites<SaveOfframpUSDTUsagePayload, OfframpUSDTUsage>("/api/v1/offramp/usdt-usages");

export const { save: saveOfframpReconciliation, remove: deleteOfframpReconciliation } =
  resourceWrites<SaveOfframpReconciliationPayload, OfframpCashbackReconciliation>("/api/v1/offramp/reconciliations");
