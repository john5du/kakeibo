import { daysInMonth } from "@/lib/entry";
import { parseDecimalToCents, parseDecimalToForeignUnits } from "@/lib/format";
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

export type MonthlySyncItemAction = "create" | "update" | "unchanged" | "conflict" | "skip_pinned";

export interface MonthlySyncPlanItem {
  key: string;
  channel: OfframpChannel;
  currency: string;
  segment: OfframpLedgerSyncSegment;
  action: MonthlySyncItemAction;
  existingId?: number;
  existingPeriodInput?: string;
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
  channel: OfframpChannel;
  status: "empty" | "actionable" | "unchanged" | "blocked";
  items: MonthlySyncPlanItem[];
  unmatchedCount: number;
  unmatchedCnyTotal: string;
}

function sameCents(a: string | null | undefined, b: string | null | undefined): boolean {
  const ca = parseDecimalToCents(a ?? "0");
  const cb = parseDecimalToCents(b ?? "0");
  return ca !== null && cb !== null && ca === cb;
}

function sameForeignUnits(a: string | null | undefined, b: string | null | undefined): boolean {
  const ua = parseDecimalToForeignUnits(a ?? "0");
  const ub = parseDecimalToForeignUnits(b ?? "0");
  return ua !== null && ub !== null && ua === ub;
}

export function planMonthlyChannelSync(input: {
  channel: OfframpChannel;
  preview: OfframpLedgerSyncPreview;
  cashbackRules: OfframpCashbackRule[];
  usdtUsages: ComputedUSDTUsage[];
  hkdUsages: ComputedHKDUsage[];
}): MonthlyChannelSyncPlan {
  const { channel, preview, cashbackRules, usdtUsages, hkdUsages } = input;
  const currency =
    channel.currency.trim().toUpperCase() || (channel.usageScope === "hkd" ? "HKD" : "USDC");

  const nonEmptySegments = preview.segments.filter((seg) => seg.matchedCount > 0);
  if (preview.matchedCount === 0 || nonEmptySegments.length === 0) {
    return {
      channel,
      status: "empty",
      items: [],
      unmatchedCount: preview.unmatchedCount,
      unmatchedCnyTotal: preview.unmatchedCnyTotal
    };
  }

  const includeRangeSuffix = nonEmptySegments.length > 1;
  const items: MonthlySyncPlanItem[] = [];

  for (let idx = 0; idx < nonEmptySegments.length; idx += 1) {
    const seg = nonEmptySegments[idx];
    const key = `${channel.usageScope}:${channel.code}:${seg.periodInput}:${idx}`;
    const note = formatSyncSegmentNote(seg, includeRangeSuffix);
    const parsed = parsePeriodMonthAndDate(seg.periodInput);
    if (!parsed) {
      items.push({
        key,
        channel,
        currency,
        segment: seg,
        action: "conflict",
        note,
        reason: `日期格式无效：${seg.periodInput}`
      });
      continue;
    }

    const targetTier = resolveCashbackTierIdx(cashbackRules, channel.code, parsed.dateStr);
    const segFeeCny = seg.matchedFeeCnyTotal ?? "0.00";

    if (channel.usageScope === "usdt") {
      const matches = usdtUsages.filter(
        (u) =>
          u.channelCode === channel.code &&
          u.monthKey === parsed.monthKey &&
          u.consumeDate !== "" &&
          resolveCashbackTierIdx(cashbackRules, u.channelCode, u.consumeDate) === targetTier
      );

      if (matches.length > 1) {
        items.push({
          key,
          channel,
          currency,
          segment: seg,
          action: "conflict",
          note,
          reason: "同月同档存在多条记录，请先手动合并"
        });
      } else if (matches.length === 1) {
        const existing = matches[0];
        const unchanged =
          existing.periodInput === seg.periodInput &&
          sameCents(existing.spendCny, seg.matchedCnyTotal) &&
          sameCents(existing.feeCny, segFeeCny) &&
          sameForeignUnits(existing.grossUsdc, seg.matchedForeignTotal) &&
          (existing.ledgerTxCount ?? null) === seg.matchedCount;
        items.push({
          key,
          channel,
          currency,
          segment: seg,
          action: unchanged ? "unchanged" : "update",
          existingId: existing.id,
          existingPeriodInput: existing.periodInput,
          existingSpendCny: existing.spendCny,
          existingFeeCny: existing.feeCny,
          existingForeign: existing.grossUsdc,
          existingLockedCashbackRate: existing.lockedCashbackRate ?? null,
          existingIsRateLocked: existing.isCashbackRateLocked,
          note: note || existing.note
        });
      } else {
        items.push({
          key,
          channel,
          currency,
          segment: seg,
          action: "create",
          note
        });
      }
    } else {
      const matches = hkdUsages.filter(
        (u) =>
          u.usageType === "card_spend" &&
          u.entryMode !== "excluded" &&
          u.entryMode !== "pending_audit" &&
          u.channelCode === channel.code &&
          u.monthKey === parsed.monthKey &&
          u.settlementDate !== "" &&
          resolveCashbackTierIdx(cashbackRules, u.channelCode, u.settlementDate) === targetTier
      );

      if (matches.length > 1) {
        items.push({
          key,
          channel,
          currency,
          segment: seg,
          action: "conflict",
          note,
          reason: "同月同档存在多条记录，请先手动合并"
        });
      } else if (matches.length === 1 && matches[0].entryMode === "pinned") {
        const existing = matches[0];
        items.push({
          key,
          channel,
          currency,
          segment: seg,
          action: "skip_pinned",
          existingId: existing.id,
          existingPeriodInput: existing.periodInput,
          existingSpendCny: existing.spendCny ?? "0.00",
          existingFeeCny: existing.feeCny,
          existingForeign: existing.usedHkd ?? "0.00",
          note,
          reason: "已有原批次手工分摊记录，跳过自动覆盖"
        });
      } else if (matches.length === 1) {
        const existing = matches[0];
        const unchanged =
          existing.periodInput === seg.periodInput &&
          sameCents(existing.spendCny, seg.matchedCnyTotal) &&
          sameCents(existing.feeCny, segFeeCny) &&
          sameForeignUnits(existing.usedHkd, seg.matchedForeignTotal) &&
          (existing.ledgerTxCount ?? null) === seg.matchedCount;
        items.push({
          key,
          channel,
          currency,
          segment: seg,
          action: unchanged ? "unchanged" : "update",
          existingId: existing.id,
          existingPeriodInput: existing.periodInput,
          existingSpendCny: existing.spendCny ?? "0.00",
          existingFeeCny: existing.feeCny,
          existingForeign: existing.usedHkd ?? "0.00",
          existingLockedCashbackRate: existing.lockedCashbackRate ?? null,
          existingIsRateLocked: existing.isCashbackRateLocked,
          existingAuditNote: existing.auditNote,
          note: note || existing.note
        });
      } else {
        items.push({
          key,
          channel,
          currency,
          segment: seg,
          action: "create",
          note
        });
      }
    }
  }

  let status: MonthlyChannelSyncPlan["status"] = "unchanged";
  if (items.some((it) => it.action === "create" || it.action === "update")) {
    status = "actionable";
  } else if (items.some((it) => it.action === "conflict" || it.action === "skip_pinned")) {
    status = "blocked";
  }

  return {
    channel,
    status,
    items,
    unmatchedCount: preview.unmatchedCount,
    unmatchedCnyTotal: preview.unmatchedCnyTotal
  };
}
