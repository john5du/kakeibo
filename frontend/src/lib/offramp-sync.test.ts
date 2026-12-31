import { describe, expect, test } from "bun:test";
import {
  buildLedgerSyncQueryKey,
  defaultChannelCurrenciesForScope,
  findMatchingHKDUsage,
  findMatchingUSDTUsage,
  formatSyncSegmentNote,
  isLedgerSyncPreviewFresh,
  parsePeriodMonthAndDate,
  planMonthlyChannelSync,
  resolveCashbackTierIdx,
  resolveSingleSyncSegment,
  validateChannelSyncCurrencies
} from "@/lib/offramp-sync";
import type {
  ComputedHKDUsage,
  ComputedUSDTUsage,
  OfframpCashbackRule,
  OfframpChannel,
  OfframpLedgerSyncPreview
} from "@/lib/types";

function makePreview(overrides: Partial<OfframpLedgerSyncPreview> = {}): OfframpLedgerSyncPreview {
  return {
    channelCode: "ether.fi",
    accountId: 1,
    accountName: "ether.fi",
    startDate: "2026-12-01",
    endDate: "2026-12-31",
    includeTrips: true,
    expectedCurrencies: ["USD", "USDC", "USDT"],
    matchedCount: 2,
    mainLedgerCount: 2,
    tripExpenseCount: 0,
    matchedCnyTotal: "1400.00",
    matchedForeignTotal: "200.00",
    unmatchedCount: 0,
    unmatchedCnyTotal: "0.00",
    items: [],
    unmatchedItems: [],
    segments: [
      {
        periodInput: "2026-12",
        startDate: "2026-12-01",
        endDate: "2026-12-31",
        monthKey: "2026-12",
        cashbackRate: "0.030000",
        rateEffectiveDate: "2026-09-01",
        matchedCount: 2,
        mainLedgerCount: 2,
        tripExpenseCount: 0,
        matchedCnyTotal: "1400.00",
        matchedForeignTotal: "200.00",
        items: []
      }
    ],
    hasMultipleSegments: false,
    crossesMonth: false,
    crossesRateChange: false,
    ...overrides
  };
}

describe("offramp ledger sync guards", () => {
  test("invalidates preview whenever any sync filter condition changes", () => {
    const baseState = {
      channelCode: "ether.fi",
      accountOverride: "auto",
      includeTrips: true,
      useRange: true,
      periodInput: "2026-12",
      startDate: "2026-12-01",
      endDate: "2026-12-31"
    };
    const fetchedKey = buildLedgerSyncQueryKey(baseState);
    const preview = makePreview();

    expect(isLedgerSyncPreviewFresh(preview, fetchedKey, fetchedKey)).toBe(true);

    // Changing endDate without re-fetching must invalidate the old preview
    const changedEndDateKey = buildLedgerSyncQueryKey({ ...baseState, endDate: "2026-12-14" });
    expect(changedEndDateKey).not.toBe(fetchedKey);
    expect(isLedgerSyncPreviewFresh(preview, fetchedKey, changedEndDateKey)).toBe(false);

    // Changing channel, account, includeTrips, or range toggle must also invalidate
    expect(buildLedgerSyncQueryKey({ ...baseState, channelCode: "RedotPay" })).not.toBe(fetchedKey);
    expect(buildLedgerSyncQueryKey({ ...baseState, accountOverride: "2" })).not.toBe(fetchedKey);
    expect(buildLedgerSyncQueryKey({ ...baseState, includeTrips: false })).not.toBe(fetchedKey);
    expect(buildLedgerSyncQueryKey({ ...baseState, useRange: false })).not.toBe(fetchedKey);
  });

  test("blocks single-row fill when preview spans multiple rate or month segments", () => {
    const multiPreview = makePreview({
      hasMultipleSegments: true,
      crossesRateChange: true,
      segments: [
        {
          periodInput: "2026-12-14",
          startDate: "2026-12-01",
          endDate: "2026-12-14",
          monthKey: "2026-12",
          cashbackRate: "0.030000",
          matchedCount: 1,
          mainLedgerCount: 1,
          tripExpenseCount: 0,
          matchedCnyTotal: "700.00",
          matchedForeignTotal: "100.00",
          items: []
        },
        {
          periodInput: "2026-12-31",
          startDate: "2026-12-15",
          endDate: "2026-12-31",
          monthKey: "2026-12",
          cashbackRate: "0.020000",
          matchedCount: 1,
          mainLedgerCount: 1,
          tripExpenseCount: 0,
          matchedCnyTotal: "700.00",
          matchedForeignTotal: "100.00",
          items: []
        }
      ]
    });

    expect(resolveSingleSyncSegment(multiPreview)).toBeNull();
    expect(formatSyncSegmentNote(multiPreview.segments[0], true)).toContain("2026-12-01~2026-12-14");

    const singlePreview = makePreview();
    expect(resolveSingleSyncSegment(singlePreview)?.periodInput).toBe("2026-12");
  });

  test("syncs default currencies by scope and rejects mixed non-equivalent currencies", () => {
    expect(defaultChannelCurrenciesForScope("hkd")).toEqual({ currency: "HKD", syncCurrencies: "HKD" });
    expect(defaultChannelCurrenciesForScope("usdt")).toEqual({
      currency: "USDC",
      syncCurrencies: "USD,USDC,USDT"
    });

    expect(validateChannelSyncCurrencies("hkd", "HKD")).toBeNull();
    expect(validateChannelSyncCurrencies("hkd", "HKD,USD")).not.toBeNull();
    expect(validateChannelSyncCurrencies("usdt", "USD,USDC,USDT")).toBeNull();
    expect(validateChannelSyncCurrencies("usdt", "HKD")).not.toBeNull();
  });
});

function makeUSDTUsage(overrides: Partial<ComputedUSDTUsage> = {}): ComputedUSDTUsage {
  return {
    id: 1,
    seqNo: 1,
    periodInput: "2026-12",
    channelCode: "ether.fi",
    spendCny: "700.00",
    feeCny: "0.00",
    grossUsdc: "100.000",
    note: "",
    createdAt: "2026-12-01T00:00:00Z",
    updatedAt: "2026-12-01T00:00:00Z",
    usageCode: "US-0001",
    pricingPeriodCode: "COST-202611",
    consumeDate: "2026-12-31",
    monthKey: "2026-12",
    isCashbackRateLocked: false,
    checkStatusCode: "ok",
    checkStatus: "OK",
    needsAttention: false,
    ...overrides
  };
}

function makeHKDUsage(overrides: Partial<ComputedHKDUsage> = {}): ComputedHKDUsage {
  return {
    id: 1,
    seqNo: 1,
    entryMode: "auto",
    periodInput: "2026-12",
    usageType: "card_spend",
    channelCode: "HSBC",
    usedHkd: "1000.00",
    spendCny: "920.00",
    feeCny: "0.00",
    pinnedBatchCode: "",
    pinnedSplits: [],
    note: "",
    auditNote: "",
    createdAt: "2026-12-01T00:00:00Z",
    updatedAt: "2026-12-01T00:00:00Z",
    usageCode: "HK-0001",
    settlementDate: "2026-12-31",
    monthKey: "2026-12",
    isCashbackRateLocked: false,
    splitCount: 1,
    checkStatusCode: "ok",
    checkStatus: "OK",
    needsAttention: false,
    allocations: [],
    ...overrides
  };
}

describe("same-month and same-tier usage matching", () => {
  const rules: OfframpCashbackRule[] = [
    { id: 1, channelCode: "ether.fi", effectiveDate: "2026-09-01", rate: "0.030000", note: "", createdAt: "" },
    { id: 2, channelCode: "ether.fi", effectiveDate: "2026-12-15", rate: "0.020000", note: "", createdAt: "" },
    { id: 3, channelCode: "HSBC", effectiveDate: "2025-01-01", rate: "0.004000", note: "", createdAt: "" }
  ];

  test("parses YYYY-MM and YYYY-MM-DD strictly including leap years", () => {
    expect(parsePeriodMonthAndDate(" 2024-02 ")).toEqual({ monthKey: "2024-02", dateStr: "2024-02-29" });
    expect(parsePeriodMonthAndDate("2026-02")).toEqual({ monthKey: "2026-02", dateStr: "2026-02-28" });
    expect(parsePeriodMonthAndDate("2026-12-14")).toEqual({ monthKey: "2026-12", dateStr: "2026-12-14" });
    expect(parsePeriodMonthAndDate("2026-02-29")).toBeNull();
    expect(parsePeriodMonthAndDate("2026-13")).toBeNull();
    expect(parsePeriodMonthAndDate("bad")).toBeNull();
  });

  test("resolves cashback tier index per channel and date", () => {
    expect(resolveCashbackTierIdx(rules, "ether.fi", "2026-08-31")).toBe(0);
    expect(resolveCashbackTierIdx(rules, "ether.fi", "2026-12-14")).toBe(1);
    expect(resolveCashbackTierIdx(rules, "ether.fi", "2026-12-15")).toBe(2);
    expect(resolveCashbackTierIdx(rules, "onchain", "2026-12-31")).toBe(0);
  });

  test("matches USDT usages by channel, month, and tier (including 0-rule channels)", () => {
    const usages = [
      makeUSDTUsage({ id: 10, channelCode: "ether.fi", periodInput: "2026-12-14", consumeDate: "2026-12-14", monthKey: "2026-12" }),
      makeUSDTUsage({ id: 11, channelCode: "ether.fi", periodInput: "2026-12-31", consumeDate: "2026-12-31", monthKey: "2026-12" }),
      makeUSDTUsage({ id: 12, channelCode: "onchain", periodInput: "2026-12-10", consumeDate: "2026-12-10", monthKey: "2026-12" })
    ];

    // Mid-month split: tier 1 and tier 2 must resolve independently
    expect(findMatchingUSDTUsage(usages, rules, "ether.fi", "2026-12-05")?.id).toBe(10);
    expect(findMatchingUSDTUsage(usages, rules, "ether.fi", "2026-12")?.id).toBe(11);
    // 0-rule channel: YYYY-MM matches an existing YYYY-MM-DD row at tier 0
    expect(findMatchingUSDTUsage(usages, rules, "onchain", "2026-12")?.id).toBe(12);
    expect(findMatchingUSDTUsage(usages, rules, "onchain", "2026-11")).toBeNull();

    // Ambiguous duplicate rows return null instead of overwriting blindly
    const dupes = [
      ...usages,
      makeUSDTUsage({ id: 13, channelCode: "onchain", periodInput: "2026-12-20", consumeDate: "2026-12-20", monthKey: "2026-12" })
    ];
    expect(findMatchingUSDTUsage(dupes, rules, "onchain", "2026-12")).toBeNull();
  });

  test("matches HKD usages only for auto card_spend entries", () => {
    const usages = [
      makeHKDUsage({ id: 20, entryMode: "auto", usageType: "card_spend", channelCode: "HSBC", periodInput: "2026-12-15", settlementDate: "2026-12-15" }),
      makeHKDUsage({ id: 21, entryMode: "pinned", usageType: "card_spend", channelCode: "ZA", periodInput: "2026-12" }),
      makeHKDUsage({ id: 22, entryMode: "pending_audit", usageType: "card_spend", channelCode: "ZA", periodInput: "2026-12" }),
      makeHKDUsage({ id: 23, entryMode: "excluded", usageType: "card_spend", channelCode: "ZA", periodInput: "2026-12" }),
      makeHKDUsage({ id: 24, entryMode: "auto", usageType: "fx_to_cny", channelCode: "ZA", periodInput: "2026-12" }),
      makeHKDUsage({ id: 25, entryMode: "auto", usageType: "planned_fx", channelCode: "ZA", periodInput: "2026-12" })
    ];

    expect(
      findMatchingHKDUsage(usages, rules, { entryMode: "auto", usageType: "card_spend", channelCode: "HSBC", periodInput: "2026-12" })?.id
    ).toBe(20);
    expect(
      findMatchingHKDUsage(usages, rules, { entryMode: "auto", usageType: "card_spend", channelCode: "ZA", periodInput: "2026-12" })
    ).toBeNull();
    expect(
      findMatchingHKDUsage(usages, rules, { entryMode: "pinned", usageType: "card_spend", channelCode: "HSBC", periodInput: "2026-12" })
    ).toBeNull();
    expect(
      findMatchingHKDUsage(usages, rules, { entryMode: "auto", usageType: "fx_to_cny", channelCode: "HSBC", periodInput: "2026-12" })
    ).toBeNull();
    expect(
      findMatchingHKDUsage(usages, rules, { entryMode: "auto", usageType: "planned_fx", channelCode: "HSBC", periodInput: "2026-12" })
    ).toBeNull();
  });
});

function makeChannel(overrides: Partial<OfframpChannel> = {}): OfframpChannel {
  return {
    id: 1,
    code: "ether.fi",
    name: "ether.fi",
    usageScope: "usdt",
    currency: "USDC",
    syncCurrencies: "USD,USDC,USDT",
    accountId: 1,
    accountName: "ether.fi",
    sortOrder: 10,
    isActive: true,
    createdAt: "2026-01-01T00:00:00Z",
    ...overrides
  };
}

describe("planMonthlyChannelSync", () => {
  const rules: OfframpCashbackRule[] = [
    { id: 1, channelCode: "ether.fi", effectiveDate: "2026-01-01", rate: "0.030000", note: "", createdAt: "" },
    { id: 2, channelCode: "HSBC", effectiveDate: "2026-01-01", rate: "0.004000", note: "", createdAt: "" }
  ];

  test("skips channels with zero matched transactions even if unmatched items exist", () => {
    const ch = makeChannel({ code: "onchain", name: "USDT 链上", currency: "USDT" });
    const plan = planMonthlyChannelSync({
      channel: ch,
      preview: makePreview({
        channelCode: "onchain",
        matchedCount: 0,
        mainLedgerCount: 0,
        matchedCnyTotal: "0.00",
        matchedForeignTotal: "0.00",
        unmatchedCount: 2,
        unmatchedCnyTotal: "100.00",
        segments: []
      }),
      cashbackRules: rules,
      usdtUsages: [],
      hkdUsages: []
    });

    expect(plan.status).toBe("empty");
    expect(plan.items).toHaveLength(0);
    expect(plan.unmatchedCount).toBe(2);
    expect(plan.unmatchedCnyTotal).toBe("100.00");
  });

  test("plans create, unchanged, and update (preserving locked cashback rate)", () => {
    const eth = makeChannel();
    const createPlan = planMonthlyChannelSync({
      channel: eth,
      preview: makePreview(),
      cashbackRules: rules,
      usdtUsages: [],
      hkdUsages: []
    });
    expect(createPlan.status).toBe("actionable");
    expect(createPlan.items[0].action).toBe("create");

    const unchangedPlan = planMonthlyChannelSync({
      channel: eth,
      preview: makePreview(),
      cashbackRules: rules,
      usdtUsages: [
        makeUSDTUsage({
          id: 5,
          periodInput: "2026-12",
          spendCny: "1400.00",
          feeCny: "0.00",
          grossUsdc: "200.000",
          ledgerTxCount: 2
        })
      ],
      hkdUsages: []
    });
    expect(unchangedPlan.status).toBe("unchanged");
    expect(unchangedPlan.items[0].action).toBe("unchanged");

    const updatePlan = planMonthlyChannelSync({
      channel: eth,
      preview: makePreview(),
      cashbackRules: rules,
      usdtUsages: [
        makeUSDTUsage({
          id: 5,
          periodInput: "2026-12",
          spendCny: "1200.00",
          feeCny: "0.00",
          grossUsdc: "170.000",
          ledgerTxCount: 1,
          lockedCashbackRate: "0.025000",
          isCashbackRateLocked: true
        })
      ],
      hkdUsages: []
    });
    expect(updatePlan.status).toBe("actionable");
    expect(updatePlan.items[0].action).toBe("update");
    expect(updatePlan.items[0].existingId).toBe(5);
    expect(updatePlan.items[0].existingLockedCashbackRate).toBe("0.025000");
    expect(updatePlan.items[0].existingIsRateLocked).toBe(true);
  });

  test("protects HKD pinned records and flags duplicate conflicts", () => {
    const hsbc = makeChannel({
      id: 2,
      code: "HSBC",
      name: "HSBC",
      usageScope: "hkd",
      currency: "HKD",
      syncCurrencies: "HKD"
    });
    const pinnedPlan = planMonthlyChannelSync({
      channel: hsbc,
      preview: makePreview({ channelCode: "HSBC", expectedCurrencies: ["HKD"] }),
      cashbackRules: rules,
      usdtUsages: [],
      hkdUsages: [
        makeHKDUsage({
          id: 30,
          entryMode: "pinned",
          usageType: "card_spend",
          channelCode: "HSBC",
          periodInput: "2026-12"
        })
      ]
    });
    expect(pinnedPlan.status).toBe("blocked");
    expect(pinnedPlan.items[0].action).toBe("skip_pinned");

    const conflictPlan = planMonthlyChannelSync({
      channel: hsbc,
      preview: makePreview({ channelCode: "HSBC", expectedCurrencies: ["HKD"] }),
      cashbackRules: rules,
      usdtUsages: [],
      hkdUsages: [
        makeHKDUsage({ id: 31, channelCode: "HSBC", periodInput: "2026-12-10", settlementDate: "2026-12-10" }),
        makeHKDUsage({ id: 32, channelCode: "HSBC", periodInput: "2026-12-20", settlementDate: "2026-12-20" })
      ]
    });
    expect(conflictPlan.status).toBe("blocked");
    expect(conflictPlan.items[0].action).toBe("conflict");
  });
});
