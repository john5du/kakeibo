import { getAdminToken } from "@/lib/admin-token";
import type { Account, AuthVerifyResponse, BootstrapData, Category, LedgerSettings } from "@/lib/types";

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
