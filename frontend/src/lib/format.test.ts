import { describe, expect, it } from "bun:test";
import { buildApiURL, resolveApiBase } from "@/lib/api";
import {
  calculateSplitReimbursementCents,
  calculateTrackedDays,
  formatCentsToDecimal,
  formatCNY,
  formatForeign,
  formatImpliedRate,
  fromDateTimeLocalValue,
  parseDecimalToCents
} from "@/lib/format";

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

describe("formatForeign & exact decimal cents", () => {
  it("formats foreign currency with trimmed trailing zeros down to 2 decimals", () => {
    expect(formatForeign("6.8800", "USD")).toBe("6.88 USD");
    expect(formatForeign("19.3825", "usd")).toBe("19.3825 USD");
    expect(formatForeign("1200", "HKD")).toBe("1,200.00 HKD");
  });

  it("parses and formats exact cents without floating drift", () => {
    expect(parseDecimalToCents("123.45")).toBe(12345);
    expect(parseDecimalToCents("45.5")).toBe(4550);
    expect(parseDecimalToCents("0")).toBe(0);
    expect(parseDecimalToCents("12.345")).toBeNull();
    expect(formatCentsToDecimal(12345)).toBe("123.45");
    expect(formatCentsToDecimal(-505)).toBe("-5.05");
  });

  it("computes equal split reimbursement accurately", () => {
    // 2 people, I cover 1 share -> other returns half
    expect(calculateSplitReimbursementCents(100000, 2, 1)).toBe(50000);
    // 3 people, I cover 1 share -> others return 2/3 rounded half-up
    expect(calculateSplitReimbursementCents(10000, 3, 1)).toBe(6667);
    // Invalid input
    expect(calculateSplitReimbursementCents(10000, 2, 3)).toBeNull();
  });

  it("computes implied exchange rate", () => {
    expect(formatImpliedRate("72.40", "10", "USD")).toBe("1 USD ≈ ¥7.24");
    expect(formatImpliedRate("48.50", "1000", "JPY")).toBe("1 JPY ≈ ¥0.0485");
    expect(formatImpliedRate("0", "10", "USD")).toBeNull();
  });

  it("converts datetime-local values to API timestamp strings", () => {
    expect(fromDateTimeLocalValue("2026-12-29T14:30")).toBe("2026-12-29 14:30:00");
    expect(fromDateTimeLocalValue("2026-12-29T14:30:15")).toBe("2026-12-29 14:30:15");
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
