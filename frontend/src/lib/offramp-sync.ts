import type {
  OfframpLedgerSyncPreview,
  OfframpLedgerSyncSegment,
  OfframpUsageScope
} from "@/lib/types";

export interface LedgerSyncQueryState {
  channelCode: string;
  accountOverride: string;
  includeTrips: boolean;
  useRange: boolean;
  periodInput: string;
  startDate: string;
  endDate: string;
}

export function buildLedgerSyncQueryKey(state: LedgerSyncQueryState): string {
  const scopePart = state.useRange
    ? `range:${state.startDate.trim()}~${state.endDate.trim()}`
    : `period:${state.periodInput.trim()}`;
  return [
    state.channelCode.trim(),
    state.accountOverride,
    state.includeTrips ? "1" : "0",
    scopePart
  ].join("|");
}

export function isLedgerSyncPreviewFresh(
  preview: OfframpLedgerSyncPreview | null,
  previewQueryKey: string | null,
  currentQueryKey: string
): boolean {
  return preview !== null && previewQueryKey !== null && previewQueryKey === currentQueryKey;
}

export function resolveSingleSyncSegment(
  preview: OfframpLedgerSyncPreview
): OfframpLedgerSyncSegment | null {
  if (preview.hasMultipleSegments || preview.segments.length !== 1) {
    return null;
  }
  return preview.segments[0];
}

export function formatSyncSegmentNote(
  segment: OfframpLedgerSyncSegment,
  includeRangeSuffix: boolean
): string {
  const tripSuffix = segment.tripExpenseCount > 0 ? `（含旅行 ${segment.tripExpenseCount} 笔）` : "";
  const rangeSuffix = includeRangeSuffix ? ` [${segment.startDate}~${segment.endDate}]` : "";
  return `记账本 ${segment.matchedCount} 笔${tripSuffix}${rangeSuffix}`;
}

export function defaultChannelCurrenciesForScope(scope: OfframpUsageScope): {
  currency: string;
  syncCurrencies: string;
} {
  if (scope === "usdt") {
    return { currency: "USDC", syncCurrencies: "USD,USDC,USDT" };
  }
  return { currency: "HKD", syncCurrencies: "HKD" };
}

const USD_STABLE_CURRENCIES = new Set(["USD", "USDC", "USDT"]);

export function validateChannelSyncCurrencies(
  scope: OfframpUsageScope,
  rawSyncCurrencies: string
): string | null {
  const tokens = rawSyncCurrencies
    .split(",")
    .map((part) => part.trim().toUpperCase())
    .filter(Boolean);
  if (tokens.length === 0) {
    return null;
  }
  if (scope === "hkd") {
    const invalid = tokens.find((c) => c !== "HKD");
    if (invalid) {
      return `HKD 消费池渠道的匹配币种仅支持 HKD（不支持 ${invalid}）`;
    }
    return null;
  }
  const invalid = tokens.find((c) => !USD_STABLE_CURRENCIES.has(c));
  if (invalid) {
    return `USDT/USDC 直刷渠道的匹配币种仅支持等值币种 USD,USDC,USDT（不支持 ${invalid}）`;
  }
  return null;
}
