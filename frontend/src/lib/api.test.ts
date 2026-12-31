import { describe, expect, it, spyOn } from "bun:test";
import {
  buildApiURL,
  deleteOfframpCostPeriod,
  downloadTransactionsCSV,
  fetchBootstrapData,
  fetchOfframpLedgerSync,
  fetchTransactions,
  probeAPIAuth,
  resolveApiBase,
  saveOfframpCostPeriod,
  setUnauthorizedHandler,
  validateAdminToken
} from "@/lib/api";

describe("resolveApiBase", () => {
  it("resolves dev backend URL on port 3310 and respects explicit override", () => {
    expect(resolveApiBase("", "3310")).toBe("http://localhost:9310");
    expect(resolveApiBase("", "9310")).toBe("");
    expect(resolveApiBase("https://ledger.example.com/", "3310")).toBe("https://ledger.example.com");
    expect(buildApiURL("/api/health", "", "3310")).toBe("http://localhost:9310/api/health");
    expect(buildApiURL("/api/health", "", "9310")).toBe("/api/health");
  });
});

it("uses the same filters for CSV and transaction requests, with pagination only on the list", async () => {
  const request = spyOn(globalThis, "fetch")
    .mockResolvedValueOnce(Response.json({ error: "筛选条件无效" }, { status: 400 }))
    .mockResolvedValueOnce(new Response("unavailable", { status: 503 }));
  try {
    const filters = { q: "午餐 & 咖啡", currency: "", sourceType: "recurring", page: 2, pageSize: 50 } as const;
    await expect(fetchTransactions(filters)).rejects.toThrow("筛选条件无效");
    await expect(downloadTransactionsCSV(filters)).rejects.toThrow("导出失败（HTTP 503）");
    const [list, csv] = request.mock.calls.map(([url]) => new URL(String(url), "http://localhost"));
    const expected = { q: filters.q, sourceType: filters.sourceType };
    expect(Object.fromEntries(list.searchParams)).toEqual({ ...expected, page: "2", pageSize: "50" });
    expect(Object.fromEntries(csv.searchParams)).toEqual(expected);
  } finally {
    request.mockRestore();
  }
});

it("shows connection guidance for network failures and preserves request cancellation", async () => {
  const abort = new DOMException("cancelled", "AbortError");
  const request = spyOn(globalThis, "fetch")
    .mockRejectedValueOnce(new TypeError("Failed to fetch"))
    .mockRejectedValueOnce(new TypeError("Load failed"))
    .mockRejectedValueOnce(abort);
  try {
    await expect(fetchTransactions({})).rejects.toThrow("请检查网络连接");
    expect(await probeAPIAuth()).toMatchObject({ mode: "error", message: expect.stringContaining("请检查网络连接") });
    await expect(fetchTransactions({})).rejects.toBe(abort);
  } finally {
    request.mockRestore();
  }
});

it("distinguishes an invalid key from a server or connection failure at sign-in", async () => {
  const request = spyOn(globalThis, "fetch")
    .mockResolvedValueOnce(new Response(null, { status: 401 }))
    .mockResolvedValueOnce(new Response(null, { status: 503 }))
    .mockRejectedValueOnce(new TypeError("Load failed"));
  try {
    expect(await validateAdminToken("invalid")).toBeNull();
    await expect(validateAdminToken("test")).rejects.toThrow("HTTP 503");
    await expect(validateAdminToken("test")).rejects.toThrow("请检查网络连接");
  } finally {
    request.mockRestore();
  }
});

it("invokes unauthorized handler on 401 responses", async () => {
  let triggered = 0;
  setUnauthorizedHandler(() => {
    triggered += 1;
  });
  const request = spyOn(globalThis, "fetch").mockResolvedValueOnce(
    Response.json({ error: "unauthorized" }, { status: 401 })
  );
  try {
    await expect(fetchTransactions({})).rejects.toThrow("unauthorized");
    expect(triggered).toBe(1);
  } finally {
    setUnauthorizedHandler(null);
    request.mockRestore();
  }
});

it("loads settings and dictionaries without fetching reports or travel history", async () => {
  const request = spyOn(globalThis, "fetch")
    .mockResolvedValueOnce(Response.json({ availableYears: [2026, 2024] }))
    .mockResolvedValueOnce(Response.json({ items: [{ id: 4 }] }))
    .mockResolvedValueOnce(Response.json({ items: [{ id: 8 }] }));
  try {
    const { signal } = new AbortController();
    const data = await fetchBootstrapData(signal);
    expect(request.mock.calls.map(([path]) => path)).toEqual([
      "/api/v1/settings",
      "/api/v1/categories?includeInactive=true",
      "/api/v1/accounts?includeInactive=true"
    ]);
    expect(request.mock.calls.every(([, init]) => init?.signal === signal)).toBe(true);
    expect(data.settings.availableYears).toEqual([2026, 2024]);
    expect(data.categories[0].id).toBe(4);
    expect(data.accounts[0].id).toBe(8);
  } finally {
    request.mockRestore();
  }
});

it("ignores a late 401 after the view has cancelled its request", async () => {
  let triggered = false;
  setUnauthorizedHandler(() => { triggered = true; });
  const request = spyOn(globalThis, "fetch").mockResolvedValueOnce(
    Response.json({ error: "unauthorized" }, { status: 401 })
  );
  try {
    const controller = new AbortController();
    const pending = fetchTransactions({}, controller.signal);
    controller.abort();
    await expect(pending).rejects.toThrow("unauthorized");
    expect(triggered).toBe(false);
  } finally {
    setUnauthorizedHandler(null);
    request.mockRestore();
  }
});

it("routes resource writes by id and preserves explicit false in sync previews", async () => {
  const request = spyOn(globalThis, "fetch");
  for (let i = 0; i < 4; i++) request.mockResolvedValueOnce(Response.json({}));
  try {
    const payload = { periodCode: "2026-05", investedCny: "7.01", purchasedUsdt: "1.0000", note: "" };
    await saveOfframpCostPeriod(payload);
    await saveOfframpCostPeriod(payload, 42);
    await deleteOfframpCostPeriod(42);
    const { signal } = new AbortController();
    await fetchOfframpLedgerSync({ channelCode: "card", includeTrips: false }, signal);

    const path = "/api/v1/offramp/cost-periods";
    expect(request.mock.calls.map(([url, init]) => [url, init?.method, init?.body])).toEqual([
      [path, "POST", JSON.stringify(payload)],
      [path + "/42", "PUT", JSON.stringify(payload)],
      [path + "/42", "DELETE", undefined],
      ["/api/v1/offramp/ledger-sync?channelCode=card&includeTrips=false", undefined, undefined]
    ]);
    expect(request.mock.calls[3][1]?.signal).toBe(signal);
  } finally {
    request.mockRestore();
  }
});
