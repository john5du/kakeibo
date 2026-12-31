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

export function isAbortError(error: unknown): boolean {
  return error instanceof Error && error.name === "AbortError";
}

async function apiRequest<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await apiResponse(path, init, "请求失败");
  return response.json();
}

async function fetchItems<T>(path: string, signal?: AbortSignal): Promise<T[]> {
  const result = await apiRequest<{ items: T[] }>(path, signal ? { signal } : {});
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
  return apiRequest(`/api/v1/analytics/yearly${buildQuery({ year })}`, signal ? { signal } : {});
}

export function fetchMonthlyAnalytics(year: number, month: number, signal?: AbortSignal): Promise<MonthlyAnalytics> {
  return apiRequest(`/api/v1/analytics/monthly${buildQuery({ year, month })}`, signal ? { signal } : {});
}

// --- Transactions ---

export function fetchTransactions(
  params: TransactionFilterParams = {},
  signal?: AbortSignal
): Promise<TransactionListResult> {
  return apiRequest(`/api/v1/transactions${buildQuery({ ...params })}`, signal ? { signal } : {});
}

export function createTransaction(payload: TransactionPayload): Promise<CreateTransactionResponse> {
  return apiRequest("/api/v1/transactions", {
    method: "POST",
    body: JSON.stringify(payload)
  });
}

export function updateTransaction(id: number, payload: TransactionPayload): Promise<Transaction> {
  return apiRequest(`/api/v1/transactions/${id}`, {
    method: "PUT",
    body: JSON.stringify(payload)
  });
}

export function deleteTransaction(id: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/transactions/${id}`, {
    method: "DELETE"
  });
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

export function saveRecurringRule(payload: RecurringRulePayload, id?: number): Promise<RecurringRule> {
  return apiRequest(id ? `/api/v1/recurring-rules/${id}` : "/api/v1/recurring-rules", {
    method: id ? "PUT" : "POST",
    body: JSON.stringify(payload)
  });
}

export function deleteRecurringRule(id: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/recurring-rules/${id}`, { method: "DELETE" });
}

// --- Trips ---

export function fetchTrips(signal?: AbortSignal): Promise<TripSummary[]> {
  return fetchItems("/api/v1/trips", signal);
}

export function fetchTripDetail(
  tripId: number,
  order: "asc" | "desc" = "desc",
  signal?: AbortSignal
): Promise<TripDetail> {
  return apiRequest(`/api/v1/trips/${tripId}${buildQuery({ order })}`, signal ? { signal } : {});
}

export function createTrip(payload: { name: string; note?: string }): Promise<TripSummary> {
  return apiRequest("/api/v1/trips", {
    method: "POST",
    body: JSON.stringify(payload)
  });
}

export function updateTrip(tripId: number, payload: { name?: string; note?: string }): Promise<TripSummary> {
  return apiRequest(`/api/v1/trips/${tripId}`, {
    method: "PUT",
    body: JSON.stringify(payload)
  });
}

export function deleteTrip(tripId: number, force = false): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/trips/${tripId}${buildQuery({ force: force ? "true" : undefined })}`, {
    method: "DELETE"
  });
}

export function createTripExpense(tripId: number, payload: TripExpensePayload): Promise<TripExpense> {
  return apiRequest(`/api/v1/trips/${tripId}/expenses`, {
    method: "POST",
    body: JSON.stringify(payload)
  });
}

export function updateTripExpense(
  tripId: number,
  expenseId: number,
  payload: TripExpensePayload
): Promise<TripExpense> {
  return apiRequest(`/api/v1/trips/${tripId}/expenses/${expenseId}`, {
    method: "PUT",
    body: JSON.stringify(payload)
  });
}

export function deleteTripExpense(tripId: number, expenseId: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/trips/${tripId}/expenses/${expenseId}`, {
    method: "DELETE"
  });
}

export function settleTrip(tripId: number, payload: SettleTripPayload): Promise<TripDetail> {
  return apiRequest(`/api/v1/trips/${tripId}/settle`, {
    method: "POST",
    body: JSON.stringify(payload)
  });
}

export function unsettleTrip(tripId: number): Promise<TripDetail> {
  return apiRequest(`/api/v1/trips/${tripId}/unsettle`, {
    method: "POST"
  });
}

// --- Settings, Categories, Accounts, API Tokens ---

export function updateSettings(payload: UpdateSettingsPayload): Promise<LedgerSettings> {
  return apiRequest("/api/v1/settings", {
    method: "PUT",
    body: JSON.stringify(payload)
  });
}

export function createCategory(payload: CreateCategoryPayload): Promise<Category> {
  return apiRequest("/api/v1/categories", {
    method: "POST",
    body: JSON.stringify(payload)
  });
}

export function updateCategory(id: number, payload: UpdateCategoryPayload): Promise<Category> {
  return apiRequest(`/api/v1/categories/${id}`, {
    method: "PUT",
    body: JSON.stringify(payload)
  });
}

export function deleteCategory(id: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/categories/${id}`, {
    method: "DELETE"
  });
}

export function reorderCategories(direction: Direction, ids: number[]): Promise<{ ok: boolean }> {
  return apiRequest("/api/v1/categories/reorder", {
    method: "PUT",
    body: JSON.stringify({ direction, ids })
  });
}

export function createAccount(payload: CreateAccountPayload): Promise<Account> {
  return apiRequest("/api/v1/accounts", {
    method: "POST",
    body: JSON.stringify(payload)
  });
}

export function updateAccount(id: number, payload: UpdateAccountPayload): Promise<Account> {
  return apiRequest(`/api/v1/accounts/${id}`, {
    method: "PUT",
    body: JSON.stringify(payload)
  });
}

export function deleteAccount(id: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/accounts/${id}`, {
    method: "DELETE"
  });
}

export function reorderAccounts(ids: number[]): Promise<{ ok: boolean }> {
  return apiRequest("/api/v1/accounts/reorder", {
    method: "PUT",
    body: JSON.stringify({ ids })
  });
}

export function fetchAPITokens(signal?: AbortSignal): Promise<APIToken[]> {
  return fetchItems("/api/v1/tokens", signal);
}

export function createAPIToken(name: string): Promise<CreatedAPIToken> {
  return apiRequest("/api/v1/tokens", {
    method: "POST",
    body: JSON.stringify({ name })
  });
}

export function revokeAPIToken(id: number): Promise<APIToken> {
  return apiRequest(`/api/v1/tokens/${id}/revoke`, {
    method: "POST"
  });
}

export function deleteAPIToken(id: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/tokens/${id}`, {
    method: "DELETE"
  });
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
  return apiRequest("/api/v1/offramp/workspace", signal ? { signal } : {});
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
  return apiRequest(
    `/api/v1/offramp/ledger-sync${buildQuery({
      channelCode: params.channelCode,
      accountId: params.accountId,
      period: params.period,
      startDate: params.startDate,
      endDate: params.endDate,
      includeTrips: params.includeTrips === undefined ? undefined : params.includeTrips ? "true" : "false"
    })}`,
    signal ? { signal } : {}
  );
}

export function updateOfframpSettings(monthlyFxLossAllowanceCny: string): Promise<OfframpSettings> {
  return apiRequest("/api/v1/offramp/settings", {
    method: "PUT",
    body: JSON.stringify({ monthlyFxLossAllowanceCny })
  });
}

export function saveOfframpChannel(payload: SaveOfframpChannelPayload, id?: number): Promise<OfframpChannel> {
  return apiRequest(id ? `/api/v1/offramp/channels/${id}` : "/api/v1/offramp/channels", {
    method: id ? "PUT" : "POST",
    body: JSON.stringify(payload)
  });
}

export function deleteOfframpChannel(id: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/offramp/channels/${id}`, { method: "DELETE" });
}

export function saveOfframpCashbackRule(
  payload: SaveOfframpCashbackRulePayload,
  id?: number
): Promise<OfframpCashbackRule> {
  return apiRequest(id ? `/api/v1/offramp/cashback-rules/${id}` : "/api/v1/offramp/cashback-rules", {
    method: id ? "PUT" : "POST",
    body: JSON.stringify(payload)
  });
}

export function deleteOfframpCashbackRule(id: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/offramp/cashback-rules/${id}`, { method: "DELETE" });
}

export function saveOfframpCostPeriod(payload: SaveOfframpCostPeriodPayload, id?: number): Promise<OfframpCostPeriod> {
  return apiRequest(id ? `/api/v1/offramp/cost-periods/${id}` : "/api/v1/offramp/cost-periods", {
    method: id ? "PUT" : "POST",
    body: JSON.stringify(payload)
  });
}

export function deleteOfframpCostPeriod(id: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/offramp/cost-periods/${id}`, { method: "DELETE" });
}

export function saveOfframpBatch(payload: SaveOfframpBatchPayload, id?: number): Promise<OfframpBatch> {
  return apiRequest(id ? `/api/v1/offramp/batches/${id}` : "/api/v1/offramp/batches", {
    method: id ? "PUT" : "POST",
    body: JSON.stringify(payload)
  });
}

export function deleteOfframpBatch(id: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/offramp/batches/${id}`, { method: "DELETE" });
}

export function saveOfframpHKDUsage(payload: SaveOfframpHKDUsagePayload, id?: number): Promise<OfframpHKDUsage> {
  return apiRequest(id ? `/api/v1/offramp/hkd-usages/${id}` : "/api/v1/offramp/hkd-usages", {
    method: id ? "PUT" : "POST",
    body: JSON.stringify(payload)
  });
}

export async function batchCreateOfframpHKDUsages(
  items: SaveOfframpHKDUsagePayload[]
): Promise<OfframpHKDUsage[]> {
  const res = await apiRequest<{ items: OfframpHKDUsage[] }>("/api/v1/offramp/hkd-usages/batch", {
    method: "POST",
    body: JSON.stringify({ items })
  });
  return res.items ?? [];
}

export function deleteOfframpHKDUsage(id: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/offramp/hkd-usages/${id}`, { method: "DELETE" });
}

export function saveOfframpUSDTUsage(payload: SaveOfframpUSDTUsagePayload, id?: number): Promise<OfframpUSDTUsage> {
  return apiRequest(id ? `/api/v1/offramp/usdt-usages/${id}` : "/api/v1/offramp/usdt-usages", {
    method: id ? "PUT" : "POST",
    body: JSON.stringify(payload)
  });
}

export async function batchCreateOfframpUSDTUsages(
  items: SaveOfframpUSDTUsagePayload[]
): Promise<OfframpUSDTUsage[]> {
  const res = await apiRequest<{ items: OfframpUSDTUsage[] }>("/api/v1/offramp/usdt-usages/batch", {
    method: "POST",
    body: JSON.stringify({ items })
  });
  return res.items ?? [];
}

export function deleteOfframpUSDTUsage(id: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/offramp/usdt-usages/${id}`, { method: "DELETE" });
}

export function saveOfframpReconciliation(
  payload: SaveOfframpReconciliationPayload,
  id?: number
): Promise<OfframpCashbackReconciliation> {
  return apiRequest(id ? `/api/v1/offramp/reconciliations/${id}` : "/api/v1/offramp/reconciliations", {
    method: id ? "PUT" : "POST",
    body: JSON.stringify(payload)
  });
}

export function deleteOfframpReconciliation(id: number): Promise<{ deleted: boolean }> {
  return apiRequest(`/api/v1/offramp/reconciliations/${id}`, { method: "DELETE" });
}
