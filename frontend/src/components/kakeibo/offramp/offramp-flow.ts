import {
  sankey as d3Sankey,
  type SankeyLinkMinimal,
  type SankeyNodeMinimal
} from "d3-sankey";
import { area as d3Area, curveBumpX } from "d3-shape";
import { relaxVerticalPositions } from "@/lib/analytics";
import { decimalToNumber, formatCentsToDecimal, parseDecimalToCents } from "@/lib/format";
import type {
  OfframpChannel,
  OfframpTab,
  OfframpWorkspace
} from "@/lib/types";

export type FlowColumnIndex = 0 | 1 | 2 | 3;

export type FlowNodeKind =
  | "buy"
  | "pool"
  | "route_direct"
  | "route_batch"
  | "dest_direct"
  | "dest_hkd_spend"
  | "dest_hkd_fx"
  | "dest_direct_cny"
  | "holding_hkd"
  | "holding_transit"
  | "holding_usdt"
  | "unsettled";

export interface FlowNode {
  id: string;
  column: FlowColumnIndex;
  kind: FlowNodeKind;
  label: string;
  groupLabel: string;
  color: string;
  costCents: number;
  sharePct: number;
  realizedCents: number | null;
  realizedCostCents: number | null;
  costDiffCents: number | null;
  costDiffPct: number | null;
  qty: number | null;
  qtyCurrency: string;
  count: number;
  isHolding: boolean;
  targetTab: OfframpTab;
}

export interface FlowLink {
  id: string;
  sourceId: string;
  targetId: string;
  costCents: number;
  shareOfTotalPct: number;
  shareOfSourcePct: number;
  realizedCents: number | null;
  realizedCostCents: number | null;
  costDiffCents: number | null;
  costDiffPct: number | null;
  qty: number | null;
  qtyCurrency: string;
  count: number;
  color: string;
  isSkipColumn: boolean;
  isHolding: boolean;
}

export interface FlowGraph {
  canRender: boolean;
  buyGranularity: "year" | "quarter" | "month";
  columnTitles: [string, string, string, string];
  totalCostCents: number;
  realizedCostCents: number;
  holdingCostCents: number;
  realizedCnyCents: number;
  realizedCostDiffCents: number;
  realizedCostDiffPct: number | null;
  conservationBalanced: boolean;
  nodes: FlowNode[];
  links: FlowLink[];
  nodeById: Record<string, FlowNode>;
  linkById: Record<string, FlowLink>;
}

export interface LayoutNode {
  node: FlowNode;
  x: number;
  y0: number;
  y1: number;
  width: number;
  height: number;
  labelX: number;
  labelY: number;
  labelAnchor: "start" | "middle" | "end";
  labelSide: "left" | "right" | "top";
  showSubline: boolean;
  leaderLine: { x1: number; y1: number; x2: number; y2: number } | null;
}

export interface LayoutLink {
  link: FlowLink;
  path: string;
  sx: number;
  sy0: number;
  sy1: number;
  tx: number;
  ty0: number;
  ty1: number;
}

export interface FlowLayout {
  width: number;
  height: number;
  columnX: [number, number, number, number];
  columnHeaderX: [number, number, number, number];
  columnHeaderAnchor: ["end" | "middle" | "start", "middle", "start", "start"];
  headerY: number;
  nodes: LayoutNode[];
  links: LayoutLink[];
}

export interface FlowSelection {
  type: "node" | "link";
  id: string;
}

export interface FlowHighlight {
  nodeIds: Set<string>;
  linkIds: Set<string>;
}

const ROUTE_COLORS: Record<string, string> = {
  GBP路: "var(--chart-swatch-6)",
  EUR路: "var(--chart-swatch-7)",
  其他: "var(--chart-swatch-5)"
};

const EXTRA_ROUTE_SWATCHES = [
  "var(--chart-swatch-5)",
  "var(--chart-swatch-6)",
  "var(--chart-swatch-7)",
  "var(--chart-swatch-4)"
];

function toCents(raw: string | null | undefined): number {
  if (!raw || !raw.trim()) return 0;
  const exact = parseDecimalToCents(raw);
  if (exact !== null) return exact;
  return Math.round(decimalToNumber(raw) * 100);
}

function isOkStatus(code?: string | null, status?: string | null): boolean {
  if (code) return code === "ok";
  return !status || status.toUpperCase() === "OK";
}

function pctOf(part: number, whole: number): number {
  if (whole <= 0) return 0;
  return Math.round((part / whole) * 1000) / 10;
}

function diffPctOf(diffCents: number, costCents: number): number | null {
  if (costCents <= 0) return null;
  return Math.round((diffCents / costCents) * 10000) / 100;
}

function routeColor(routeSource: string, extraIndex: number): string {
  return ROUTE_COLORS[routeSource] ?? EXTRA_ROUTE_SWATCHES[extraIndex % EXTRA_ROUTE_SWATCHES.length];
}

function parseCostPeriodYM(periodCode: string): { year: string; month: number } | null {
  const match = periodCode.match(/(\d{4})(\d{2})$/);
  if (!match) return null;
  const month = Number(match[2]);
  if (!Number.isInteger(month) || month < 1 || month > 12) return null;
  return { year: match[1], month };
}

function resolveChannelDisplay(
  channelCode: string,
  channelByCode: Map<string, OfframpChannel>
): string {
  const trimmed = channelCode.trim();
  if (!trimmed) return "未命名渠道";
  const ch = channelByCode.get(trimmed);
  return ch?.name?.trim() || trimmed;
}

interface LinkAccum {
  sourceId: string;
  targetId: string;
  costCents: number;
  realizedCents: number;
  realizedCostCents: number;
  hasRealized: boolean;
  qty: number;
  qtyCurrency: string;
  count: number;
  color: string;
  isSkipColumn: boolean;
  isHolding: boolean;
}

interface DestAccum {
  id: string;
  kind: FlowNodeKind;
  label: string;
  groupLabel: string;
  color: string;
  costCents: number;
  realizedCents: number;
  hasRealized: boolean;
  qty: number;
  qtyCurrency: string;
  count: number;
  isHolding: boolean;
  targetTab: OfframpTab;
  sortBucket: number;
}

interface RouteAccum {
  id: string;
  kind: "route_direct" | "route_batch";
  label: string;
  groupLabel: string;
  color: string;
  costCents: number;
  realizedCents: number;
  realizedCostCents: number;
  hasRealized: boolean;
  qty: number;
  qtyCurrency: string;
  count: number;
  targetTab: OfframpTab;
}

/**
 * Build a strictly cost-conserved 4-column flow graph from an OfframpWorkspace:
 *   Col 0: Buy inflows (adaptive by year / quarter / month)
 *   Col 1: Unified USDT cost pool (moving weighted average hub)
 *   Col 2: Outflow routes (direct spend channels + batch routes)
 *   Col 3: Realized destinations (by card channel / FX / direct CNY) + unclosed holdings
 *
 * Remaining USDT pool cost flows directly from Col 1 -> Col 3 along the bottom
 * without inserting a redundant duplicate holding bar in Col 2.
 */
export function buildOfframpFlowGraph(workspace: OfframpWorkspace): FlowGraph {
  const channelByCode = new Map<string, OfframpChannel>();
  for (const ch of workspace.channels) {
    channelByCode.set(ch.code, ch);
  }

  // --- 1. Col 0: Buy inflows (adaptive granularity) ---
  const buyPeriods = workspace.costPeriods
    .map((p) => ({
      period: p,
      investedCents: Math.max(0, toCents(p.investedCny)),
      purchasedUsdt: Math.max(0, decimalToNumber(p.purchasedUsdt)),
      ym: parseCostPeriodYM(p.periodCode)
    }))
    .filter((entry) => entry.investedCents > 0);

  const distinctYears = new Set(buyPeriods.map((e) => e.ym?.year ?? e.period.periodCode));
  const buyGranularity: "year" | "quarter" | "month" =
    distinctYears.size >= 2
      ? "year"
      : buyPeriods.length > 6
        ? "quarter"
        : "month";

  interface BuyBucket {
    key: string;
    label: string;
    costCents: number;
    usdt: number;
    count: number;
  }
  const buyBucketMap = new Map<string, BuyBucket>();
  for (const entry of buyPeriods) {
    let key: string;
    let label: string;
    if (!entry.ym) {
      key = entry.period.periodCode;
      label = entry.period.periodCode;
    } else if (buyGranularity === "year") {
      key = entry.ym.year;
      label = `${entry.ym.year} 买入`;
    } else if (buyGranularity === "quarter") {
      const q = Math.ceil(entry.ym.month / 3);
      key = `${entry.ym.year}-Q${q}`;
      label = `${entry.ym.year} Q${q}`;
    } else {
      const mm = String(entry.ym.month).padStart(2, "0");
      key = `${entry.ym.year}-${mm}`;
      label = `${entry.ym.year.slice(2)}-${mm} 买入`;
    }
    const existing = buyBucketMap.get(key) ?? {
      key,
      label,
      costCents: 0,
      usdt: 0,
      count: 0
    };
    existing.costCents += entry.investedCents;
    existing.usdt += entry.purchasedUsdt;
    existing.count += 1;
    buyBucketMap.set(key, existing);
  }
  const buyBuckets = [...buyBucketMap.values()].sort((a, b) => a.key.localeCompare(b.key));
  const buyTotalCents = buyBuckets.reduce((sum, b) => sum + b.costCents, 0);

  if (buyTotalCents <= 0) {
    return {
      canRender: false,
      buyGranularity,
      columnTitles: ["买入投入", "统一原池", "出金路线", "最终去向 / 留存"],
      totalCostCents: 0,
      realizedCostCents: 0,
      holdingCostCents: 0,
      realizedCnyCents: 0,
      realizedCostDiffCents: 0,
      realizedCostDiffPct: null,
      conservationBalanced: workspace.overview.conservationBalanced,
      nodes: [],
      links: [],
      nodeById: {},
      linkById: {}
    };
  }

  const routeMap = new Map<string, RouteAccum>();
  const destMap = new Map<string, DestAccum>();
  const linkMap = new Map<string, LinkAccum>();

  const ensureDest = (params: {
    id: string;
    kind: FlowNodeKind;
    label: string;
    groupLabel: string;
    color: string;
    qtyCurrency: string;
    isHolding: boolean;
    targetTab: OfframpTab;
    sortBucket: number;
  }): DestAccum => {
    const existing = destMap.get(params.id);
    if (existing) return existing;
    const created: DestAccum = {
      ...params,
      costCents: 0,
      realizedCents: 0,
      hasRealized: false,
      qty: 0,
      count: 0
    };
    destMap.set(params.id, created);
    return created;
  };

  const addLink = (params: {
    sourceId: string;
    targetId: string;
    costCents: number;
    realizedCents?: number | null;
    realizedCostCents?: number | null;
    qty?: number;
    qtyCurrency: string;
    count?: number;
    color: string;
    isSkipColumn?: boolean;
    isHolding?: boolean;
  }) => {
    if (params.costCents <= 0) return;
    const id = `${params.sourceId}->${params.targetId}`;
    const existing = linkMap.get(id) ?? {
      sourceId: params.sourceId,
      targetId: params.targetId,
      costCents: 0,
      realizedCents: 0,
      realizedCostCents: 0,
      hasRealized: false,
      qty: 0,
      qtyCurrency: params.qtyCurrency,
      count: 0,
      color: params.color,
      isSkipColumn: Boolean(params.isSkipColumn),
      isHolding: Boolean(params.isHolding)
    };
    existing.costCents += params.costCents;
    if (params.realizedCents !== undefined && params.realizedCents !== null) {
      existing.realizedCents += params.realizedCents;
      existing.realizedCostCents += params.realizedCostCents ?? params.costCents;
      existing.hasRealized = true;
    }
    if (params.qty && Number.isFinite(params.qty)) {
      existing.qty += params.qty;
    }
    existing.count += params.count ?? 0;
    linkMap.set(id, existing);
  };

  // --- 2. Direct USDT spend usages (Col 2 -> Col 3) ---
  for (const u of workspace.usdtUsages) {
    if (!isOkStatus(u.checkStatusCode, u.checkStatus)) continue;
    const costCents = Math.max(0, toCents(u.netCostCny));
    if (costCents <= 0) continue;
    const realizedCents = Math.max(0, toCents(u.spendCny));
    const netUsdc = Math.max(0, decimalToNumber(u.netUsdc));
    const chCode = u.channelCode.trim() || "直刷";
    const chName = resolveChannelDisplay(chCode, channelByCode);
    const routeId = `route:direct:${chCode}`;
    const destId = `dest:usdt_spend:${chCode}`;
    const color = "var(--chart-swatch-1)";

    const route = routeMap.get(routeId) ?? {
      id: routeId,
      kind: "route_direct",
      label: `${chName} 直刷`,
      groupLabel: "直刷路线",
      color,
      costCents: 0,
      realizedCents: 0,
      realizedCostCents: 0,
      hasRealized: false,
      qty: 0,
      qtyCurrency: "USDC",
      count: 0,
      targetTab: "usages"
    };
    route.costCents += costCents;
    route.realizedCents += realizedCents;
    route.realizedCostCents += costCents;
    route.hasRealized = true;
    route.qty += netUsdc;
    route.count += 1;
    routeMap.set(routeId, route);

    const dest = ensureDest({
      id: destId,
      kind: "dest_direct",
      label: `${chName} 消费`,
      groupLabel: "已结转 · 直刷消费",
      color,
      qtyCurrency: "USDC",
      isHolding: false,
      targetTab: "usages",
      sortBucket: 0
    });
    dest.costCents += costCents;
    dest.realizedCents += realizedCents;
    dest.hasRealized = true;
    dest.qty += netUsdc;
    dest.count += 1;

    addLink({
      sourceId: routeId,
      targetId: destId,
      costCents,
      realizedCents,
      qty: netUsdc,
      qtyCurrency: "USDC",
      count: 1,
      color
    });
  }

  // --- 3. Active batches (Col 2 -> Col 3) ---
  let extraRouteIdx = 0;
  const routeColorCache = new Map<string, string>();
  const getBatchRouteColor = (rs: string) => {
    const cached = routeColorCache.get(rs);
    if (cached) return cached;
    const c = routeColor(rs, extraRouteIdx++);
    routeColorCache.set(rs, c);
    return c;
  };

  for (const b of workspace.batches) {
    if (b.recordStatus === "void") continue;
    const batchTotalCents = Math.max(0, toCents(b.batchTotalCostCny));
    const startUsdt = Math.max(0, decimalToNumber(b.startUsdt));
    const routeSource = b.routeSource.trim() || "其他";
    const routeId = `route:batch:${routeSource}`;
    const rColor = getBatchRouteColor(routeSource);

    // Collect this batch's exact outgoing pieces to Col 3
    let batchOutPiecesCents = 0;
    let batchRealizedCents = 0;
    let batchRealizedCostCents = 0;
    let batchHasRealized = false;

    const recordPiece = (
      dest: DestAccum,
      costCents: number,
      realizedCents: number | null,
      qty: number,
      qtyCurrency: string,
      count: number,
      linkColor: string,
      isHolding: boolean
    ) => {
      if (costCents <= 0) return;
      batchOutPiecesCents += costCents;
      dest.costCents += costCents;
      dest.qty += qty;
      dest.count += count;
      if (realizedCents !== null) {
        dest.realizedCents += realizedCents;
        dest.hasRealized = true;
        batchRealizedCents += realizedCents;
        batchRealizedCostCents += costCents;
        batchHasRealized = true;
      }
      addLink({
        sourceId: routeId,
        targetId: dest.id,
        costCents,
        realizedCents,
        qty,
        qtyCurrency,
        count,
        color: linkColor,
        isHolding
      });
    };

    if (b.recordStatus === "in_transit") {
      if (batchTotalCents > 0) {
        const dest = ensureDest({
          id: "dest:in_transit",
          kind: "holding_transit",
          label: "在途出金",
          groupLabel: "未闭环沉淀 · 在途",
          color: "var(--chart-swatch-4)",
          qtyCurrency: "USDT",
          isHolding: true,
          targetTab: "batches",
          sortBucket: 4
        });
        recordPiece(dest, batchTotalCents, null, startUsdt, "USDT", 1, dest.color, true);
      }
    } else if (b.routeType === "direct_cny" && isOkStatus(b.poolCheckStatusCode, b.poolCheckStatus)) {
      const costCents = Math.max(0, toCents(b.realizedCostCny ?? b.batchTotalCostCny));
      const realizedCents = Math.max(0, toCents(b.realizedCny ?? b.directCnyArrival));
      if (costCents > 0) {
        const dest = ensureDest({
          id: "dest:direct_cny",
          kind: "dest_direct_cny",
          label: "直出 CNY",
          groupLabel: "已结转 · 直出人民币",
          color: "var(--chart-swatch-3)",
          qtyCurrency: "USDT",
          isHolding: false,
          targetTab: "batches",
          sortBucket: 2
        });
        recordPiece(dest, costCents, realizedCents, startUsdt, "USDT", 1, rColor, false);
      }
    } else if (b.poolCurrency === "HKD") {
      for (const a of b.allocations) {
        const costCents = Math.max(0, toCents(a.allocatedCostCny));
        if (costCents <= 0) continue;
        const realizedCents = Math.max(0, toCents(a.realizedCny));
        const hkd = Math.max(0, decimalToNumber(a.allocatedHkd));
        if (a.usageType === "card_spend") {
          const chCode = a.channelCode.trim() || "HKD";
          const chName = resolveChannelDisplay(chCode, channelByCode);
          const dest = ensureDest({
            id: `dest:hkd_spend:${chCode}`,
            kind: "dest_hkd_spend",
            label: `${chName} 消费`,
            groupLabel: "已结转 · HKD 刷卡消费",
            color: "var(--chart-swatch-3)",
            qtyCurrency: "HKD",
            isHolding: false,
            targetTab: "usages",
            sortBucket: 1
          });
          recordPiece(dest, costCents, realizedCents, hkd, "HKD", 1, rColor, false);
        } else if (a.usageType === "fx_to_cny") {
          const dest = ensureDest({
            id: "dest:hkd_fx",
            kind: "dest_hkd_fx",
            label: "HKD 换汇 CNY",
            groupLabel: "已结转 · HKD 换汇回流",
            color: "var(--chart-swatch-7)",
            qtyCurrency: "HKD",
            isHolding: false,
            targetTab: "usages",
            sortBucket: 2
          });
          recordPiece(dest, costCents, realizedCents, hkd, "HKD", 1, rColor, false);
        }
      }

      const remCostCents = Math.max(0, toCents(b.remainingCostCny));
      const remHkd = Math.max(0, decimalToNumber(b.remainingHkd));
      if (remCostCents > 0) {
        const dest = ensureDest({
          id: "dest:hkd_pool",
          kind: "holding_hkd",
          label: "HKD 池留存",
          groupLabel: "未闭环沉淀 · HKD 池",
          color: "var(--chart-swatch-6)",
          qtyCurrency: "HKD",
          isHolding: true,
          targetTab: "batches",
          sortBucket: 3
        });
        recordPiece(dest, remCostCents, null, remHkd, "HKD", 1, dest.color, true);
      }
    } else if (batchTotalCents > 0) {
      // Non-void batch with cost deducted from USDT pool but missing arrival / error status
      const dest = ensureDest({
        id: "dest:unsettled_error",
        kind: "unsettled",
        label: "待核 / 未到账",
        groupLabel: "异常待处理",
        color: "var(--color-error)",
        qtyCurrency: "USDT",
        isHolding: true,
        targetTab: "batches",
        sortBucket: 5
      });
      recordPiece(dest, batchTotalCents, null, startUsdt, "USDT", 1, dest.color, true);
    }

    if (batchOutPiecesCents <= 0) continue;

    const route = routeMap.get(routeId) ?? {
      id: routeId,
      kind: "route_batch",
      label: routeSource,
      groupLabel: "批次出金路线",
      color: rColor,
      costCents: 0,
      realizedCents: 0,
      realizedCostCents: 0,
      hasRealized: false,
      qty: 0,
      qtyCurrency: "USDT",
      count: 0,
      targetTab: "batches"
    };
    route.costCents += batchOutPiecesCents;
    if (batchHasRealized) {
      route.realizedCents += batchRealizedCents;
      route.realizedCostCents += batchRealizedCostCents;
      route.hasRealized = true;
    }
    route.qty += startUsdt;
    route.count += 1;
    routeMap.set(routeId, route);
  }

  // --- 4. Remaining USDT pool holding (direct skip-column Col 1 -> Col 3) ---
  const holdingUsdtCostCents = Math.max(0, toCents(workspace.overview.holdingCostCny));
  const holdingUsdtQty = Math.max(0, decimalToNumber(workspace.overview.holdingUsdt));
  if (holdingUsdtCostCents > 0) {
    const dest = ensureDest({
      id: "dest:usdt_holding",
      kind: "holding_usdt",
      label: "USDT 原池留存",
      groupLabel: "未闭环沉淀 · 原池持仓",
      color: "var(--chart-swatch-2)",
      qtyCurrency: "USDT",
      isHolding: true,
      targetTab: "cost",
      sortBucket: 6
    });
    dest.costCents += holdingUsdtCostCents;
    dest.qty += holdingUsdtQty;
    dest.count = 1;
    addLink({
      sourceId: "pool:usdt",
      targetId: dest.id,
      costCents: holdingUsdtCostCents,
      qty: holdingUsdtQty,
      qtyCurrency: "USDT",
      count: 1,
      color: dest.color,
      isSkipColumn: true,
      isHolding: true
    });
  }

  // --- 5. Connect Col 0 -> Col 1 and Col 1 -> Col 2 ---
  const poolId = "pool:usdt";
  for (const b of buyBuckets) {
    addLink({
      sourceId: `buy:${b.key}`,
      targetId: poolId,
      costCents: b.costCents,
      qty: b.usdt,
      qtyCurrency: "USDT",
      count: b.count,
      color: "var(--chart-swatch-2)"
    });
  }

  const routesOrdered = [...routeMap.values()].sort((a, b) => {
    // Keep direct-spend routes at top so they align crossing-free with top direct-spend destinations
    if (a.kind !== b.kind) return a.kind === "route_direct" ? -1 : 1;
    if (b.costCents !== a.costCents) return b.costCents - a.costCents;
    return a.label.localeCompare(b.label);
  });

  let routeOutSumCents = 0;
  for (const r of routesOrdered) {
    routeOutSumCents += r.costCents;
    addLink({
      sourceId: poolId,
      targetId: r.id,
      costCents: r.costCents,
      realizedCents: r.hasRealized ? r.realizedCents : null,
      realizedCostCents: r.hasRealized ? r.realizedCostCents : null,
      qty: r.qty,
      qtyCurrency: r.qtyCurrency,
      count: r.count,
      color: r.color
    });
  }

  // Handle genuine conservation error (e.g. broken cost period carry-over) so pool never drops cost silently
  const accountedOutCents = routeOutSumCents + holdingUsdtCostCents;
  const unexplainedGapCents = buyTotalCents - accountedOutCents;
  if (unexplainedGapCents > 10) {
    const dest = ensureDest({
      id: "dest:unsettled_error",
      kind: "unsettled",
      label: "待核 / 未结转",
      groupLabel: "异常待处理",
      color: "var(--color-error)",
      qtyCurrency: "",
      isHolding: true,
      targetTab: "cost",
      sortBucket: 5
    });
    dest.costCents += unexplainedGapCents;
    addLink({
      sourceId: poolId,
      targetId: dest.id,
      costCents: unexplainedGapCents,
      qtyCurrency: "",
      color: dest.color,
      isSkipColumn: true,
      isHolding: true
    });
  }

  const totalCostCents = Math.max(buyTotalCents, accountedOutCents);

  // --- 6. Order Col 3 destinations to minimize crossings ---
  // Assign route index for barycenter tie-breaking within HKD realized destinations
  const routeOrderIndex = new Map<string, number>();
  routesOrdered.forEach((r, idx) => routeOrderIndex.set(r.id, idx));

  const barycenterForDest = (destId: string): number => {
    let wSum = 0;
    let cSum = 0;
    for (const l of linkMap.values()) {
      if (l.targetId !== destId) continue;
      const idx = routeOrderIndex.get(l.sourceId);
      if (idx !== undefined) {
        wSum += idx * l.costCents;
        cSum += l.costCents;
      }
    }
    return cSum > 0 ? wSum / cSum : 999;
  };

  const destsOrdered = [...destMap.values()].sort((a, b) => {
    if (a.sortBucket !== b.sortBucket) return a.sortBucket - b.sortBucket;
    // Within HKD card spend channels (bucket 1), order by cost descending (with barycenter affinity if close)
    if (b.costCents !== a.costCents) return b.costCents - a.costCents;
    const ba = barycenterForDest(a.id);
    const bb = barycenterForDest(b.id);
    if (Math.abs(ba - bb) > 0.01) return ba - bb;
    return a.label.localeCompare(b.label);
  });

  // --- 7. Materialize FlowNodes & FlowLinks ---
  const nodes: FlowNode[] = [];

  for (const b of buyBuckets) {
    nodes.push({
      id: `buy:${b.key}`,
      column: 0,
      kind: "buy",
      label: b.label,
      groupLabel: "投入来源",
      color: "var(--chart-swatch-8)",
      costCents: b.costCents,
      sharePct: pctOf(b.costCents, totalCostCents),
      realizedCents: null,
      realizedCostCents: null,
      costDiffCents: null,
      costDiffPct: null,
      qty: b.usdt > 0 ? b.usdt : null,
      qtyCurrency: "USDT",
      count: b.count,
      isHolding: false,
      targetTab: "cost"
    });
  }

  const totalPurchasedUsdt = Math.max(0, decimalToNumber(workspace.overview.totalPurchasedUsdt));
  nodes.push({
    id: poolId,
    column: 1,
    kind: "pool",
    label: "USDT 原池",
    groupLabel: "移动加权统一原池",
    color: "var(--chart-swatch-2)",
    costCents: totalCostCents,
    sharePct: 100,
    realizedCents: null,
    realizedCostCents: null,
    costDiffCents: null,
    costDiffPct: null,
    qty: totalPurchasedUsdt > 0 ? totalPurchasedUsdt : null,
    qtyCurrency: "USDT",
    count: workspace.costPeriods.length,
    isHolding: false,
    targetTab: "cost"
  });

  for (const r of routesOrdered) {
    const diffCents = r.hasRealized ? r.realizedCents - r.realizedCostCents : null;
    nodes.push({
      id: r.id,
      column: 2,
      kind: r.kind,
      label: r.label,
      groupLabel: r.groupLabel,
      color: r.color,
      costCents: r.costCents,
      sharePct: pctOf(r.costCents, totalCostCents),
      realizedCents: r.hasRealized ? r.realizedCents : null,
      realizedCostCents: r.hasRealized ? r.realizedCostCents : null,
      costDiffCents: diffCents,
      costDiffPct: diffCents !== null ? diffPctOf(diffCents, r.realizedCostCents) : null,
      qty: r.qty > 0 ? r.qty : null,
      qtyCurrency: r.qtyCurrency,
      count: r.count,
      isHolding: false,
      targetTab: r.targetTab
    });
  }

  for (const d of destsOrdered) {
    const diffCents = d.hasRealized ? d.realizedCents - d.costCents : null;
    nodes.push({
      id: d.id,
      column: 3,
      kind: d.kind,
      label: d.label,
      groupLabel: d.groupLabel,
      color: d.color,
      costCents: d.costCents,
      sharePct: pctOf(d.costCents, totalCostCents),
      realizedCents: d.hasRealized ? d.realizedCents : null,
      realizedCostCents: d.hasRealized ? d.costCents : null,
      costDiffCents: diffCents,
      costDiffPct: diffCents !== null ? diffPctOf(diffCents, d.costCents) : null,
      qty: d.qty > 0 ? d.qty : null,
      qtyCurrency: d.qtyCurrency,
      count: d.count,
      isHolding: d.isHolding,
      targetTab: d.targetTab
    });
  }

  const nodeById: Record<string, FlowNode> = {};
  for (const n of nodes) {
    nodeById[n.id] = n;
  }

  const links: FlowLink[] = [];
  const linkById: Record<string, FlowLink> = {};
  for (const [id, acc] of linkMap.entries()) {
    const srcNode = nodeById[acc.sourceId];
    const diffCents = acc.hasRealized ? acc.realizedCents - acc.realizedCostCents : null;
    const link: FlowLink = {
      id,
      sourceId: acc.sourceId,
      targetId: acc.targetId,
      costCents: acc.costCents,
      shareOfTotalPct: pctOf(acc.costCents, totalCostCents),
      shareOfSourcePct: srcNode ? pctOf(acc.costCents, srcNode.costCents) : 0,
      realizedCents: acc.hasRealized ? acc.realizedCents : null,
      realizedCostCents: acc.hasRealized ? acc.realizedCostCents : null,
      costDiffCents: diffCents,
      costDiffPct: diffCents !== null ? diffPctOf(diffCents, acc.realizedCostCents) : null,
      qty: acc.qty > 0 ? acc.qty : null,
      qtyCurrency: acc.qtyCurrency,
      count: acc.count,
      color: acc.color,
      isSkipColumn: acc.isSkipColumn,
      isHolding: acc.isHolding
    };
    links.push(link);
    linkById[id] = link;
  }

  const col0Title =
    buyGranularity === "year"
      ? "按年买入"
      : buyGranularity === "quarter"
        ? "按季买入"
        : "按月买入";

  const realizedCostCents = Math.max(0, toCents(workspace.overview.totalRealizedCostCny));
  const realizedCnyCents = Math.max(0, toCents(workspace.overview.realizedCny));
  const holdingCostCents = Math.max(0, totalCostCents - realizedCostCents);
  const realizedCostDiffCents = toCents(workspace.overview.realizedCostDiffCny);
  const realizedCostDiffPct =
    workspace.overview.realizedCostDiffPct !== null &&
    workspace.overview.realizedCostDiffPct !== undefined
      ? decimalToNumber(workspace.overview.realizedCostDiffPct)
      : diffPctOf(realizedCostDiffCents, realizedCostCents);

  return {
    canRender: true,
    buyGranularity,
    columnTitles: [col0Title, "统一原池", "出金路线", "去向与留存"],
    totalCostCents,
    realizedCostCents,
    holdingCostCents,
    realizedCnyCents,
    realizedCostDiffCents,
    realizedCostDiffPct,
    conservationBalanced: workspace.overview.conservationBalanced,
    nodes,
    links,
    nodeById,
    linkById
  };
}

interface SankeyFlowNode extends SankeyNodeMinimal<SankeyFlowNode, SankeyFlowLink> {
  flow: FlowNode;
}

interface SankeyFlowLink extends SankeyLinkMinimal<SankeyFlowNode, SankeyFlowLink> {
  flow: FlowLink;
  value: number;
}

const ribbonArea = d3Area<[number, number, number]>()
  .x((d) => d[0])
  .y0((d) => d[1])
  .y1((d) => d[2])
  .curve(curveBumpX)
  .digits(1);

/**
 * Compute pixel-accurate Sankey geometry via d3-sankey + d3-shape (`area` + `curveBumpX`),
 * preserving domain layout invariants:
 *   - Unified cost-to-pixel vertical scale from d3-sankey across all 4 columns
 *   - Minimum visible bar height (`minNodeH`) and holding separation gap
 *   - Guaranteed non-overlapping skip-column holding ribbon (Col 1 -> Col 3)
 *   - Non-overlapping collision-relaxed labels with delicate leader ticks
 */
export function layoutOfframpFlow(
  graph: FlowGraph,
  options: { width: number }
): FlowLayout {
  const width = Math.max(680, Math.round(options.width));
  const nodeWidth = 10;
  const headerY = 18;
  const topY = 56;
  const bottomPad = 24;
  const nodeGap = 14;
  const holdingSepGap = 18;
  const minNodeH = 4;

  // Horizontal coordinates: generous outer margins for crisp Col 0 (left) & Col 3 (right) labels
  const leftMargin = Math.min(148, Math.max(124, Math.round(width * 0.148)));
  const rightMargin = Math.min(188, Math.max(152, Math.round(width * 0.198)));
  const span = Math.max(320, width - leftMargin - rightMargin - nodeWidth);

  const col0X = leftMargin;
  const col1X = Math.round(leftMargin + span * 0.25);
  const col2X = Math.round(leftMargin + span * 0.56);
  const col3X = Math.round(leftMargin + span);
  const columnX: [number, number, number, number] = [col0X, col1X, col2X, col3X];

  const columnHeaderX: [number, number, number, number] = [
    col0X - 10,
    col1X + nodeWidth / 2,
    col2X + nodeWidth + 9,
    col3X + nodeWidth + 10
  ];
  const columnHeaderAnchor: ["end", "middle", "start", "start"] = ["end", "middle", "start", "start"];

  if (graph.nodes.length === 0) {
    return {
      width,
      height: topY + bottomPad,
      columnX,
      columnHeaderX,
      columnHeaderAnchor,
      headerY,
      nodes: [],
      links: []
    };
  }

  const skipLinksFromPool = graph.links.filter(
    (l) => l.sourceId === "pool:usdt" && l.isSkipColumn
  );
  const skipTargetIds = new Set(skipLinksFromPool.map((l) => l.targetId));
  const hasSkipHolding = skipLinksFromPool.length > 0;

  const colCounts: [number, number, number, number] = [0, 0, 0, 0];
  for (const n of graph.nodes) colCounts[n.column]++;
  const maxDenseCount = Math.max(
    colCounts[0],
    colCounts[2] + (hasSkipHolding ? 1 : 0),
    colCounts[3]
  );
  const baseBodyHeight = Math.max(
    230,
    Math.min(420, maxDenseCount * 42 + 48),
    maxDenseCount * (nodeGap + minNodeH) + 140
  );

  // Delegate Sankey graph incidence, unified vertical scaling, and link port ordering to d3-sankey.
  const nodeOrder = new Map(graph.nodes.map((n, idx) => [n.id, idx]));
  const sankeyGen = d3Sankey<SankeyFlowNode, SankeyFlowLink>()
    .nodeId((d) => d.flow.id)
    .nodeWidth(nodeWidth)
    .nodePadding(nodeGap)
    .nodeAlign((d) => d.flow.column)
    .nodeSort(null)
    .linkSort((a, b) => {
      if (a.flow.isSkipColumn !== b.flow.isSkipColumn) return a.flow.isSkipColumn ? 1 : -1;
      const aSrc = nodeOrder.get(a.flow.sourceId) ?? 0;
      const bSrc = nodeOrder.get(b.flow.sourceId) ?? 0;
      const aTgt = nodeOrder.get(a.flow.targetId) ?? 0;
      const bTgt = nodeOrder.get(b.flow.targetId) ?? 0;
      return aSrc !== bSrc ? aSrc - bSrc : aTgt - bTgt;
    })
    .iterations(0)
    .extent([
      [leftMargin, topY],
      [width - rightMargin, topY + baseBodyHeight]
    ]);

  const sankeyGraph = sankeyGen({
    nodes: graph.nodes.map((flow) => ({ flow })),
    links: graph.links.map((flow) => ({
      source: flow.sourceId,
      target: flow.targetId,
      value: flow.costCents,
      flow
    }))
  });

  const colNodes: [SankeyFlowNode[], SankeyFlowNode[], SankeyFlowNode[], SankeyFlowNode[]] = [
    [],
    [],
    [],
    []
  ];
  for (const sn of sankeyGraph.nodes) {
    colNodes[sn.flow.column].push(sn);
  }
  const [col0, col1, col2, col3] = colNodes;

  const barHeight = (sn: SankeyFlowNode) => Math.max(minNodeH, (sn.y1 ?? 0) - (sn.y0 ?? 0));
  const placeNode = (sn: SankeyFlowNode, x: number, y0: number, height: number) => {
    sn.x0 = x;
    sn.x1 = x + nodeWidth;
    sn.y0 = y0;
    sn.y1 = y0 + height;
  };

  // --- Place Col 2 (routes) starting at topY & relax Col 2 labels first ---
  let cursorY = topY;
  for (let i = 0; i < col2.length; i++) {
    const h = barHeight(col2[i]);
    placeNode(col2[i], col2X, cursorY, h);
    cursorY += h + (i < col2.length - 1 ? nodeGap : 0);
  }
  const col2BottomY = col2.length > 0 ? cursorY : topY;

  const col2LabelSpacing = col2.length <= 6 ? 32 : 24;
  const col2ShowSubline = col2.length <= 8;
  const col2IdealLabels = col2.map((sn) => ((sn.y0 ?? topY) + (sn.y1 ?? topY)) / 2);
  const col2MaxLabelBound = Math.max(
    col2BottomY + 6,
    topY + 6 + Math.max(0, col2.length - 1) * col2LabelSpacing
  );
  const col2RelaxedLabels = relaxVerticalPositions(
    col2IdealLabels,
    col2LabelSpacing,
    topY + 6,
    col2MaxLabelBound
  );
  const col2LabelBottomY =
    col2RelaxedLabels.length > 0
      ? col2RelaxedLabels[col2RelaxedLabels.length - 1] + (col2ShowSubline ? 16 : 8)
      : topY;
  const col2VisualBottomY = col2.length > 0 ? Math.max(col2BottomY, col2LabelBottomY) : topY;

  // --- Place Col 1 (unified USDT pool) ---
  // Keep skip-column holding outlets strictly below Col 2 bars and labels.
  const poolNode = col1[0];
  let poolY0 = topY;
  let poolH = 0;
  if (poolNode) {
    poolH = barHeight(poolNode);
    const routeOutCents = col2.reduce((sum, sn) => sum + sn.flow.costCents, 0);
    if (hasSkipHolding && col2.length > 0 && poolNode.flow.costCents > 0) {
      const routeOutPortionH = poolH * (routeOutCents / poolNode.flow.costCents);
      poolY0 = Math.max(topY, col2VisualBottomY + 2 - routeOutPortionH);
    } else if (col2.length > 0) {
      const col2Span = col2BottomY - topY;
      poolY0 = topY + Math.max(0, (col2Span - poolH) / 2);
    }
    placeNode(poolNode, col1X, poolY0, poolH);
  }

  // --- Place Col 0 (buy inflows), centered vertically around Col 1 ---
  const col0Heights = col0.map(barHeight);
  const col0TotalH =
    col0Heights.reduce((sum, h) => sum + h, 0) + Math.max(0, col0.length - 1) * nodeGap;
  let y0Cursor = Math.max(topY, poolY0 + (poolH - col0TotalH) / 2);
  for (let i = 0; i < col0.length; i++) {
    const h = col0Heights[i];
    placeNode(col0[i], col0X, y0Cursor, h);
    y0Cursor += h + (i < col0.length - 1 ? nodeGap : 0);
  }

  // --- Place Col 3 (destinations + unclosed holdings) ---
  // Push skip-column holding targets below Col 2 so skip ribbons sweep cleanly underneath.
  let y3Cursor = topY;
  let prevWasHolding = false;
  for (let i = 0; i < col3.length; i++) {
    const sn = col3[i];
    const h = barHeight(sn);
    if (i > 0) {
      y3Cursor += sn.flow.isHolding && !prevWasHolding ? holdingSepGap : nodeGap;
    }
    if (skipTargetIds.has(sn.flow.id) && col2.length > 0) {
      y3Cursor = Math.max(y3Cursor, col2VisualBottomY + holdingSepGap);
    }
    placeNode(sn, col3X, y3Cursor, h);
    y3Cursor += h;
    prevWasHolding = sn.flow.isHolding;
  }

  // Recompute d3-sankey link port centers (`y0`, `y1`) against adjusted node coordinates.
  sankeyGen.update(sankeyGraph);

  const maxNodeBottom = Math.max(
    topY + 120,
    ...sankeyGraph.nodes.map((sn) => sn.y1 ?? topY)
  );
  const contentBottomBound = maxNodeBottom + 10;

  // --- Compute Collision-Relaxed Labels per Column ---
  const labelSlotForCol = (count: number): { spacing: number; showSubline: boolean } => {
    const available = contentBottomBound - (topY - 8);
    if (count <= 1 || available / count >= 34) {
      return { spacing: 32, showSubline: true };
    }
    if (available / count >= 25) {
      return { spacing: 26, showSubline: true };
    }
    return { spacing: 18, showSubline: false };
  };

  const labelMeta = new Map<
    string,
    {
      labelX: number;
      labelY: number;
      labelAnchor: "start" | "middle" | "end";
      labelSide: "left" | "right" | "top";
      showSubline: boolean;
      leaderLine: { x1: number; y1: number; x2: number; y2: number } | null;
    }
  >();

  // Col 0: labels to the left
  {
    const { spacing, showSubline } = labelSlotForCol(col0.length);
    const ideal = col0.map((sn) => ((sn.y0 ?? topY) + (sn.y1 ?? topY)) / 2);
    const relaxed = relaxVerticalPositions(ideal, spacing, topY + 6, contentBottomBound);
    col0.forEach((sn, idx) => {
      const x = sn.x0 ?? col0X;
      const mid = ideal[idx];
      const ly = relaxed[idx];
      labelMeta.set(sn.flow.id, {
        labelX: x - 10,
        labelY: ly,
        labelAnchor: "end",
        labelSide: "left",
        showSubline,
        leaderLine: Math.abs(ly - mid) > 6 ? { x1: x - 2, y1: mid, x2: x - 8, y2: ly } : null
      });
    });
  }

  // Col 1: single hub node -> label centered cleanly right above the bar
  if (poolNode) {
    labelMeta.set(poolNode.flow.id, {
      labelX: (poolNode.x0 ?? col1X) + nodeWidth / 2,
      labelY: Math.max(headerY + 20, (poolNode.y0 ?? topY) - 10),
      labelAnchor: "middle",
      labelSide: "top",
      showSubline: false,
      leaderLine: null
    });
  }

  // Col 2: reuse pre-relaxed labels so skip-column clearance matches label placement
  col2.forEach((sn, idx) => {
    const x1 = sn.x1 ?? col2X + nodeWidth;
    const mid = col2IdealLabels[idx];
    const ly = col2RelaxedLabels[idx];
    labelMeta.set(sn.flow.id, {
      labelX: x1 + 9,
      labelY: ly,
      labelAnchor: "start",
      labelSide: "right",
      showSubline: col2ShowSubline,
      leaderLine: Math.abs(ly - mid) > 6 ? { x1: x1 + 2, y1: mid, x2: x1 + 7, y2: ly } : null
    });
  });

  // Col 3: labels to the right in dedicated right margin
  {
    const { spacing, showSubline } = labelSlotForCol(col3.length);
    const ideal = col3.map((sn) => ((sn.y0 ?? topY) + (sn.y1 ?? topY)) / 2);
    const relaxed = relaxVerticalPositions(ideal, spacing, topY + 6, contentBottomBound);
    col3.forEach((sn, idx) => {
      const x1 = sn.x1 ?? col3X + nodeWidth;
      const mid = ideal[idx];
      const ly = relaxed[idx];
      labelMeta.set(sn.flow.id, {
        labelX: x1 + 10,
        labelY: ly,
        labelAnchor: "start",
        labelSide: "right",
        showSubline,
        leaderLine: Math.abs(ly - mid) > 6 ? { x1: x1 + 2, y1: mid, x2: x1 + 8, y2: ly } : null
      });
    });
  }

  let maxLabelBottom = maxNodeBottom;
  const layoutNodes: LayoutNode[] = sankeyGraph.nodes.map((sn) => {
    const x = sn.x0 ?? 0;
    const y0 = sn.y0 ?? topY;
    const y1 = sn.y1 ?? y0;
    const meta = labelMeta.get(sn.flow.id)!;
    const labelBottom = meta.labelY + (meta.showSubline ? 16 : 8);
    if (labelBottom > maxLabelBottom) maxLabelBottom = labelBottom;
    return {
      node: sn.flow,
      x,
      y0,
      y1,
      width: nodeWidth,
      height: y1 - y0,
      ...meta
    };
  });

  // Scale d3-sankey port offsets linearly when a tiny node's bar height was clamped up to minNodeH.
  const portRange = (node: SankeyFlowNode, link: SankeyFlowLink, side: "source" | "target") => {
    const y0 = node.y0 ?? topY;
    const nodeH = (node.y1 ?? y0) - y0;
    const siblings = (side === "source" ? node.sourceLinks : node.targetLinks) ?? [];
    const totalW = siblings.reduce((sum, l) => sum + (l.width ?? 0), 0);
    const center = (side === "source" ? link.y0 : link.y1) ?? y0;
    const half = (link.width ?? 0) / 2;
    const rawStart = center - half;
    const rawEnd = center + half;
    if (totalW <= 0 || Math.abs(nodeH - totalW) < 0.01) {
      return { y0: rawStart, y1: rawEnd };
    }
    const factor = nodeH / totalW;
    return {
      y0: y0 + (rawStart - y0) * factor,
      y1: y0 + (rawEnd - y0) * factor
    };
  };

  const layoutLinks: LayoutLink[] = sankeyGraph.links.map((sl) => {
    const src = sl.source as SankeyFlowNode;
    const tgt = sl.target as SankeyFlowNode;
    const ss = portRange(src, sl, "source");
    const ts = portRange(tgt, sl, "target");
    const sx = src.x1 ?? (src.x0 ?? 0) + nodeWidth;
    const tx = tgt.x0 ?? 0;

    return {
      link: sl.flow,
      path: ribbonArea([
        [sx, ss.y0, ss.y1],
        [tx, ts.y0, ts.y1]
      ]) ?? "",
      sx,
      sy0: ss.y0,
      sy1: ss.y1,
      tx,
      ty0: ts.y0,
      ty1: ts.y1
    };
  });

  return {
    width,
    height: Math.round(maxLabelBottom + bottomPad),
    columnX,
    columnHeaderX,
    columnHeaderAnchor,
    headerY,
    nodes: layoutNodes,
    links: layoutLinks
  };
}

/**
 * Compute full upstream + downstream connected highlight sets for a selected node or link.
 */
export function computeFlowHighlight(
  graph: FlowGraph,
  selection: FlowSelection | null
): FlowHighlight | null {
  if (!selection) return null;

  const nodeIds = new Set<string>();
  const linkIds = new Set<string>();

  const outAdj = new Map<string, FlowLink[]>();
  const inAdj = new Map<string, FlowLink[]>();
  for (const l of graph.links) {
    const outs = outAdj.get(l.sourceId) ?? [];
    outs.push(l);
    outAdj.set(l.sourceId, outs);

    const ins = inAdj.get(l.targetId) ?? [];
    ins.push(l);
    inAdj.set(l.targetId, ins);
  }

  const walkUpstream = (startId: string) => {
    const stack = [startId];
    const visited = new Set<string>([startId]);
    nodeIds.add(startId);
    while (stack.length > 0) {
      const curr = stack.pop()!;
      for (const l of inAdj.get(curr) ?? []) {
        linkIds.add(l.id);
        if (!visited.has(l.sourceId)) {
          visited.add(l.sourceId);
          nodeIds.add(l.sourceId);
          stack.push(l.sourceId);
        }
      }
    }
  };

  const walkDownstream = (startId: string) => {
    const stack = [startId];
    const visited = new Set<string>([startId]);
    nodeIds.add(startId);
    while (stack.length > 0) {
      const curr = stack.pop()!;
      for (const l of outAdj.get(curr) ?? []) {
        linkIds.add(l.id);
        if (!visited.has(l.targetId)) {
          visited.add(l.targetId);
          nodeIds.add(l.targetId);
          stack.push(l.targetId);
        }
      }
    }
  };

  if (selection.type === "node") {
    if (!graph.nodeById[selection.id]) return null;
    walkUpstream(selection.id);
    walkDownstream(selection.id);
  } else {
    const link = graph.linkById[selection.id];
    if (!link) return null;
    linkIds.add(link.id);
    walkUpstream(link.sourceId);
    walkDownstream(link.targetId);
  }

  return { nodeIds, linkIds };
}

/** Convenience helper to format integer cents as a 2-decimal string for formatCNY/formatSignedCNY. */
export function centsToDecimalString(cents: number): string {
  return formatCentsToDecimal(cents);
}
