import { describe, expect, it } from "bun:test";
import {
  buildDuplicateBatchDateRouteKeys,
  checkBadgeVariant,
  closureBadgeVariant,
  deriveKrakenCurrency,
  deriveWiseOutCurrency,
  formatBatchLabel,
  formatBatchRefLabel,
  formatCashbackRatePct,
  formatCheckStatus,
  formatCostPeriodLabel,
  formatHKDUsageLabel,
  formatOfframpAlertLabel,
  formatQty,
  formatSignedPct,
  formatUSDTUsageLabel,
  generateNextBatchCode
} from "@/components/kakeibo/offramp/formatters";
import type { ComputedBatch, ComputedHKDUsage, ComputedUSDTUsage } from "@/lib/types";

describe("offramp status badge variants", () => {
  it("localizes successful checks without rewriting warnings or missing results", () => {
    expect(formatCheckStatus("OK")).toBe("正常");
    expect(formatCheckStatus("当日池余额不足")).toBe("当日池余额不足");
    expect(formatCheckStatus("")).toBe("");
  });

  it("maps structured closure status codes deterministically", () => {
    expect(closureBadgeVariant("closed")).toBe("success");
    expect(closureBadgeVariant("partial")).toBe("info");
    expect(closureBadgeVariant("in_transit")).toBe("warning");
    expect(closureBadgeVariant("not_arrived")).toBe("warning");
    expect(closureBadgeVariant("over_allocated")).toBe("destructive");
    expect(closureBadgeVariant("not_started")).toBe("secondary");
    expect(closureBadgeVariant("void")).toBe("secondary");
    expect(closureBadgeVariant(undefined)).toBe("secondary");
  });

  it("maps structured check status codes deterministically", () => {
    expect(checkBadgeVariant("ok")).toBe("success");
    expect(checkBadgeVariant("")).toBe("success");
    expect(checkBadgeVariant("planned_unexecuted")).toBe("secondary");
    expect(checkBadgeVariant("excluded")).toBe("secondary");
    expect(checkBadgeVariant("void")).toBe("secondary");
    expect(checkBadgeVariant("pending_audit")).toBe("warning");
    expect(checkBadgeVariant("planned_has_arrival")).toBe("warning");
    expect(checkBadgeVariant("in_transit")).toBe("warning");
    expect(checkBadgeVariant("error")).toBe("destructive");
  });
});

describe("offramp numeric formatters", () => {
  it("formats quantities, cashback percentages, and signed ratios", () => {
    expect(formatQty("1234.5", 4, 2)).toBe("1,234.50");
    expect(formatQty("1234.56789", 3, 2)).toBe("1,234.567");
    expect(formatCashbackRatePct("0.015000")).toBe("1.50%");
    expect(formatSignedPct("-1.82")).toBe("-1.82%");
    expect(formatSignedPct("2.34")).toBe("+2.34%");
    expect(formatSignedPct("0.00")).toBe("0.00%");
  });
});

describe("offramp readable display labels", () => {
  it("strips COST- prefix from cost period codes", () => {
    expect(formatCostPeriodLabel("COST-202612")).toBe("2026-12");
    expect(formatCostPeriodLabel("cost-202501")).toBe("2025-01");
    expect(formatCostPeriodLabel("2026-12")).toBe("2026-12");
    expect(formatCostPeriodLabel("")).toBe("—");
    expect(formatCostPeriodLabel(null)).toBe("—");
  });

  it("formats batch labels and disambiguates same-day same-route duplicates", () => {
    const b1 = { withdrawalDate: "2026-12-30", routeSource: "GBP路", startUsdt: "2000.00" };
    const b2 = { withdrawalDate: "2026-12-30", routeSource: "GBP路", startUsdt: "1500.00" };
    const b3 = { withdrawalDate: "2026-12-31", routeSource: "EUR路", startUsdt: "1000.00" };

    expect(formatBatchLabel(b1)).toBe("2026-12-30 · GBP路");
    expect(formatBatchLabel(b1, { includeAmount: true })).toBe("2026-12-30 · GBP路 · 2,000.00 USDT");

    const dupKeys = buildDuplicateBatchDateRouteKeys([b1, b2, b3]);
    expect(formatBatchRefLabel(b1, "WD-20261230-01", dupKeys)).toBe("2026-12-30 · GBP路 · 2,000.00 USDT");
    expect(formatBatchRefLabel(b3, "WD-20261231-01", dupKeys)).toBe("2026-12-31 · EUR路");
    expect(formatBatchRefLabel(undefined, "WD-20250618-01", dupKeys)).toBe("2025-06-18");
  });

  it("generates non-colliding sequential WD-YYYYMMDD-NN batch codes", () => {
    expect(generateNextBatchCode("2026-12-30", [])).toBe("WD-20261230-01");
    expect(
      generateNextBatchCode("2026-12-30", ["WD-20261230-01", "WD-20261229-05"])
    ).toBe("WD-20261230-02");
    expect(
      generateNextBatchCode("2026-12-30", ["WD-20261230-01", "WD-20261230-03"])
    ).toBe("WD-20261230-04");
    expect(generateNextBatchCode("invalid", [])).toBe("");
  });

  it("formats HKD/USDT usage labels and alert labels without spreadsheet codes", () => {
    expect(
      formatHKDUsageLabel({ periodInput: "2026-12", usageType: "card_spend", channelCode: "HSBC" })
    ).toBe("2026-12 · HSBC 刷卡消费");
    expect(
      formatHKDUsageLabel({ periodInput: "2026-12-30", usageType: "fx_to_cny", channelCode: "" })
    ).toBe("2026-12-30 · 换成 CNY");
    expect(
      formatHKDUsageLabel({ periodInput: "", usageType: "planned_fx", channelCode: "" })
    ).toBe("未填日期 · 计划换汇");
    expect(formatUSDTUsageLabel({ periodInput: "2026-12", channelCode: "ether.fi" })).toBe(
      "2026-12 · ether.fi"
    );

    const ws = {
      batches: [
        {
          batchCode: "WD-20261230-01",
          withdrawalDate: "2026-12-30",
          routeSource: "GBP路",
          startUsdt: "2000.00"
        } as ComputedBatch
      ],
      hkdUsages: [
        {
          usageCode: "HK-0001",
          periodInput: "2026-12",
          usageType: "card_spend",
          channelCode: "HSBC"
        } as ComputedHKDUsage
      ],
      usdtUsages: [
        {
          usageCode: "US-0001",
          periodInput: "2026-12",
          channelCode: "ether.fi"
        } as ComputedUSDTUsage
      ]
    };

    expect(formatOfframpAlertLabel({ source: "conservation", code: "COST-CHECK", message: "" }, ws)).toBe("成本守恒");
    expect(formatOfframpAlertLabel({ source: "cost_period", code: "COST-202612", message: "" }, ws)).toBe("成本池 · 2026-12");
    expect(formatOfframpAlertLabel({ source: "batch", code: "WD-20261230-01", message: "" }, ws)).toBe("出金批次 · 2026-12-30 · GBP路");
    expect(formatOfframpAlertLabel({ source: "hkd_usage", code: "HK-0001", message: "" }, ws)).toBe("HKD 去向 · 2026-12 · HSBC 刷卡消费");
    expect(formatOfframpAlertLabel({ source: "usdt_usage", code: "US-0001", message: "" }, ws)).toBe("USDT 直刷 · 2026-12 · ether.fi");
  });
});

describe("offramp currency derivation", () => {
  it("derives Kraken currency from explicit override or route source", () => {
    expect(deriveKrakenCurrency("GBP路", "  jpy ")).toBe("JPY");
    expect(deriveKrakenCurrency("EUR路", "usd")).toBe("USD");
    expect(deriveKrakenCurrency("GBP路", "")).toBe("GBP");
    expect(deriveKrakenCurrency("EUR路", null)).toBe("EUR");
    expect(deriveKrakenCurrency("ether.fi")).toBe("USD");
    expect(deriveKrakenCurrency("其他", "")).toBe("");
    expect(deriveKrakenCurrency(" GBP路 ", "   ")).toBe("GBP");
  });

  it("derives Wise out currency from route type", () => {
    expect(deriveWiseOutCurrency("to_hkd")).toBe("HKD");
    expect(deriveWiseOutCurrency("direct_cny")).toBe("CNY");
    expect(deriveWiseOutCurrency("direct_card_cny")).toBe("CNY");
  });
});
