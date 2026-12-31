import { decimalToNumber, parseDecimalToCents } from "@/lib/format";
import type {
  ComputedBatch,
  OfframpChannel,
  OfframpTab,
  OfframpWorkspace
} from "@/lib/types";
import type {
  FlowGraph,
  FlowLink,
  FlowNode,
  FlowNodeKind
} from "@/components/kakeibo/offramp/offramp-flow-types";

const POOL_ID = "pool:usdt";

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

interface BuyBucket {
  key: string;
  label: string;
  costCents: number;
  usdt: number;
  count: number;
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
  color: string;
  isSkipColumn: boolean;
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

interface EnsureDestParams {
  id: string;
  kind: FlowNodeKind;
  label: string;
  groupLabel: string;
  color: string;
  qtyCurrency: string;
  isHolding: boolean;
  targetTab: OfframpTab;
  sortBucket: number;
}

interface AddLinkParams {
  sourceId: string;
  targetId: string;
  costCents: number;
  realizedCents?: number | null;
  realizedCostCents?: number | null;
  qty?: number;
  qtyCurrency: string;
  color: string;
  isSkipColumn?: boolean;
}

interface FlowAccumulator {
  routeMap: Map<string, RouteAccum>;
  destMap: Map<string, DestAccum>;
  linkMap: Map<string, LinkAccum>;
  ensureDest: (params: EnsureDestParams) => DestAccum;
  addLink: (params: AddLinkParams) => void;
}

function createFlowAccumulator(): FlowAccumulator {
  const routeMap = new Map<string, RouteAccum>();
  const destMap = new Map<string, DestAccum>();
  const linkMap = new Map<string, LinkAccum>();

  const ensureDest = (params: EnsureDestParams): DestAccum => {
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

  const addLink = (params: AddLinkParams) => {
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
      color: params.color,
      isSkipColumn: Boolean(params.isSkipColumn)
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
    linkMap.set(id, existing);
  };

  return { routeMap, destMap, linkMap, ensureDest, addLink };
}

function collectBuyBuckets(costPeriods: OfframpWorkspace["costPeriods"]): {
  buyBuckets: BuyBucket[];
  buyGranularity: "year" | "quarter" | "month";
  buyTotalCents: number;
} {
  const buyPeriods = costPeriods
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
  return { buyBuckets, buyGranularity, buyTotalCents };
}

const EXTRA_DIRECT_SWATCHES = [
  "var(--chart-swatch-5)",
  "var(--chart-swatch-4)",
  "var(--chart-swatch-7)"
];

function accumulateDirectUsdtUsages(
  usdtUsages: OfframpWorkspace["usdtUsages"],
  channelByCode: Map<string, OfframpChannel>,
  acc: FlowAccumulator
): void {
  let extraDirectIdx = 0;
  const directColorCache = new Map<string, string>();
  const getDirectColor = (code: string) => {
    const cached = directColorCache.get(code);
    if (cached) return cached;
    const c =
      code === "ether.fi"
        ? "var(--chart-swatch-1)"
        : EXTRA_DIRECT_SWATCHES[extraDirectIdx++ % EXTRA_DIRECT_SWATCHES.length];
    directColorCache.set(code, c);
    return c;
  };

  for (const u of usdtUsages) {
    if (!isOkStatus(u.checkStatusCode, u.checkStatus)) continue;
    const costCents = Math.max(0, toCents(u.netCostCny));
    if (costCents <= 0) continue;
    const realizedCents = Math.max(0, toCents(u.spendCny));
    const netUsdc = Math.max(0, decimalToNumber(u.netUsdc));
    const chCode = u.channelCode.trim() || "直刷";
    const chName = resolveChannelDisplay(chCode, channelByCode);
    const chCurrency = channelByCode.get(chCode)?.currency?.trim().toUpperCase() || "USDC";
    const routeId = `route:direct:${chCode}`;
    const destId = `dest:usdt_spend:${chCode}`;
    const color = getDirectColor(chCode);

    const route = acc.routeMap.get(routeId) ?? {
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
      qtyCurrency: chCurrency,
      count: 0,
      targetTab: "usages"
    };
    route.costCents += costCents;
    route.realizedCents += realizedCents;
    route.realizedCostCents += costCents;
    route.hasRealized = true;
    route.qty += netUsdc;
    route.count += 1;
    acc.routeMap.set(routeId, route);

    const dest = acc.ensureDest({
      id: destId,
      kind: "dest_direct",
      label: `${chName} 消费`,
      groupLabel: "已结转 · 直刷消费",
      color,
      qtyCurrency: chCurrency,
      isHolding: false,
      targetTab: "usages",
      sortBucket: 0
    });
    dest.costCents += costCents;
    dest.realizedCents += realizedCents;
    dest.hasRealized = true;
    dest.qty += netUsdc;
    dest.count += 1;

    acc.addLink({
      sourceId: routeId,
      targetId: destId,
      costCents,
      realizedCents,
      qty: netUsdc,
      qtyCurrency: chCurrency,
      color
    });
  }
}

type BatchPieceRecorder = (
  dest: DestAccum,
  costCents: number,
  realizedCents: number | null,
  qty: number,
  qtyCurrency: string,
  count: number,
  linkColor: string
) => void;

function accumulateHKDBatchAllocations(
  batch: ComputedBatch,
  rColor: string,
  channelByCode: Map<string, OfframpChannel>,
  acc: FlowAccumulator,
  recordPiece: BatchPieceRecorder
): void {
  for (const a of batch.allocations) {
    const costCents = Math.max(0, toCents(a.allocatedCostCny));
    if (costCents <= 0) continue;
    const realizedCents = Math.max(0, toCents(a.realizedCny));
    const hkd = Math.max(0, decimalToNumber(a.allocatedHkd));
    if (a.usageType === "card_spend") {
      const chCode = a.channelCode.trim() || "HKD";
      const chName = resolveChannelDisplay(chCode, channelByCode);
      const dest = acc.ensureDest({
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
      recordPiece(dest, costCents, realizedCents, hkd, "HKD", 1, rColor);
    } else if (a.usageType === "fx_to_cny") {
      const dest = acc.ensureDest({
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
      recordPiece(dest, costCents, realizedCents, hkd, "HKD", 1, rColor);
    }
  }

  const remCostCents = Math.max(0, toCents(batch.remainingCostCny));
  const remHkd = Math.max(0, decimalToNumber(batch.remainingHkd));
  if (remCostCents > 0) {
    const dest = acc.ensureDest({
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
    recordPiece(dest, remCostCents, null, remHkd, "HKD", 1, dest.color);
  }
}

function accumulateBatchFlows(
  batches: OfframpWorkspace["batches"],
  channelByCode: Map<string, OfframpChannel>,
  acc: FlowAccumulator
): void {
  let extraRouteIdx = 0;
  const routeColorCache = new Map<string, string>();
  const getBatchRouteColor = (rs: string) => {
    const cached = routeColorCache.get(rs);
    if (cached) return cached;
    const c = routeColor(rs, extraRouteIdx++);
    routeColorCache.set(rs, c);
    return c;
  };

  for (const b of batches) {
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

    const recordPiece: BatchPieceRecorder = (
      dest,
      costCents,
      realizedCents,
      qty,
      qtyCurrency,
      count,
      linkColor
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
      acc.addLink({
        sourceId: routeId,
        targetId: dest.id,
        costCents,
        realizedCents,
        qty,
        qtyCurrency,
        color: linkColor
      });
    };

    if (b.recordStatus === "in_transit") {
      if (batchTotalCents > 0) {
        const dest = acc.ensureDest({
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
        recordPiece(dest, batchTotalCents, null, startUsdt, "USDT", 1, dest.color);
      }
    } else if (b.routeType === "direct_cny" && isOkStatus(b.poolCheckStatusCode, b.poolCheckStatus)) {
      const costCents = Math.max(0, toCents(b.realizedCostCny ?? b.batchTotalCostCny));
      const realizedCents = Math.max(0, toCents(b.realizedCny ?? b.directCnyArrival));
      if (costCents > 0) {
        const dest = acc.ensureDest({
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
        recordPiece(dest, costCents, realizedCents, startUsdt, "USDT", 1, rColor);
      }
    } else if (b.poolCurrency === "HKD") {
      accumulateHKDBatchAllocations(b, rColor, channelByCode, acc, recordPiece);
    } else if (batchTotalCents > 0) {
      // Non-void batch with cost deducted from USDT pool but missing arrival / error status
      const dest = acc.ensureDest({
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
      recordPiece(dest, batchTotalCents, null, startUsdt, "USDT", 1, dest.color);
    }

    if (batchOutPiecesCents <= 0) continue;

    const route = acc.routeMap.get(routeId) ?? {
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
    acc.routeMap.set(routeId, route);
  }
}

function connectPoolAndHolding(
  workspace: OfframpWorkspace,
  buyBuckets: BuyBucket[],
  buyTotalCents: number,
  acc: FlowAccumulator
): { routesOrdered: RouteAccum[]; totalCostCents: number } {
  // Remaining USDT pool holding (direct skip-column Col 1 -> Col 3)
  const holdingUsdtCostCents = Math.max(0, toCents(workspace.overview.holdingCostCny));
  const holdingUsdtQty = Math.max(0, decimalToNumber(workspace.overview.holdingUsdt));
  if (holdingUsdtCostCents > 0) {
    const dest = acc.ensureDest({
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
    acc.addLink({
      sourceId: POOL_ID,
      targetId: dest.id,
      costCents: holdingUsdtCostCents,
      qty: holdingUsdtQty,
      qtyCurrency: "USDT",
      color: dest.color,
      isSkipColumn: true
    });
  }

  // Connect Col 0 -> Col 1 and Col 1 -> Col 2
  for (const b of buyBuckets) {
    acc.addLink({
      sourceId: `buy:${b.key}`,
      targetId: POOL_ID,
      costCents: b.costCents,
      qty: b.usdt,
      qtyCurrency: "USDT",
      color: "var(--chart-swatch-2)"
    });
  }

  const routesOrdered = [...acc.routeMap.values()].sort((a, b) => {
    // Keep direct-spend routes at top so they align crossing-free with top direct-spend destinations
    if (a.kind !== b.kind) return a.kind === "route_direct" ? -1 : 1;
    if (b.costCents !== a.costCents) return b.costCents - a.costCents;
    return a.label.localeCompare(b.label);
  });

  let routeOutSumCents = 0;
  for (const r of routesOrdered) {
    routeOutSumCents += r.costCents;
    acc.addLink({
      sourceId: POOL_ID,
      targetId: r.id,
      costCents: r.costCents,
      realizedCents: r.hasRealized ? r.realizedCents : null,
      realizedCostCents: r.hasRealized ? r.realizedCostCents : null,
      qty: r.qty,
      qtyCurrency: r.qtyCurrency,
      color: r.color
    });
  }

  // Handle genuine conservation error (e.g. broken cost period carry-over) so pool never drops cost silently
  const accountedOutCents = routeOutSumCents + holdingUsdtCostCents;
  const unexplainedGapCents = buyTotalCents - accountedOutCents;
  if (unexplainedGapCents > 10) {
    const dest = acc.ensureDest({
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
    acc.addLink({
      sourceId: POOL_ID,
      targetId: dest.id,
      costCents: unexplainedGapCents,
      qtyCurrency: "",
      color: dest.color,
      isSkipColumn: true
    });
  }

  const totalCostCents = Math.max(buyTotalCents, accountedOutCents);
  return { routesOrdered, totalCostCents };
}

function orderDestinations(
  destMap: Map<string, DestAccum>,
  routesOrdered: RouteAccum[],
  linkMap: Map<string, LinkAccum>
): DestAccum[] {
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

  return [...destMap.values()].sort((a, b) => {
    if (a.sortBucket !== b.sortBucket) return a.sortBucket - b.sortBucket;
    // Within HKD card spend channels (bucket 1), order by cost descending (with barycenter affinity if close)
    if (b.costCents !== a.costCents) return b.costCents - a.costCents;
    const ba = barycenterForDest(a.id);
    const bb = barycenterForDest(b.id);
    if (Math.abs(ba - bb) > 0.01) return ba - bb;
    return a.label.localeCompare(b.label);
  });
}

function materializeFlowGraph(
  workspace: OfframpWorkspace,
  buyBuckets: BuyBucket[],
  buyGranularity: "year" | "quarter" | "month",
  routesOrdered: RouteAccum[],
  destsOrdered: DestAccum[],
  linkMap: Map<string, LinkAccum>,
  totalCostCents: number
): FlowGraph {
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
    id: POOL_ID,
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
  for (const [id, linkAcc] of linkMap.entries()) {
    const srcNode = nodeById[linkAcc.sourceId];
    const diffCents = linkAcc.hasRealized ? linkAcc.realizedCents - linkAcc.realizedCostCents : null;
    const link: FlowLink = {
      id,
      sourceId: linkAcc.sourceId,
      targetId: linkAcc.targetId,
      costCents: linkAcc.costCents,
      shareOfTotalPct: pctOf(linkAcc.costCents, totalCostCents),
      shareOfSourcePct: srcNode ? pctOf(linkAcc.costCents, srcNode.costCents) : 0,
      realizedCents: linkAcc.hasRealized ? linkAcc.realizedCents : null,
      realizedCostCents: linkAcc.hasRealized ? linkAcc.realizedCostCents : null,
      costDiffCents: diffCents,
      costDiffPct: diffCents !== null ? diffPctOf(diffCents, linkAcc.realizedCostCents) : null,
      qty: linkAcc.qty > 0 ? linkAcc.qty : null,
      qtyCurrency: linkAcc.qtyCurrency,
      color: linkAcc.color,
      isSkipColumn: linkAcc.isSkipColumn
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
    realizedCostDiffCents,
    realizedCostDiffPct,
    nodes,
    links,
    nodeById,
    linkById
  };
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

  const { buyBuckets, buyGranularity, buyTotalCents } = collectBuyBuckets(workspace.costPeriods);
  if (buyTotalCents <= 0) {
    return {
      canRender: false,
      buyGranularity,
      columnTitles: ["买入投入", "统一原池", "出金路线", "最终去向 / 留存"],
      totalCostCents: 0,
      realizedCostCents: 0,
      holdingCostCents: 0,
      realizedCostDiffCents: 0,
      realizedCostDiffPct: null,
      nodes: [],
      links: [],
      nodeById: {},
      linkById: {}
    };
  }

  const acc = createFlowAccumulator();
  accumulateDirectUsdtUsages(workspace.usdtUsages, channelByCode, acc);
  accumulateBatchFlows(workspace.batches, channelByCode, acc);
  const { routesOrdered, totalCostCents } = connectPoolAndHolding(
    workspace,
    buyBuckets,
    buyTotalCents,
    acc
  );
  const destsOrdered = orderDestinations(acc.destMap, routesOrdered, acc.linkMap);

  return materializeFlowGraph(
    workspace,
    buyBuckets,
    buyGranularity,
    routesOrdered,
    destsOrdered,
    acc.linkMap,
    totalCostCents
  );
}
