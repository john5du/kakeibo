import { decimalToNumber, formatCNY } from "@/lib/format";
import type {
  OfframpHKDEntryMode,
  OfframpHKDUsageType,
  OfframpRecordStatus,
  OfframpRouteType
} from "@/lib/types";

export type BadgeVariant = "default" | "secondary" | "destructive" | "outline" | "success" | "warning" | "info";

export const ROUTE_SOURCE_OPTIONS = ["GBP路", "EUR路", "ether.fi", "其他"] as const;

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

export function closureBadgeVariant(status: string): BadgeVariant {
  switch (status) {
    case "已闭环":
      return "success";
    case "部分闭环":
      return "info";
    case "在途":
    case "未到账":
      return "warning";
    case "去向超额":
      return "destructive";
    case "作废":
    case "未开始消化":
    default:
      return "secondary";
  }
}

export function checkBadgeVariant(status: string): BadgeVariant {
  if (!status || status === "OK") return "success";
  if (status === "计划未执行" || status === "不计入" || status === "作废") return "secondary";
  if (status.includes("待核") || status.includes("在途")) return "warning";
  return "destructive";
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
