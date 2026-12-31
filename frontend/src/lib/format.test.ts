import { describe, expect, it } from "bun:test";
import {
  calculateAccountFeeCents,
  calculateSplitReimbursementCents,
  entryAmountError,
  feeRateToPercentInput,
  formatAccountFeeBadge,
  formatCentsToDecimal,
  formatCNY,
  formatCompactCNYAxis,
  formatDateTimeWithSeconds,
  formatFeeRatePercent,
  formatForeign,
  formatForeignUnitsToDecimal,
  formatFullDateTime,
  formatImpliedRate,
  formatShortDateTime,
  fromDateTimeLocalValue,
  getMonthGroupKey,
  grossSpendWithFee,
  hasPaymentFee,
  ledgerToday,
  MAX_ENTRY_UNITS,
  maxCNYLength,
  normalizeDecimal,
  parseDecimalToCents,
  parseDecimalToForeignUnits,
  parseFeeRateToScaled,
  setLedgerTimezone,
  settlementAmountError,
  splitTransactionFee,
  toDateTimeLocalValue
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

  it("includes signs, separators and cents when sizing a group of totals", () => {
    expect(maxCNYLength("2", "-9999999999.99", "10.00")).toBe("-¥9,999,999,999.99".length);
    expect(maxCNYLength("0", "0.1")).toBe("¥0.00".length);
  });
});

describe("entryAmountError", () => {
  it("uses column limits for writes while allowing larger totals", () => {
    expect(entryAmountError("9,999,999,999.99", "99,999,999.9999")).toBeNull();
    expect(entryAmountError("10000000000.00")?.field).toBe("cny");
    expect(entryAmountError("1", "100000000.0000")?.field).toBe("foreign");
    expect(parseDecimalToCents("10000000000.00")).toBe(MAX_ENTRY_UNITS + 1);
    expect(parseDecimalToForeignUnits("100000000.0000")).toBe(MAX_ENTRY_UNITS + 1);
    expect(entryAmountError(".30", ".00010", ".010")).toBeNull();
    expect(entryAmountError("12.34001")?.field).toBe("cny");
    expect(entryAmountError("12", "0.00001")?.field).toBe("foreign");
    expect(normalizeDecimal("-.50")).toBe("-0.50");
    expect(normalizeDecimal(".")).toBeNull();
  });

  it("validates both persisted settlement amounts independently of the sum", () => {
    expect(settlementAmountError(MAX_ENTRY_UNITS + 1, 1)).toBeNull();
    expect(settlementAmountError(MAX_ENTRY_UNITS + 1, 0)).toContain("入主账");
    expect(settlementAmountError(MAX_ENTRY_UNITS + 1, MAX_ENTRY_UNITS + 1)).toContain("返还");
    expect(settlementAmountError(null, 0)).not.toBeNull();
    expect(settlementAmountError(0, 0)).toBeNull();
    expect(settlementAmountError(20, 21)).toContain("总花费");
    expect(settlementAmountError(20, -1)).not.toBeNull();
    expect(settlementAmountError(20, null)).not.toBeNull();
  });

  it("rejects invalid precision and non-positive values in the correct field", () => {
    expect(entryAmountError("0")?.field).toBe("cny");
    expect(entryAmountError("12.123")?.field).toBe("cny");
    expect(entryAmountError("12.34", "-1")?.field).toBe("foreign");
    expect(entryAmountError("12.34", "1.12345")?.field).toBe("foreign");
    expect(entryAmountError("12.34", "", "-1")?.field).toBe("fee");
    expect(entryAmountError("12.34", "", "12.34")?.field).toBe("fee");
    expect(entryAmountError("12.34", "", "1.234")?.field).toBe("fee");
    expect(entryAmountError("908.46", "126.50", "26.46")).toBeNull();
    expect(entryAmountError("12.34", "")).toBeNull();
    expect(entryAmountError("1,234.50", "0.0001")).toBeNull();
  });
});

describe("account fee helpers", () => {
  it("parses and formats fee rates accurately without floating drift", () => {
    expect(parseFeeRateToScaled("")).toBe(0);
    expect(parseFeeRateToScaled("3%")).toBe(30_000);
    expect(parseFeeRateToScaled("0.03")).toBe(30_000);
    expect(parseFeeRateToScaled("1.5%")).toBe(15_000);
    expect(parseFeeRateToScaled("100%")).toBeNull();
    expect(parseFeeRateToScaled("-1%")).toBeNull();
    expect(parseFeeRateToScaled("1.23456%")).toBeNull();

    expect(formatFeeRatePercent("0.030000")).toBe("3%");
    expect(formatFeeRatePercent("0.015000")).toBe("1.5%");
    expect(feeRateToPercentInput("0.030000")).toBe("3");
    expect(feeRateToPercentInput("0.000000")).toBe("");
    expect(formatAccountFeeBadge({ feeEnabled: true, feeRate: "0.030000", feeThresholdCny: "200.00" })).toBe(">¥200 收 3%");
    expect(formatAccountFeeBadge({ feeEnabled: true, feeRate: "0.015000", feeThresholdCny: "0.00" })).toBe("手续费 1.5%");
    expect(formatAccountFeeBadge({ feeEnabled: false, feeRate: "0.030000", feeThresholdCny: "200.00" })).toBeNull();
  });

  it("reverse-calculates actual price + fee from total paid matching backend math", () => {
    const uCard = { feeEnabled: true, feeRate: "0.030000", feeThresholdCny: "200.00" };
    // User example: 882.00 + 3% (26.46) = 908.46
    expect(calculateAccountFeeCents(90846, uCard)).toEqual({ feeCents: 2646, actualCents: 88200 });
    // Threshold boundaries
    expect(calculateAccountFeeCents(20000, uCard)).toEqual({ feeCents: 0, actualCents: 20000 });
    expect(calculateAccountFeeCents(20600, uCard)).toEqual({ feeCents: 0, actualCents: 20600 });
    expect(calculateAccountFeeCents(20601, uCard)).toEqual({ feeCents: 600, actualCents: 20001 });
    // Zero threshold charges fee on all positive amounts
    expect(calculateAccountFeeCents(10000, { feeEnabled: true, feeRate: "0.030000", feeThresholdCny: "0.00" })).toEqual({
      feeCents: 291,
      actualCents: 9709
    });
    expect(calculateAccountFeeCents(90846, { ...uCard, feeEnabled: false })).toEqual({ feeCents: 0, actualCents: 90846 });
  });

  it("splits transaction amount and fee cleanly", () => {
    expect(splitTransactionFee("908.46", "26.46")).toEqual({
      totalCents: 90846,
      feeCents: 2646,
      actualCents: 88200,
      hasFee: true,
      actualCny: "882.00",
      feeCny: "26.46"
    });
    expect(splitTransactionFee("100.00", "0.00")?.hasFee).toBe(false);
    expect(splitTransactionFee("100.00", "100.00")).toBeNull();
  });
});

describe("formatCompactCNYAxis", () => {
  it("keeps small ticks distinct and uses Chinese units for large scales", () => {
    expect(formatCompactCNYAxis(0)).toBe("¥0");
    expect(formatCompactCNYAxis(0.25)).toBe("¥0.25");
    expect(formatCompactCNYAxis(5000)).toBe("¥5000");
    expect(formatCompactCNYAxis(12500)).toBe("¥1.25万");
    expect(formatCompactCNYAxis(250000000)).toBe("¥2.5亿");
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
    expect(parseDecimalToCents("+00012.")).toBe(1200);
    expect(parseDecimalToCents("90071992547409.91")).toBe(Number.MAX_SAFE_INTEGER);
    expect(parseDecimalToCents("90071992547409.92")).toBeNull();
    expect(formatCentsToDecimal(12345)).toBe("123.45");
    expect(formatCentsToDecimal(-505)).toBe("-5.05");
  });

  it("parses and formats exact foreign 4-decimal units without floating drift", () => {
    expect(parseDecimalToForeignUnits("6.88")).toBe(68800);
    expect(parseDecimalToForeignUnits("0.1234")).toBe(1234);
    expect(parseDecimalToForeignUnits("1,234.5678")).toBe(12345678);
    expect(parseDecimalToForeignUnits("-5.05")).toBe(-50500);
    expect(parseDecimalToForeignUnits("0")).toBe(0);
    expect(parseDecimalToForeignUnits("1.12345")).toBeNull();
    expect(parseDecimalToForeignUnits("12,50")).toBeNull();

    // 13.505 + 26.495 === 40.00 exactly
    const sum = (parseDecimalToForeignUnits("13.505") ?? 0) + (parseDecimalToForeignUnits("26.495") ?? 0);
    expect(formatForeignUnitsToDecimal(sum)).toBe("40.00");
    expect(formatForeignUnitsToDecimal(1234)).toBe("0.1234");
    expect(formatForeignUnitsToDecimal(123450)).toBe("12.345");
    expect(formatForeignUnitsToDecimal(-50500)).toBe("-5.05");
    expect(formatForeignUnitsToDecimal(-0)).toBe("0.00");
  });

  it("only accepts commas in complete thousands groups", () => {
    expect(parseDecimalToCents("1,234.56")).toBe(123456);
    expect(parseDecimalToCents("-1,234,567.89")).toBe(-123456789);
    expect(normalizeDecimal("1,234.5678")).toBe("1234.5678");
    for (const raw of ["12,50", "1,,2", "1,23,456", "1234,567", ",123", "123,", "1.2,345", "1,234.5,6"]) {
      expect(parseDecimalToCents(raw)).toBeNull();
      expect(normalizeDecimal(raw)).toBeNull();
    }
  });

  it("computes equal split reimbursement accurately", () => {
    // 2 people, I cover 1 share -> other returns half
    expect(calculateSplitReimbursementCents(100000, 2, 1)).toBe(50000);
    // 3 people, I cover 1 share -> others return 2/3 rounded half-up
    expect(calculateSplitReimbursementCents(10000, 3, 1)).toBe(6667);
    // Invalid input
    expect(calculateSplitReimbursementCents(10000, 2, 3)).toBeNull();
    expect(calculateSplitReimbursementCents(1, 2, 1)).toBe(1);
    expect(calculateSplitReimbursementCents(101, 3, 1.5)).toBe(51);
    expect(calculateSplitReimbursementCents(999_999_998_666, 9999, 7.5)).toBe(999_249_923_659);
    expect(calculateSplitReimbursementCents(100, 2, 0)).toBe(100);
    expect(calculateSplitReimbursementCents(100, 2.5, 1)).toBeNull();
    expect(calculateSplitReimbursementCents(100, 3, 0.3)).toBeNull();
    expect(calculateSplitReimbursementCents(1.5, 3, 1)).toBeNull();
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

describe("ledger timezone", () => {
  it("groups and edits a New Year transaction in the ledger timezone", () => {
    const original = "2025-12-31T16:30:42.123456Z";
    expect(ledgerToday(new Date(original))).toEqual({ year: 2026, month: 1, day: 1 });
    expect(getMonthGroupKey(original)).toBe("2026-01");
    expect(formatShortDateTime(original)).toBe("01-01 00:30");
    expect(formatFullDateTime(original)).toBe("2026-01-01 00:30");
    expect(formatDateTimeWithSeconds(original)).toBe("2026-01-01 00:30:42");
    const value = toDateTimeLocalValue(original);
    expect(value).toBe("2026-01-01T00:30");
    expect(fromDateTimeLocalValue(value, original)).toBe(original);
    expect(fromDateTimeLocalValue("2026-01-01T01:00", original)).toBe("2026-01-01 01:00:00");
  });

  it("uses the configured timezone and preserves both instants of a repeated DST minute", () => {
    setLedgerTimezone("America/New_York");
    try {
      expect(getMonthGroupKey("2026-01-01T00:30:00+08:00")).toBe("2025-12");
      for (const offset of ["-04:00", "-05:00"]) {
        const original = "2026-11-01T01:30:17" + offset;
        expect(toDateTimeLocalValue(original)).toBe("2026-11-01T01:30");
        expect(fromDateTimeLocalValue("2026-11-01T01:30", original)).toBe(original);
      }
    } finally {
      setLedgerTimezone();
    }
  });
});

it("only previews a gross payment for positive, cent-precise fees and principal", () => {
  expect(grossSpendWithFee("0.10", "0.20")).toBe("0.30");
  for (const fee of ["", "0", "-0.01", "0.001", "bad"]) {
    expect(hasPaymentFee(fee)).toBe(false);
    expect(grossSpendWithFee("1.00", fee)).toBeNull();
  }
  expect(hasPaymentFee("0.01")).toBe(true);
  expect(grossSpendWithFee("0", "0.01")).toBeNull();
});
