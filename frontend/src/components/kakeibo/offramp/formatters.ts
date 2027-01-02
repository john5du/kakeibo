import type { BadgeVariant } from "@/components/ui/badge";
import { decimalToNumber, formatCNY } from "@/lib/format";
import type {
  OfframpAlert,
  OfframpBatch,
  OfframpCheckStatusCode,
  OfframpClosureStatusCode,
  OfframpHKDEntryMode,
  OfframpHKDUsage,
  OfframpHKDUsageType,
  OfframpRecordStatus,
  OfframpRouteType,
  OfframpUSDTUsage,
  OfframpWorkspace
} from "@/lib/types";

export const ROUTE_SOURCE_OPTIONS = ["GBP路", "EUR路", "ether.fi", "其他"] as const;

export function deriveKrakenCurrency(routeSource: string, explicit?: string | null): string {
  const custom = explicit?.trim().toUpperCase() ?? "";
  if (custom) return custom;
  switch (routeSource.trim()) {
    case "EUR路":
      return "EUR";
    case "GBP路":
      return "GBP";
    case "ether.fi":
      return "USD";
    default:
      return "";
  }
}

export function deriveWiseOutCurrency(routeType: OfframpRouteType): string {
  switch (routeType) {
    case "to_hkd":
      return "HKD";
    case "direct_cny":
    case "direct_card_cny":
      return "CNY";
    default:
      return "";
  }
}

export const ROUTE_TYPE_LABELS: Record<OfframpRouteType, string> = {
  to_hkd: "先到 HKD",
  direct_cny: "直出 CNY",
  direct_card_cny: "直刷 CNY（旧口径）"
};

export const RECORD_STATUS_LABELS: Record<OfframpRecordStatus, string> = {
  completed: "已完成",
  hkd_only: "只到 HKD",
  in_transit: "在途",
  void: "作废"
};

export const HKD_ENTRY_MODE_LABELS: Record<OfframpHKDEntryMode, string> = {
  auto: "自动 FIFO",
  pinned: "原批次",
  pending_audit: "待核",
  excluded: "不计入"
};

export const HKD_USAGE_TYPE_LABELS: Record<OfframpHKDUsageType, string> = {
  card_spend: "刷卡消费",
  fx_to_cny: "换成 CNY",
  planned_fx: "计划换汇"
};

export function closureBadgeVariant(code: OfframpClosureStatusCode | undefined): BadgeVariant {
  switch (code) {
    case "closed":
      return "success";
    case "partial":
      return "info";
    case "in_transit":
    case "not_arrived":
      return "warning";
    case "over_allocated":
      return "destructive";
    case "void":
    case "not_started":
    default:
      return "secondary";
  }
}

export function formatCheckStatus(status: string): string {
  return status === "OK" ? "正常" : status;
}

export function checkBadgeVariant(code: OfframpCheckStatusCode | undefined): BadgeVariant {
  switch (code) {
    case undefined:
    case "":
    case "ok":
      return "success";
    case "planned_unexecuted":
    case "excluded":
    case "void":
      return "secondary";
    case "pending_audit":
    case "planned_has_arrival":
    case "in_transit":
      return "warning";
    case "error":
    default:
      return "destructive";
  }
}

export function entryModeBadgeVariant(mode: OfframpHKDEntryMode): BadgeVariant {
  switch (mode) {
    case "auto":
      return "info";
    case "pinned":
      return "outline";
    case "pending_audit":
      return "warning";
    case "excluded":
      return "secondary";
  }
}

/** Format a decimal quantity with thousands grouping and 2..maxDecimals precision. */
export function formatQty(value: string | null | undefined, maxDecimals = 4, minDecimals = 2): string {
  if (value === null || value === undefined || String(value).trim() === "") return "—";
  const raw = String(value).trim();
  const match = raw.match(/^([+-])?(\d+)(?:\.(\d+))?$/);
  if (!match) return raw;
  const sign = match[1] === "-" ? "-" : "";
  const intPart = match[2].replace(/^0+(?=\d)/, "");
  let frac = (match[3] ?? "").slice(0, maxDecimals).replace(/0+$/, "");
  if (frac.length < minDecimals) {
    frac = frac.padEnd(minDecimals, "0");
  }
  const grouped = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return frac ? `${sign}${grouped}.${frac}` : `${sign}${grouped}`;
}

/** Format an exchange rate or unit cost to fixed decimal places (default 4). */
export function formatRate(value: string | null | undefined, decimals = 4): string {
  if (value === null || value === undefined || String(value).trim() === "") return "—";
  const n = decimalToNumber(value);
  if (!Number.isFinite(n)) return "—";
  return n.toFixed(decimals);
}

/** Format a decimal cashback rate (e.g. "0.015000") as percentage string ("1.50%"). */
export function formatCashbackRatePct(rate: string | null | undefined): string {
  if (rate === null || rate === undefined || String(rate).trim() === "") return "—";
  const n = decimalToNumber(rate) * 100;
  return `${n.toFixed(2)}%`;
}

/** Format a percentage ratio (already * 100, e.g. "-1.82") with explicit sign. */
export function formatSignedPct(pct: string | null | undefined): string {
  if (pct === null || pct === undefined || String(pct).trim() === "") return "—";
  const n = decimalToNumber(pct);
  if (Math.abs(n) < 0.005) return "0.00%";
  const sign = n > 0 ? "+" : "";
  return `${sign}${n.toFixed(2)}%`;
}

/** Format a signed CNY cost diff (negative = loss, positive = gain). */
export function formatSignedCNY(value: string | null | undefined): string {
  if (value === null || value === undefined || String(value).trim() === "") return "—";
  const n = decimalToNumber(value);
  if (Math.abs(n) < 0.005) return formatCNY("0.00");
  return formatCNY(value, { signed: n > 0 });
}

/** Semantic text color class for unified negative = loss, positive = gain values. */
export function pnlTextClass(value: string | null | undefined): string {
  if (value === null || value === undefined || String(value).trim() === "") {
    return "text-muted-foreground";
  }
  const n = decimalToNumber(value);
  if (n < -0.0001) return "text-destructive-muted";
  if (n > 0.0001) return "text-success-muted";
  return "text-muted-foreground";
}

/** Display cost period codes (e.g. "COST-202612") as plain "YYYY-MM". */
export function formatCostPeriodLabel(periodCode: string | null | undefined): string {
  const raw = String(periodCode ?? "").trim();
  if (!raw) return "—";
  const match = raw.match(/^(?:COST-)?(\d{4})-?(\d{2})$/i);
  if (match) return `${match[1]}-${match[2]}`;
  return raw;
}

/** Return the set of "withdrawalDate|routeSource" keys that appear more than once across batches. */
export function buildDuplicateBatchDateRouteKeys(
  batches: readonly Pick<OfframpBatch, "withdrawalDate" | "routeSource">[]
): Set<string> {
  const counts = new Map<string, number>();
  for (const b of batches) {
    const key = `${b.withdrawalDate}|${b.routeSource}`;
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }
  const dups = new Set<string>();
  for (const [key, count] of counts) {
    if (count > 1) dups.add(key);
  }
  return dups;
}

/** Human-readable label for a withdrawal batch without exposing its internal WD-* batchCode. */
export function formatBatchLabel(
  batch: Pick<OfframpBatch, "withdrawalDate" | "routeSource" | "startUsdt">,
  options?: { includeAmount?: boolean }
): string {
  const parts = [batch.withdrawalDate?.trim(), batch.routeSource?.trim()].filter(Boolean);
  if (options?.includeAmount && batch.startUsdt?.trim()) {
    parts.push(`${formatQty(batch.startUsdt, 2)} USDT`);
  }
  return parts.length > 0 ? parts.join(" · ") : "未命名批次";
}

/** Resolve a batch reference (from allocations/alerts) to a human-readable label. */
export function formatBatchRefLabel(
  batch: Pick<OfframpBatch, "withdrawalDate" | "routeSource" | "startUsdt"> | undefined,
  fallbackCode: string,
  duplicateKeys?: ReadonlySet<string>
): string {
  if (batch) {
    const key = `${batch.withdrawalDate}|${batch.routeSource}`;
    return formatBatchLabel(batch, { includeAmount: duplicateKeys?.has(key) ?? false });
  }
  const raw = fallbackCode.trim();
  const match = raw.match(/^WD-(\d{4})(\d{2})(\d{2})(?:-\d+)?$/i);
  if (match) return `${match[1]}-${match[2]}-${match[3]}`;
  return raw || "—";
}

/** Silently generate a unique WD-YYYYMMDD-NN internal batch code for newly created batches. */
export function generateNextBatchCode(
  withdrawalDate: string,
  existingBatchCodes: readonly string[]
): string {
  const match = withdrawalDate.trim().match(/^(\d{4})-(\d{2})-(\d{2})$/);
  if (!match) return "";
  const yyyymmdd = `${match[1]}${match[2]}${match[3]}`;
  const prefix = `WD-${yyyymmdd}-`;
  const pattern = new RegExp(`^WD-${yyyymmdd}-(\\d+)$`, "i");
  const existing = new Set<string>();
  let maxSeq = 0;

  for (const code of existingBatchCodes) {
    const normalized = code.trim().toUpperCase();
    if (!normalized) continue;
    existing.add(normalized);
    const seqMatch = normalized.match(pattern);
    if (seqMatch) {
      const seq = Number.parseInt(seqMatch[1], 10);
      if (Number.isFinite(seq) && seq > maxSeq) {
        maxSeq = seq;
      }
    }
  }

  let next = maxSeq + 1;
  let candidate = `${prefix}${String(next).padStart(2, "0")}`;
  while (existing.has(candidate)) {
    next += 1;
    candidate = `${prefix}${String(next).padStart(2, "0")}`;
  }
  return candidate;
}

/** Human-readable label for an HKD usage record without exposing HK-* codes. */
export function formatHKDUsageLabel(
  usage: Pick<OfframpHKDUsage, "periodInput" | "usageType" | "channelCode">
): string {
  const period = usage.periodInput?.trim() || "未填日期";
  const typeLabel = HKD_USAGE_TYPE_LABELS[usage.usageType] ?? usage.usageType;
  const channel = usage.channelCode?.trim();
  return channel ? `${period} · ${channel} ${typeLabel}` : `${period} · ${typeLabel}`;
}

/** Human-readable label for a USDT direct-spend usage record without exposing US-* codes. */
export function formatUSDTUsageLabel(
  usage: Pick<OfframpUSDTUsage, "periodInput" | "channelCode">
): string {
  const period = usage.periodInput?.trim() || "未填日期";
  const channel = usage.channelCode?.trim();
  return channel ? `${period} · ${channel}` : period;
}

/** Human-readable label for an overview alert without exposing internal spreadsheet codes. */
export function formatOfframpAlertLabel(
  alert: OfframpAlert,
  workspace: Pick<OfframpWorkspace, "batches" | "hkdUsages" | "usdtUsages">
): string {
  switch (alert.source) {
    case "conservation":
      return "成本守恒";
    case "cost_period":
      return `成本池 · ${formatCostPeriodLabel(alert.code)}`;
    case "batch": {
      const dupKeys = buildDuplicateBatchDateRouteKeys(workspace.batches);
      const batch = workspace.batches.find((b) => b.batchCode === alert.code);
      return `出金批次 · ${formatBatchRefLabel(batch, alert.code, dupKeys)}`;
    }
    case "hkd_usage": {
      const usage = workspace.hkdUsages.find((u) => u.usageCode === alert.code);
      return usage ? `HKD 去向 · ${formatHKDUsageLabel(usage)}` : "HKD 去向";
    }
    case "usdt_usage": {
      const usage = workspace.usdtUsages.find((u) => u.usageCode === alert.code);
      return usage ? `USDT 直刷 · ${formatUSDTUsageLabel(usage)}` : "USDT 直刷";
    }
    default:
      return alert.code || "异常提示";
  }
}
