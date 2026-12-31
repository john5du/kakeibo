import { daysInMonth } from "@/lib/entry";
import type {
  ComputedHKDUsage,
  ComputedUSDTUsage,
  OfframpCashbackRule,
  OfframpHKDEntryMode,
  OfframpHKDUsageType,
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
      return `HKD 池渠道的匹配币种仅支持 HKD（不支持 ${invalid}）`;
    }
    return null;
  }
  const invalid = tokens.find((c) => !USD_STABLE_CURRENCIES.has(c));
  if (invalid) {
    return `USDT 直刷渠道的匹配币种仅支持等值币种 USD,USDC,USDT（不支持 ${invalid}）`;
  }
  return null;
}

export function parsePeriodMonthAndDate(raw: string): { dateStr: string; monthKey: string } | null {
  const trimmed = raw.trim();
  const monthMatch = /^(\d{4})-(\d{2})$/.exec(trimmed);
  if (monthMatch) {
    const year = Number(monthMatch[1]);
    const month = Number(monthMatch[2]);
    if (!Number.isInteger(year) || year < 1 || month < 1 || month > 12) return null;
    const lastDay = daysInMonth(year, month);
    return {
      monthKey: trimmed,
      dateStr: `${trimmed}-${String(lastDay).padStart(2, "0")}`
    };
  }
  const dateMatch = /^(\d{4})-(\d{2})-(\d{2})$/.exec(trimmed);
  if (dateMatch) {
    const year = Number(dateMatch[1]);
    const month = Number(dateMatch[2]);
    const day = Number(dateMatch[3]);
    if (!Number.isInteger(year) || year < 1 || month < 1 || month > 12) return null;
    const maxDay = daysInMonth(year, month);
    if (day < 1 || day > maxDay) return null;
    return {
      monthKey: `${dateMatch[1]}-${dateMatch[2]}`,
      dateStr: trimmed
    };
  }
  return null;
}

export function resolveCashbackTierIdx(
  rules: OfframpCashbackRule[],
  channelCode: string,
  dateStr: string
): number {
  if (!channelCode || !dateStr) return 0;
  const chRules = rules
    .filter((r) => r.channelCode === channelCode)
    .sort((a, b) => {
      if (a.effectiveDate !== b.effectiveDate) {
        return a.effectiveDate.localeCompare(b.effectiveDate);
      }
      return a.id - b.id;
    });
  let tierIdx = 0;
  for (let i = 0; i < chRules.length; i += 1) {
    if (chRules[i].effectiveDate <= dateStr) {
      tierIdx = i + 1;
    }
  }
  return tierIdx;
}

export function findMatchingUSDTUsage(
  usages: ComputedUSDTUsage[],
  rules: OfframpCashbackRule[],
  channelCode: string,
  periodInput: string
): ComputedUSDTUsage | null {
  const code = channelCode.trim();
  if (!code) return null;
  const parsed = parsePeriodMonthAndDate(periodInput);
  if (!parsed) return null;
  const targetTier = resolveCashbackTierIdx(rules, code, parsed.dateStr);
  const matches = usages.filter(
    (u) =>
      u.channelCode === code &&
      u.monthKey === parsed.monthKey &&
      u.consumeDate !== "" &&
      resolveCashbackTierIdx(rules, u.channelCode, u.consumeDate) === targetTier
  );
  return matches.length === 1 ? matches[0] : null;
}

export function findMatchingHKDUsage(
  usages: ComputedHKDUsage[],
  rules: OfframpCashbackRule[],
  opts: {
    entryMode: OfframpHKDEntryMode;
    usageType: OfframpHKDUsageType;
    channelCode: string;
    periodInput: string;
  }
): ComputedHKDUsage | null {
  if (opts.usageType !== "card_spend" || opts.entryMode !== "auto") return null;
  const code = opts.channelCode.trim();
  if (!code) return null;
  const parsed = parsePeriodMonthAndDate(opts.periodInput);
  if (!parsed) return null;
  const targetTier = resolveCashbackTierIdx(rules, code, parsed.dateStr);
  const matches = usages.filter(
    (u) =>
      u.usageType === "card_spend" &&
      u.entryMode === "auto" &&
      u.channelCode === code &&
      u.monthKey === parsed.monthKey &&
      u.settlementDate !== "" &&
      resolveCashbackTierIdx(rules, u.channelCode, u.settlementDate) === targetTier
  );
  return matches.length === 1 ? matches[0] : null;
}
