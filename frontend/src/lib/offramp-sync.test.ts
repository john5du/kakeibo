import { describe, expect, test } from "bun:test";
import {
  buildLedgerSyncQueryKey,
  defaultChannelCurrenciesForScope,
  formatSyncSegmentNote,
  isLedgerSyncPreviewFresh,
  resolveSingleSyncSegment,
  validateChannelSyncCurrencies
} from "@/lib/offramp-sync";
import type { OfframpLedgerSyncPreview } from "@/lib/types";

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
