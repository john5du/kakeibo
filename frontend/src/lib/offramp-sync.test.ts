import { describe, expect, spyOn, test } from "bun:test";
import {
  buildLedgerSyncQueryKey,
  cashbackRateInput,
  defaultChannelCurrenciesForScope,
  findMatchingHKDUsage,
  findMatchingUSDTUsage,
  formatSyncSegmentNote,
  isLedgerSyncPreviewFresh,
  lockedRatePayload,
  parsePeriodMonthAndDate,
  planMonthlyChannelSync,
  resolveCashbackTierIdx,
  resolveSingleSyncSegment,
  validateChannelSyncCurrencies
} from "@/lib/offramp-sync";
import { saveMonthlySync, saveUsageSegments } from "@/lib/offramp-sync-save";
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
    const unordered = [{ ...rules[1], id: 4 }, rules[2], rules[1], rules[0]];
    expect(resolveCashbackTierIdx(unordered, "ether.fi", "2026-12-14")).toBe(1);
    expect(resolveCashbackTierIdx(unordered, "ether.fi", "2026-12-15")).toBe(3);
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

  test("compares HKD fees and four-place amounts while preserving audit details", () => {
    const preview = makePreview({ channelCode: "HSBC" });
    const [segment] = preview.segments;
    const existing = makeHKDUsage({
      usedHkd: "200.0000", spendCny: "1400", ledgerTxCount: 2,
      auditNote: "已核对", isCashbackRateLocked: true, lockedCashbackRate: "0.005000"
    });
    const plan = () => planMonthlyChannelSync({
      channel: makeChannel({ code: "HSBC", usageScope: "hkd", currency: "" }),
      preview, cashbackRules: rules, usdtUsages: [],
      hkdUsages: [
        existing,
        makeHKDUsage({ entryMode: "pending_audit" }),
        makeHKDUsage({ entryMode: "excluded" }),
        makeHKDUsage({ usageType: "fx_to_cny" })
      ]
    });
    expect(plan().status).toBe("unchanged");
    segment.matchedForeignTotal = "200.0001";
    expect(plan().items[0].action).toBe("update");
    segment.matchedForeignTotal = "200.00";
    segment.matchedFeeCnyTotal = "0.01";
    expect(plan().items[0]).toMatchObject({
      action: "update", currency: "HKD", existingAuditNote: "已核对",
      existingIsRateLocked: true, existingLockedCashbackRate: "0.005000"
    });
    preview.segments.push({ ...segment, periodInput: "2026-12-32" });
    expect(plan().status).toBe("actionable");
    expect(plan().items[1].action).toBe("conflict");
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

describe("offramp sync writes", () => {
  test("distinguishes an explicit zero lock from no lock", () => {
    expect(lockedRatePayload(cashbackRateInput("0.000000"))).toBe("0%");
    expect(lockedRatePayload(cashbackRateInput(null))).toBeNull();
    expect(lockedRatePayload(cashbackRateInput("0.012345"))).toBe("1.2345%");
  });

  test("saves both pools in order and omits protected rows", async () => {
    const preview = makePreview();
    preview.segments[0].matchedFeeCnyTotal = "0.25";
    const plan = (channel: OfframpChannel, hkdUsages: ComputedHKDUsage[], usdtUsages: ComputedUSDTUsage[]) =>
      planMonthlyChannelSync({ channel, preview, cashbackRules: [], hkdUsages, usdtUsages }).items[0];
    const hkd = makeChannel({ code: "HSBC", usageScope: "hkd" });
    const usdt = makeChannel();
    const items = [
      plan(hkd, [], []),
      plan(hkd, [makeHKDUsage({ id: 9, auditNote: "核对", lockedCashbackRate: "0.000000" })], []),
      plan(hkd, [makeHKDUsage({ entryMode: "pinned" })], []),
      plan(usdt, [], []),
      plan(usdt, [], [makeUSDTUsage({ id: 5, lockedCashbackRate: "0.010000" })])
    ];
    const request = spyOn(globalThis, "fetch");
    try {
      for (let i = 0; i < 4; i++) request.mockResolvedValueOnce(Response.json({}));
      expect(await saveMonthlySync(items)).toEqual({ created: 2, updated: 2 });
      expect(request.mock.calls.map(([url, init]) => [url, init?.method])).toEqual([
        ["/api/v1/offramp/usdt-usages/5", "PUT"],
        ["/api/v1/offramp/usdt-usages/batch", "POST"],
        ["/api/v1/offramp/hkd-usages/9", "PUT"],
        ["/api/v1/offramp/hkd-usages/batch", "POST"]
      ]);
      const [usdUpdate, usdCreate, hkdUpdate, hkdCreate] =
        request.mock.calls.map(([, init]) => JSON.parse(String(init?.body)));
      for (const payload of [usdUpdate, usdCreate.items[0], hkdUpdate, hkdCreate.items[0]]) {
        expect(payload).toMatchObject({ spendCny: "1400.00", feeCny: "0.25", ledgerTxCount: 2, markLedgerSynced: true });
      }
      expect(usdUpdate).toMatchObject({ grossUsdc: "200.00", lockedCashbackRate: "0.010000" });
      expect(hkdUpdate).toMatchObject({ usedHkd: "200.00", lockedCashbackRate: "0.000000", auditNote: "核对" });
      expect(hkdCreate.items[0]).toMatchObject({ entryMode: "auto", usageType: "card_spend", pinnedSplits: [] });
    } finally {
      request.mockRestore();
    }
  });

  test("updates each matching id only once when saving multiple segments", async () => {
    const [segment] = makePreview().segments;
    const request = spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(Response.json({}))
      .mockResolvedValueOnce(Response.json({ items: [] }));
    try {
      await saveUsageSegments({
        scope: "hkd", channelCode: "HSBC", existingUsages: [makeHKDUsage()], cashbackRules: [],
        segments: [{ ...segment, periodInput: "2026-12-12" }, segment],
        lockedCashbackRate: " 2.5 ", note: "自定义", lastAutoNote: "", auditNote: " 已核对 "
      });
      expect(request.mock.calls.map(([url]) => url)).toEqual([
        "/api/v1/offramp/hkd-usages/1", "/api/v1/offramp/hkd-usages/batch"
      ]);
      const { items } = JSON.parse(String(request.mock.calls[1][1]?.body));
      expect(items).toHaveLength(1);
      expect(items[0]).toMatchObject({
        lockedCashbackRate: "2.5%", feeCny: "0.00", auditNote: "已核对",
        note: "自定义 · 记账本 2 笔 [2026-12-01~2026-12-31]"
      });
    } finally {
      request.mockRestore();
    }
  });
});
