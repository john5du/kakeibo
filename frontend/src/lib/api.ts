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
  OperationLogFilterParams,
  OperationLogListResult,
  RecurringRule,
  RecurringRulePayload,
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
  const base = resolveApiBase(envBase, locationPort);
  if (!base) return path;
  return `${base}${path}`;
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

async function apiRequest<T>(path: string, init: RequestInit = {}, tokenOverride?: string): Promise<T> {
  const token = (tokenOverride ?? getAdminToken()).trim();
  const headers = new Headers(init.headers);
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  if (init.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  const response = await fetch(buildApiURL(path), { ...init, headers });
  if (!response.ok) {
    let message = `请求失败（HTTP ${response.status}）`;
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
  return (await response.json()) as T;
}

async function apiDownload(path: string, fallbackFilename: string): Promise<string> {
  const token = getAdminToken().trim();
  const headers = new Headers();
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  const response = await fetch(buildApiURL(path), { headers });
  if (!response.ok) {
    let message = `导出失败（HTTP ${response.status}）`;
    try {
      const payload = (await response.json()) as { error?: string };
      if (payload?.error) message = payload.error;
    } catch {
      // ignore
    }
    throw new Error(message);
  }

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

export type AuthProbeResult =
  | { mode: "open"; meta: AuthVerifyResponse }
  | { mode: "protected" }
  | { mode: "error"; message: string };

export async function probeAPIAuth(): Promise<AuthProbeResult> {
  try {
    const response = await fetch(buildApiURL("/api/v1/auth/verify"));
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
  try {
    const response = await fetch(buildApiURL("/api/v1/auth/verify"), {
      headers: { Authorization: `Bearer ${token.trim()}` }
    });
    if (!response.ok) {
      return null;
    }
    return (await response.json()) as AuthVerifyResponse;
  } catch {
    return null;
  }
}

export async function fetchBootstrapData(meta: AuthVerifyResponse): Promise<BootstrapData> {
  const [settings, catResp, accResp] = await Promise.all([
    apiRequest<LedgerSettings>("/api/v1/settings"),
    apiRequest<{ items: Category[] }>("/api/v1/categories?includeInactive=true"),
    apiRequest<{ items: Account[] }>("/api/v1/accounts?includeInactive=true")
  ]);

  return {
    settings,
    categories: catResp.items ?? [],
    accounts: accResp.items ?? [],
    meta
  };
}

// --- Analytics ---

export function fetchYearlyAnalytics(year?: number): Promise<YearlyAnalytics> {
  return apiRequest<YearlyAnalytics>(`/api/v1/analytics/yearly${buildQuery({ year })}`);
}

export function fetchMonthlyAnalytics(year: number, month: number): Promise<MonthlyAnalytics> {
  return apiRequest<MonthlyAnalytics>(`/api/v1/analytics/monthly${buildQuery({ year, month })}`);
}

// --- Transactions ---

export function fetchTransactions(params: TransactionFilterParams = {}): Promise<TransactionListResult> {
  return apiRequest<TransactionListResult>(
    `/api/v1/transactions${buildQuery({
      year: params.year,
      month: params.month,
      startDate: params.startDate,
      endDate: params.endDate,
      direction: params.direction,
      categoryId: params.categoryId,
      accountId: params.accountId,
      currency: params.currency,
      q: params.q,
      sourceType: params.sourceType,
      page: params.page,
      pageSize: params.pageSize
    })}`
  );
}

export function createTransaction(payload: TransactionPayload): Promise<CreateTransactionResponse> {
  return apiRequest<CreateTransactionResponse>("/api/v1/transactions", {
    method: "POST",
    body: JSON.stringify(payload)
  });
}

export function updateTransaction(id: number, payload: TransactionPayload): Promise<Transaction> {
  return apiRequest<Transaction>(`/api/v1/transactions/${id}`, {
    method: "PUT",
    body: JSON.stringify(payload)
  });
}

export function deleteTransaction(id: number): Promise<{ deleted: boolean }> {
  return apiRequest<{ deleted: boolean }>(`/api/v1/transactions/${id}`, {
    method: "DELETE"
  });
}

export async function fetchNoteSuggestions(params: {
  q?: string;
  direction?: Direction;
  categoryId?: number;
  limit?: number;
}): Promise<NoteSuggestion[]> {
  const res = await apiRequest<{ items: NoteSuggestion[] }>(
    `/api/v1/transactions/note-suggestions${buildQuery(params)}`
  );
  return res.items ?? [];
}

// --- Monthly recurring transactions ---

export async function fetchRecurringRules(): Promise<RecurringRule[]> {
  const result = await apiRequest<{ items: RecurringRule[] }>("/api/v1/recurring-rules");
  return result.items;
}

export function saveRecurringRule(payload: RecurringRulePayload, id?: number): Promise<RecurringRule> {
  return apiRequest<RecurringRule>(id ? `/api/v1/recurring-rules/${id}` : "/api/v1/recurring-rules", {
    method: id ? "PUT" : "POST",
    body: JSON.stringify(payload)
  });
}

export function deleteRecurringRule(id: number): Promise<{ deleted: boolean }> {
  return apiRequest<{ deleted: boolean }>(`/api/v1/recurring-rules/${id}`, { method: "DELETE" });
}

// --- Trips ---

export async function fetchTrips(): Promise<TripSummary[]> {
  const res = await apiRequest<{ items: TripSummary[] }>("/api/v1/trips");
  return res.items ?? [];
}

export function fetchTripDetail(tripId: number, order: "asc" | "desc" = "desc"): Promise<TripDetail> {
  return apiRequest<TripDetail>(`/api/v1/trips/${tripId}${buildQuery({ order })}`);
}

export function createTrip(payload: { name: string; note?: string }): Promise<TripSummary> {
  return apiRequest<TripSummary>("/api/v1/trips", {
    method: "POST",
    body: JSON.stringify(payload)
  });
}

export function updateTrip(tripId: number, payload: { name?: string; note?: string }): Promise<TripSummary> {
  return apiRequest<TripSummary>(`/api/v1/trips/${tripId}`, {
    method: "PUT",
    body: JSON.stringify(payload)
  });
}

export function deleteTrip(tripId: number, force = false): Promise<{ deleted: boolean }> {
  return apiRequest<{ deleted: boolean }>(`/api/v1/trips/${tripId}${buildQuery({ force: force ? "true" : undefined })}`, {
    method: "DELETE"
  });
}

export function createTripExpense(tripId: number, payload: TripExpensePayload): Promise<TripExpense> {
  return apiRequest<TripExpense>(`/api/v1/trips/${tripId}/expenses`, {
    method: "POST",
    body: JSON.stringify(payload)
  });
}

export function updateTripExpense(
  tripId: number,
  expenseId: number,
  payload: TripExpensePayload
): Promise<TripExpense> {
  return apiRequest<TripExpense>(`/api/v1/trips/${tripId}/expenses/${expenseId}`, {
    method: "PUT",
    body: JSON.stringify(payload)
  });
}

export function deleteTripExpense(tripId: number, expenseId: number): Promise<{ deleted: boolean }> {
  return apiRequest<{ deleted: boolean }>(`/api/v1/trips/${tripId}/expenses/${expenseId}`, {
    method: "DELETE"
  });
}

export function settleTrip(tripId: number, payload: SettleTripPayload): Promise<TripDetail> {
  return apiRequest<TripDetail>(`/api/v1/trips/${tripId}/settle`, {
    method: "POST",
    body: JSON.stringify(payload)
  });
}

export function unsettleTrip(tripId: number): Promise<TripDetail> {
  return apiRequest<TripDetail>(`/api/v1/trips/${tripId}/unsettle`, {
    method: "POST"
  });
}

// --- Settings, Categories, Accounts, API Tokens ---

export function updateSettings(payload: UpdateSettingsPayload): Promise<LedgerSettings> {
  return apiRequest<LedgerSettings>("/api/v1/settings", {
    method: "PUT",
    body: JSON.stringify(payload)
  });
}

export function createCategory(payload: CreateCategoryPayload): Promise<Category> {
  return apiRequest<Category>("/api/v1/categories", {
    method: "POST",
    body: JSON.stringify(payload)
  });
}

export function updateCategory(id: number, payload: UpdateCategoryPayload): Promise<Category> {
  return apiRequest<Category>(`/api/v1/categories/${id}`, {
    method: "PUT",
    body: JSON.stringify(payload)
  });
}

export function deleteCategory(id: number): Promise<{ deleted: boolean }> {
  return apiRequest<{ deleted: boolean }>(`/api/v1/categories/${id}`, {
    method: "DELETE"
  });
}

export function reorderCategories(direction: Direction, ids: number[]): Promise<{ ok: boolean }> {
  return apiRequest<{ ok: boolean }>("/api/v1/categories/reorder", {
    method: "PUT",
    body: JSON.stringify({ direction, ids })
  });
}

export function createAccount(payload: CreateAccountPayload): Promise<Account> {
  return apiRequest<Account>("/api/v1/accounts", {
    method: "POST",
    body: JSON.stringify(payload)
  });
}

export function updateAccount(id: number, payload: UpdateAccountPayload): Promise<Account> {
  return apiRequest<Account>(`/api/v1/accounts/${id}`, {
    method: "PUT",
    body: JSON.stringify(payload)
  });
}

export function deleteAccount(id: number): Promise<{ deleted: boolean }> {
  return apiRequest<{ deleted: boolean }>(`/api/v1/accounts/${id}`, {
    method: "DELETE"
  });
}

export function reorderAccounts(ids: number[]): Promise<{ ok: boolean }> {
  return apiRequest<{ ok: boolean }>("/api/v1/accounts/reorder", {
    method: "PUT",
    body: JSON.stringify({ ids })
  });
}

export async function fetchAPITokens(): Promise<APIToken[]> {
  const res = await apiRequest<{ items: APIToken[] }>("/api/v1/tokens");
  return res.items ?? [];
}

export function createAPIToken(name: string): Promise<CreatedAPIToken> {
  return apiRequest<CreatedAPIToken>("/api/v1/tokens", {
    method: "POST",
    body: JSON.stringify({ name })
  });
}

export function revokeAPIToken(id: number): Promise<APIToken> {
  return apiRequest<APIToken>(`/api/v1/tokens/${id}/revoke`, {
    method: "POST"
  });
}

export function deleteAPIToken(id: number): Promise<{ deleted: boolean }> {
  return apiRequest<{ deleted: boolean }>(`/api/v1/tokens/${id}`, {
    method: "DELETE"
  });
}

// --- Operation Logs ---

export function fetchOperationLogs(params: OperationLogFilterParams = {}): Promise<OperationLogListResult> {
  return apiRequest<OperationLogListResult>(
    `/api/v1/operation-logs${buildQuery({
      source: params.source,
      resourceType: params.resourceType,
      action: params.action,
      startDate: params.startDate,
      endDate: params.endDate,
      q: params.q,
      page: params.page,
      pageSize: params.pageSize
    })}`
  );
}

// --- Exports ---

export function downloadTransactionsCSV(params: TransactionFilterParams = {}): Promise<string> {
  const qs = buildQuery({
    year: params.year,
    month: params.month,
    startDate: params.startDate,
    endDate: params.endDate,
    direction: params.direction,
    categoryId: params.categoryId,
    accountId: params.accountId,
    currency: params.currency,
    q: params.q,
    sourceType: params.sourceType
  });
  return apiDownload(`/api/v1/export/csv${qs}`, "kakeibo-transactions.csv");
}

export function downloadFullBackupJSON(): Promise<string> {
  return apiDownload("/api/v1/export/json", "kakeibo-backup.json");
}
