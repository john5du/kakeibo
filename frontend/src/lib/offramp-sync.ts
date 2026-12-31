import { daysInMonth } from "@/lib/entry";
import { feeRateToPercentInput, parseDecimalToCents, parseDecimalToForeignUnits } from "@/lib/format";
import type {
  ComputedHKDUsage,
  ComputedUSDTUsage,
  OfframpCashbackRule,
  OfframpChannel,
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

// A locked 0% rate is distinct from an unlocked rate.
export function cashbackRateInput(rate?: string | null): string {
  return rate ? feeRateToPercentInput(rate) || "0" : "";
}

export function lockedRatePayload(percent: string): string | null {
  const trimmed = percent.trim();
  return trimmed ? trimmed + "%" : null;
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
  const match = /^(\d{4})-(\d{2})(?:-(\d{2}))?$/.exec(trimmed);
  if (!match) return null;
  const year = Number(match[1]);
  const month = Number(match[2]);
  if (year < 1 || month < 1 || month > 12) return null;
  const lastDay = daysInMonth(year, month);
  const day = match[3] === undefined ? lastDay : Number(match[3]);
  if (day < 1 || day > lastDay) return null;
  const monthKey = trimmed.slice(0, 7);
  return { monthKey, dateStr: `${monthKey}-${String(day).padStart(2, "0")}` };
}

export function resolveCashbackTierIdx(
  rules: OfframpCashbackRule[],
  channelCode: string,
  dateStr: string
): number {
  if (!channelCode || !dateStr) return 0;
  // Each effective rule advances the tier, regardless of the order in the workspace.
  let tier = 0;
  for (const rule of rules) {
    if (rule.channelCode === channelCode && rule.effectiveDate <= dateStr) tier++;
  }
  return tier;
}

type SyncUsage = ComputedHKDUsage | ComputedUSDTUsage;

function matchingUsages<T extends SyncUsage>(
  usages: T[],
  rules: OfframpCashbackRule[],
  code: string,
  periodInput: string,
  includePinned = false
): T[] | null {
  const period = parsePeriodMonthAndDate(periodInput);
  if (!period) return null;
  if (!code) return [];
  const tier = resolveCashbackTierIdx(rules, code, period.dateStr);
  return usages.filter((usage) => {
    if (usage.channelCode !== code || usage.monthKey !== period.monthKey) return false;
    let date: string;
    if ("entryMode" in usage) {
      if (usage.usageType !== "card_spend") return false;
      if (usage.entryMode !== "auto" && !(includePinned && usage.entryMode === "pinned")) return false;
      date = usage.settlementDate;
    } else {
      date = usage.consumeDate;
    }
    return date !== "" && resolveCashbackTierIdx(rules, code, date) === tier;
  });
}

export function findMatchingUSDTUsage(
  usages: ComputedUSDTUsage[],
  rules: OfframpCashbackRule[],
  channelCode: string,
  periodInput: string
): ComputedUSDTUsage | null {
  const matches = matchingUsages(usages, rules, channelCode.trim(), periodInput);
  return matches?.length === 1 ? matches[0] : null;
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
  const matches = matchingUsages(usages, rules, opts.channelCode.trim(), opts.periodInput);
  return matches?.length === 1 ? matches[0] : null;
}

export type MonthlySyncItemAction = "create" | "update" | "unchanged" | "conflict" | "skip_pinned";

export interface MonthlySyncPlanItem {
  key: string;
  channel: OfframpChannel;
  currency: string;
  segment: OfframpLedgerSyncSegment;
  action: MonthlySyncItemAction;
  existingId?: number;
  existingSpendCny?: string;
  existingFeeCny?: string;
  existingForeign?: string;
  existingLockedCashbackRate?: string | null;
  existingIsRateLocked?: boolean;
  existingAuditNote?: string;
  note: string;
  reason?: string;
}

export interface MonthlyChannelSyncPlan {
  status: "empty" | "actionable" | "unchanged" | "blocked";
  items: MonthlySyncPlanItem[];
  unmatchedCount: number;
  unmatchedCnyTotal: string;
}

export function isSyncActionable(item: MonthlySyncPlanItem): boolean {
  return item.action === "create" || item.action === "update";
}

function sameAmount(
  a: string | null | undefined,
  b: string | null | undefined,
  parse = parseDecimalToCents
): boolean {
  const units = parse(a ?? "0");
  return units !== null && units === parse(b ?? "0");
}

export function planMonthlyChannelSync(input: {
  channel: OfframpChannel;
  preview: OfframpLedgerSyncPreview;
  cashbackRules: OfframpCashbackRule[];
  usdtUsages: ComputedUSDTUsage[];
  hkdUsages: ComputedHKDUsage[];
}): MonthlyChannelSyncPlan {
  const { channel, preview, cashbackRules, usdtUsages, hkdUsages } = input;
  const currency = channel.currency.trim().toUpperCase() || defaultChannelCurrenciesForScope(channel.usageScope).currency;
  const usages: SyncUsage[] = channel.usageScope === "usdt" ? usdtUsages : hkdUsages;
  const segments = preview.matchedCount === 0 ? [] : preview.segments.filter((seg) => seg.matchedCount > 0);

  const items = segments.map((segment, index): MonthlySyncPlanItem => {
    const item = {
      key: `${channel.usageScope}:${channel.code}:${segment.periodInput}:${index}`,
      channel,
      currency,
      segment,
      note: formatSyncSegmentNote(segment, segments.length > 1)
    };
    // Include pinned records in the monthly plan so they block automatic overwrites.
    const matches = matchingUsages(usages, cashbackRules, channel.code, segment.periodInput, true);
    if (!matches) {
      return { ...item, action: "conflict", reason: `日期格式无效：${segment.periodInput}` };
    }
    if (matches.length > 1) {
      return { ...item, action: "conflict", reason: "同月同档存在多条记录，请先手动合并" };
    }
    if (matches.length === 0) return { ...item, action: "create" };

    const existing = matches[0];
    const previous = {
      existingId: existing.id,
      existingSpendCny: existing.spendCny ?? "0.00",
      existingFeeCny: existing.feeCny,
      existingForeign: "entryMode" in existing ? existing.usedHkd ?? "0.00" : existing.grossUsdc
    };
    if ("entryMode" in existing && existing.entryMode === "pinned") {
      return { ...item, ...previous, action: "skip_pinned", reason: "已有原批次手工分摊记录，跳过自动覆盖" };
    }
    const unchanged =
      existing.periodInput === segment.periodInput &&
      sameAmount(existing.spendCny, segment.matchedCnyTotal) &&
      sameAmount(existing.feeCny, segment.matchedFeeCnyTotal) &&
      sameAmount(previous.existingForeign, segment.matchedForeignTotal, parseDecimalToForeignUnits) &&
      existing.ledgerTxCount === segment.matchedCount;
    return {
      ...item,
      ...previous,
      action: unchanged ? "unchanged" : "update",
      existingLockedCashbackRate: existing.lockedCashbackRate ?? null,
      existingIsRateLocked: existing.isCashbackRateLocked,
      existingAuditNote: "auditNote" in existing ? existing.auditNote : undefined
    };
  });

  let status: MonthlyChannelSyncPlan["status"] = "unchanged";
  if (items.length === 0) {
    status = "empty";
  } else if (items.some(isSyncActionable)) {
    status = "actionable";
  } else if (items.some((it) => it.action === "conflict" || it.action === "skip_pinned")) {
    status = "blocked";
  }

  return { status, items, unmatchedCount: preview.unmatchedCount, unmatchedCnyTotal: preview.unmatchedCnyTotal };
}
