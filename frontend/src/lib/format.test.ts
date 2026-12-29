import { describe, expect, it } from "bun:test";
import { buildApiURL, resolveApiBase } from "@/lib/api";
import { calculateTrackedDays, formatCNY } from "@/lib/format";

describe("formatCNY", () => {
  it("formats exact decimal strings with thousand separators", () => {
    expect(formatCNY("0")).toBe("¥0.00");
    expect(formatCNY("45.5")).toBe("¥45.50");
    expect(formatCNY("1234567.89")).toBe("¥1,234,567.89");
    expect(formatCNY("-8944.89")).toBe("-¥8,944.89");
    expect(formatCNY("320.1", { signed: true })).toBe("+¥320.10");
    expect(formatCNY("99.95", { symbol: false })).toBe("99.95");
  });
});

describe("calculateTrackedDays", () => {
  it("computes non-negative elapsed days", () => {
    expect(calculateTrackedDays("2025-10-15", new Date(2025, 9, 15))).toBe(0);
    expect(calculateTrackedDays("2025-10-15", new Date(2025, 9, 25))).toBe(10);
    expect(calculateTrackedDays("2026-12-31", new Date(2026, 0, 1))).toBe(0);
  });
});

describe("resolveApiBase", () => {
  it("resolves dev backend URL on port 3310 and respects explicit override", () => {
    expect(resolveApiBase("", "3310")).toBe("http://localhost:9310");
    expect(resolveApiBase("", "9310")).toBe("");
    expect(resolveApiBase("https://ledger.example.com/", "3310")).toBe("https://ledger.example.com");
    expect(buildApiURL("/api/health", "", "3310")).toBe("http://localhost:9310/api/health");
    expect(buildApiURL("/api/health", "", "9310")).toBe("/api/health");
  });
});
