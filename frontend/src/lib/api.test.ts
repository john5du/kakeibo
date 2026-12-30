import { describe, expect, it, spyOn } from "bun:test";
import {
  buildApiURL,
  downloadTransactionsCSV,
  fetchTransactions,
  resolveApiBase,
  setUnauthorizedHandler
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
