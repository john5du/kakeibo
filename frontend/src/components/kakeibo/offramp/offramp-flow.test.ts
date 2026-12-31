import { describe, expect, it } from "bun:test";
import {
  buildOfframpFlowGraph,
  computeFlowHighlight,
  layoutOfframpFlow
} from "@/components/kakeibo/offramp/offramp-flow";
import type { OfframpWorkspace } from "@/lib/types";

function makeBaseWorkspace(overrides: Partial<OfframpWorkspace> = {}): OfframpWorkspace {
  return {
    overview: {
      poolAvgCostCnyPerUsdt: "7.142857",
      holdingUsdt: "3500.00",
      holdingCostCny: "25000.00",
      realizedCostDiffCny: "-482.86",
      realizedCostDiffPct: "-0.79",
      monthlyAllowanceCny: "200.00",
      validBuyMonths: 3,
      totalAllowanceCny: "600.00",
      remainingAllowanceCny: "117.14",
      historicalBuyAvg: "7.142857",
      totalInvestedCny: "100000.00",
      totalPurchasedUsdt: "14000.00",
      totalBatchOutUsdt: "9000.00",
      totalDirectOutUsdt: "1500.00",
      latestPeriodCode: "COST-202601",
      totalCashbackHkd: "240.00",
      totalCashbackUsdc: "45.00",
      totalPaymentFeeCny: "0.00",
      totalHkdPaymentFeeCny: "0.00",
      totalUsdtPaymentFeeCny: "0.00",
      exFeeRealizedCny: "60810.00",
      exFeeRealizedCostDiffCny: "-482.86",
      exFeeRealizedCostDiffPct: "-0.79",
      realizedCny: "60810.00",
      totalRealizedCostCny: "61428.57",
      closedOfframpRate: "7.090000",
      hkdPoolRemainingHkd: "6900.00",
      hkdPoolRemainingCost: "6428.57",
      inTransitUsdt: "1000.00",
      inTransitCostCny: "7142.86",
      conservationDiffCny: "0.000000",
      conservationBalanced: true,
      pendingAlertCount: 0,
      openBatchCount: 2,
      activeBatchCount: 4,
      spendCrossBatchUsages: 1,
      fxCrossBatchUsages: 0,
      pools: [],
      realizedBreakdown: [],
      routeStats: [],
      alerts: []
    },
    settings: {
      id: 1,
      monthlyFxLossAllowanceCny: "200.00",
      updatedAt: "2026-01-15T00:00:00Z"
    },
    channels: [
      {
        id: 1,
        code: "HSBC",
        name: "HSBC",
        usageScope: "hkd",
        currency: "HKD",
        syncCurrencies: "HKD",
        sortOrder: 10,
        isActive: true,
        createdAt: "2025-01-01T00:00:00Z"
      },
      {
        id: 2,
        code: "ZA",
        name: "ZA Bank",
        usageScope: "hkd",
        currency: "HKD",
        syncCurrencies: "HKD",
        sortOrder: 20,
        isActive: true,
        createdAt: "2025-01-01T00:00:00Z"
      },
      {
        id: 3,
        code: "ether.fi",
        name: "ether.fi",
        usageScope: "usdt",
        currency: "USDC",
        syncCurrencies: "USD,USDC,USDT",
        sortOrder: 30,
        isActive: true,
        createdAt: "2025-01-01T00:00:00Z"
      }
    ],
    cashbackRules: [],
    costPeriods: [
      {
        id: 1,
        periodCode: "COST-202511",
        investedCny: "50000.00",
        purchasedUsdt: "7000.00",
        note: "",
        createdAt: "2025-11-01T00:00:00Z",
        updatedAt: "2025-11-01T00:00:00Z",
        cumInvestedCny: "50000.00",
        cumPurchasedUsdt: "7000.00",
        batchOutUsdt: "0.00",
        batchOutCount: 0,
        directOutUsdt: "0.00",
        directOutCostCny: "0.00",
        isValidBuyMonth: true,
        directCheckStatus: "OK",
        checkStatus: "OK"
      },
      {
        id: 2,
        periodCode: "COST-202512",
        investedCny: "30000.00",
        purchasedUsdt: "4200.00",
        note: "",
        createdAt: "2025-12-01T00:00:00Z",
        updatedAt: "2025-12-01T00:00:00Z",
        cumInvestedCny: "80000.00",
        cumPurchasedUsdt: "11200.00",
        batchOutUsdt: "0.00",
        batchOutCount: 0,
        directOutUsdt: "0.00",
        directOutCostCny: "0.00",
        isValidBuyMonth: true,
        directCheckStatus: "OK",
        checkStatus: "OK"
      },
      {
        id: 3,
        periodCode: "COST-202601",
        investedCny: "20000.00",
        purchasedUsdt: "2800.00",
        note: "",
        createdAt: "2026-01-01T00:00:00Z",
        updatedAt: "2026-01-01T00:00:00Z",
        cumInvestedCny: "100000.00",
        cumPurchasedUsdt: "14000.00",
        batchOutUsdt: "9000.00",
        batchOutCount: 4,
        directOutUsdt: "1500.00",
        directOutCostCny: "10714.28",
        isValidBuyMonth: true,
        directCheckStatus: "OK",
        checkStatus: "OK"
      }
    ],
    batches: [
      {
        id: 1,
        batchCode: "B001",
        withdrawalDate: "2026-01-02",
        routeSource: "GBP路",
        routeType: "to_hkd",
        recordStatus: "completed",
        platform: "Kraken+Wise",
        startUsdt: "4000.00",
        costPeriodCode: "COST-202601",
        krakenCurrency: "GBP",
        note: "",
        createdAt: "2026-01-02T00:00:00Z",
        updatedAt: "2026-01-02T00:00:00Z",
        derivedKrakenCurrency: "GBP",
        wiseOutCurrency: "HKD",
        batchTotalCostCny: "28571.43",
        poolCurrency: "HKD",
        resolvedPoolDate: "2026-01-02",
        pinnedReservedHkd: "0.00",
        fifoAvailableHkd: "30800.00",
        remainingHkd: "0.00",
        remainingCostCny: "0.00",
        currentCurrency: "HKD",
        closureStatusCode: "closed",
        closureStatus: "已闭环",
        poolCheckStatusCode: "ok",
        poolCheckStatus: "OK",
        checkStatusCode: "ok",
        checkStatus: "OK",
        spendCrossBatchCount: 0,
        fxCrossBatchCount: 0,
        priorityScore: 1000000000,
        allocations: [
          {
            usageCode: "HK-0001",
            usageId: 1,
            settlementDate: "2026-01-10",
            currency: "HKD",
            usageType: "card_spend",
            channelCode: "HSBC",
            batchCode: "B001",
            batchId: 1,
            allocatedHkd: "20000.00",
            unitCostCny: "0.928571",
            allocatedCostCny: "18571.43",
            realizedCny: "18350.00",
            pnlCny: "-221.43",
            cashbackHkd: "80.00",
            mode: "auto",
            splitCount: 1,
            legIndex: 1
          },
          {
            usageCode: "HK-0002",
            usageId: 2,
            settlementDate: "2026-01-11",
            currency: "HKD",
            usageType: "card_spend",
            channelCode: "ZA",
            batchCode: "B001",
            batchId: 1,
            allocatedHkd: "10800.00",
            unitCostCny: "0.925926",
            allocatedCostCny: "10000.00",
            realizedCny: "9920.00",
            pnlCny: "-80.00",
            cashbackHkd: "160.00",
            mode: "auto",
            splitCount: 1,
            legIndex: 1
          }
        ]
      },
      {
        id: 2,
        batchCode: "B002",
        withdrawalDate: "2026-01-05",
        routeSource: "EUR路",
        routeType: "to_hkd",
        recordStatus: "hkd_only",
        platform: "Kraken+Wise",
        startUsdt: "3000.00",
        costPeriodCode: "COST-202601",
        krakenCurrency: "EUR",
        note: "",
        createdAt: "2026-01-05T00:00:00Z",
        updatedAt: "2026-01-05T00:00:00Z",
        derivedKrakenCurrency: "EUR",
        wiseOutCurrency: "HKD",
        batchTotalCostCny: "21428.57",
        poolCurrency: "HKD",
        resolvedPoolDate: "2026-01-05",
        pinnedReservedHkd: "0.00",
        fifoAvailableHkd: "23030.00",
        remainingHkd: "6900.00",
        remainingCostCny: "6428.57",
        currentCurrency: "HKD",
        closureStatusCode: "partial",
        closureStatus: "部分闭环",
        poolCheckStatusCode: "ok",
        poolCheckStatus: "OK",
        checkStatusCode: "ok",
        checkStatus: "OK",
        spendCrossBatchCount: 0,
        fxCrossBatchCount: 0,
        priorityScore: 2001,
        allocations: [
          {
            usageCode: "HK-0003",
            usageId: 3,
            settlementDate: "2026-01-12",
            currency: "HKD",
            usageType: "card_spend",
            channelCode: "HSBC",
            batchCode: "B002",
            batchId: 2,
            allocatedHkd: "10750.00",
            unitCostCny: "0.930233",
            allocatedCostCny: "10000.00",
            realizedCny: "9850.00",
            pnlCny: "-150.00",
            cashbackHkd: "43.00",
            mode: "auto",
            splitCount: 1,
            legIndex: 1
          },
          {
            usageCode: "HK-0004",
            usageId: 4,
            settlementDate: "2026-01-13",
            currency: "HKD",
            usageType: "fx_to_cny",
            channelCode: "",
            batchCode: "B002",
            batchId: 2,
            allocatedHkd: "5380.00",
            unitCostCny: "0.929368",
            allocatedCostCny: "5000.00",
            realizedCny: "4960.00",
            pnlCny: "-40.00",
            cashbackHkd: "0.00",
            mode: "auto",
            splitCount: 1,
            legIndex: 1
          }
        ]
      },
      {
        id: 3,
        batchCode: "B003",
        withdrawalDate: "2026-01-15",
        routeSource: "GBP路",
        routeType: "to_hkd",
        recordStatus: "in_transit",
        platform: "Kraken+Wise",
        startUsdt: "1000.00",
        costPeriodCode: "COST-202601",
        krakenCurrency: "GBP",
        note: "",
        createdAt: "2026-01-15T00:00:00Z",
        updatedAt: "2026-01-15T00:00:00Z",
        derivedKrakenCurrency: "GBP",
        wiseOutCurrency: "HKD",
        batchTotalCostCny: "7142.86",
        poolCurrency: "",
        resolvedPoolDate: "2026-01-15",
        pinnedReservedHkd: "0.00",
        fifoAvailableHkd: "0.00",
        currentCurrency: "USDT",
        closureStatusCode: "in_transit",
        closureStatus: "在途",
        poolCheckStatusCode: "in_transit",
        poolCheckStatus: "在途",
        checkStatusCode: "in_transit",
        checkStatus: "在途",
        spendCrossBatchCount: 0,
        fxCrossBatchCount: 0,
        priorityScore: 3002,
        allocations: []
      },
      {
        id: 4,
        batchCode: "B004",
        withdrawalDate: "2026-01-16",
        routeSource: "EUR路",
        routeType: "direct_cny",
        recordStatus: "completed",
        platform: "Kraken+Wise",
        startUsdt: "1000.00",
        costPeriodCode: "COST-202601",
        krakenCurrency: "EUR",
        note: "",
        createdAt: "2026-01-16T00:00:00Z",
        updatedAt: "2026-01-16T00:00:00Z",
        derivedKrakenCurrency: "EUR",
        wiseOutCurrency: "CNY",
        batchTotalCostCny: "7142.86",
        directCnyArrival: "7080.00",
        realizedCny: "7080.00",
        realizedCostCny: "7142.86",
        poolCurrency: "",
        resolvedPoolDate: "2026-01-16",
        pinnedReservedHkd: "0.00",
        fifoAvailableHkd: "0.00",
        currentCurrency: "",
        closureStatusCode: "closed",
        closureStatus: "已闭环",
        poolCheckStatusCode: "ok",
        poolCheckStatus: "OK",
        checkStatusCode: "ok",
        checkStatus: "OK",
        spendCrossBatchCount: 0,
        fxCrossBatchCount: 0,
        priorityScore: 1000000000,
        allocations: []
      },
      {
        id: 5,
        batchCode: "B-VOID",
        withdrawalDate: "2026-01-17",
        routeSource: "其他",
        routeType: "to_hkd",
        recordStatus: "void",
        platform: "Kraken+Wise",
        startUsdt: "999.00",
        costPeriodCode: "COST-202601",
        krakenCurrency: "EUR",
        note: "作废批次不应进入流向图",
        createdAt: "2026-01-17T00:00:00Z",
        updatedAt: "2026-01-17T00:00:00Z",
        derivedKrakenCurrency: "EUR",
        wiseOutCurrency: "HKD",
        batchTotalCostCny: "7000.00",
        poolCurrency: "",
        resolvedPoolDate: "2026-01-17",
        pinnedReservedHkd: "0.00",
        fifoAvailableHkd: "0.00",
        currentCurrency: "",
        closureStatusCode: "void",
        closureStatus: "作废",
        poolCheckStatusCode: "void",
        poolCheckStatus: "作废",
        checkStatusCode: "",
        checkStatus: "",
        spendCrossBatchCount: 0,
        fxCrossBatchCount: 0,
        priorityScore: 1000000000,
        allocations: []
      }
    ],
    hkdUsages: [],
    allocations: [],
    usdtUsages: [
      {
        id: 1,
        seqNo: 1,
        periodInput: "2026-01",
        channelCode: "ether.fi",
        spendCny: "10650.00",
        feeCny: "0.00",
        grossUsdc: "1545.000",
        note: "",
        createdAt: "2026-01-20T00:00:00Z",
        updatedAt: "2026-01-20T00:00:00Z",
        usageCode: "US-0001",
        pricingPeriodCode: "COST-202512",
        consumeDate: "2026-01-31",
        monthKey: "2026-01",
        isCashbackRateLocked: false,
        cashbackUsdc: "45.00",
        netUsdc: "1500.000",
        netCostCny: "10714.28",
        costDiffCny: "-64.28",
        costDiffPct: "-0.60",
        checkStatusCode: "ok",
        checkStatus: "OK",
        needsAttention: false
      },
      {
        id: 2,
        seqNo: 2,
        periodInput: "2026-01",
        channelCode: "ether.fi",
        spendCny: "500.00",
        feeCny: "0.00",
        grossUsdc: "70.000",
        note: "异常未结转记录不应计入",
        createdAt: "2026-01-21T00:00:00Z",
        updatedAt: "2026-01-21T00:00:00Z",
        usageCode: "US-0002",
        pricingPeriodCode: "COST-202512",
        consumeDate: "2026-01-31",
        monthKey: "2026-01",
        isCashbackRateLocked: false,
        netCostCny: "500.00",
        checkStatusCode: "error",
        checkStatus: "当月原池余额不足",
        needsAttention: true
      }
    ],
    reconciliations: [],
    ...overrides
  };
}

describe("buildOfframpFlowGraph", () => {
  it("returns canRender=false when there is no invested cost", () => {
    const ws = makeBaseWorkspace({ costPeriods: [] });
    const graph = buildOfframpFlowGraph(ws);
    expect(graph.canRender).toBe(false);
    expect(graph.nodes).toHaveLength(0);
    expect(graph.links).toHaveLength(0);
  });

  it("conserves total cost across all 4 columns and computes realized PnL accurately", () => {
    const graph = buildOfframpFlowGraph(makeBaseWorkspace());

    expect(graph.canRender).toBe(true);
    expect(graph.buyGranularity).toBe("year");
    expect(graph.totalCostCents).toBe(10_000_000);

    // Column 0 sums to exact total invested
    const col0Sum = graph.nodes.filter((n) => n.column === 0).reduce((s, n) => s + n.costCents, 0);
    expect(col0Sum).toBe(10_000_000);
    expect(graph.nodeById["buy:2025"].costCents).toBe(8_000_000);
    expect(graph.nodeById["buy:2026"].costCents).toBe(2_000_000);

    // Column 1 unified pool
    expect(graph.nodeById["pool:usdt"].costCents).toBe(10_000_000);

    // Void batch and error USDT usage must be excluded
    expect(graph.nodeById["route:batch:其他"]).toBeUndefined();
    expect(graph.nodeById["route:direct:ether.fi"].costCents).toBe(1_071_428);

    // Column 2 routes + direct USDT holding == exact total cost
    const col2Sum = graph.nodes.filter((n) => n.column === 2).reduce((s, n) => s + n.costCents, 0);
    const holdingUsdt = graph.nodeById["dest:usdt_holding"].costCents;
    expect(col2Sum + holdingUsdt).toBe(10_000_000);

    // Column 3 destinations + holdings sum to exact total cost
    const col3Sum = graph.nodes.filter((n) => n.column === 3).reduce((s, n) => s + n.costCents, 0);
    expect(col3Sum).toBe(10_000_000);

    // GBP route realized PnL must ONLY compare realized portion (exclude in-transit B003!)
    const gbpRoute = graph.nodeById["route:batch:GBP路"];
    expect(gbpRoute.costCents).toBe(3_571_429);
    expect(gbpRoute.realizedCostCents).toBe(2_857_143);
    expect(gbpRoute.realizedCents).toBe(2_827_000);
    expect(gbpRoute.costDiffCents).toBe(-30_143);

    // Pool -> GBP route link also computes cost diff strictly on realized portion
    const poolToGbp = graph.linkById["pool:usdt->route:batch:GBP路"];
    expect(poolToGbp.costCents).toBe(3_571_429);
    expect(poolToGbp.realizedCostCents).toBe(2_857_143);
    expect(poolToGbp.costDiffCents).toBe(-30_143);

    // HSBC receives allocations from both GBP路 and EUR路
    const hsbc = graph.nodeById["dest:hkd_spend:HSBC"];
    expect(hsbc.label).toBe("HSBC 消费");
    expect(hsbc.costCents).toBe(2_857_143);
    expect(hsbc.realizedCents).toBe(2_820_000);
    expect(hsbc.costDiffCents).toBe(-37_143);

    // ZA resolves channel display name "ZA Bank"
    expect(graph.nodeById["dest:hkd_spend:ZA"].label).toBe("ZA Bank 消费");

    // In-transit & HKD pool holding are flagged as holdings with null PnL
    expect(graph.nodeById["dest:hkd_pool"].isHolding).toBe(true);
    expect(graph.nodeById["dest:hkd_pool"].costDiffCents).toBeNull();
    expect(graph.nodeById["dest:in_transit"].isHolding).toBe(true);
    expect(graph.nodeById["dest:usdt_holding"].isHolding).toBe(true);
  });

  it("adapts Col 0 granularity to months (<=6) or quarters (>6) for single-year data", () => {
    const base = makeBaseWorkspace();
    const fourMonths = ["COST-202601", "COST-202602", "COST-202603", "COST-202604"].map((code, i) => ({
      ...base.costPeriods[0],
      id: i + 1,
      periodCode: code,
      investedCny: "10000.00",
      purchasedUsdt: "1400.00"
    }));
    const monthGraph = buildOfframpFlowGraph(
      makeBaseWorkspace({
        costPeriods: fourMonths,
        batches: [],
        usdtUsages: [],
        overview: { ...base.overview, holdingCostCny: "40000.00", holdingUsdt: "5600.00" }
      })
    );
    expect(monthGraph.buyGranularity).toBe("month");
    expect(monthGraph.columnTitles[0]).toBe("按月买入");
    expect(monthGraph.nodes.filter((n) => n.column === 0)).toHaveLength(4);

    const eightMonths = Array.from({ length: 8 }, (_, i) => ({
      ...base.costPeriods[0],
      id: i + 1,
      periodCode: `COST-2026${String(i + 1).padStart(2, "0")}`,
      investedCny: "5000.00",
      purchasedUsdt: "700.00"
    }));
    const quarterGraph = buildOfframpFlowGraph(
      makeBaseWorkspace({
        costPeriods: eightMonths,
        batches: [],
        usdtUsages: [],
        overview: { ...base.overview, holdingCostCny: "40000.00", holdingUsdt: "5600.00" }
      })
    );
    expect(quarterGraph.buyGranularity).toBe("quarter");
    expect(quarterGraph.columnTitles[0]).toBe("按季买入");
    expect(quarterGraph.nodes.filter((n) => n.column === 0).map((n) => n.label)).toEqual([
      "2026 Q1",
      "2026 Q2",
      "2026 Q3"
    ]);
  });

  it("surfaces conservation discrepancy as unsettled node instead of dropping cost", () => {
    const base = makeBaseWorkspace();
    const graph = buildOfframpFlowGraph(
      makeBaseWorkspace({
        batches: [],
        usdtUsages: [],
        overview: {
          ...base.overview,
          holdingCostCny: "60000.00",
          conservationBalanced: false,
          conservationDiffCny: "40000.00"
        }
      })
    );
    expect(graph.nodeById["dest:unsettled_error"]).toBeDefined();
    expect(graph.nodeById["dest:unsettled_error"].costCents).toBe(4_000_000);
    const col3Sum = graph.nodes.filter((n) => n.column === 3).reduce((s, n) => s + n.costCents, 0);
    expect(col3Sum).toBe(10_000_000);
  });
});

describe("layoutOfframpFlow & computeFlowHighlight", () => {
  it("lays out all nodes and ribbons without vertical overlaps or Col 2 skip-ribbon collision", () => {
    const graph = buildOfframpFlowGraph(makeBaseWorkspace());
    const layout = layoutOfframpFlow(graph, { width: 920 });

    expect(layout.width).toBe(920);
    expect(layout.height).toBeGreaterThan(220);
    expect(layout.nodes).toHaveLength(graph.nodes.length);
    expect(layout.links).toHaveLength(graph.links.length);

    // Every column's nodes must be strictly non-overlapping top-to-bottom
    for (const col of [0, 1, 2, 3] as const) {
      const inCol = layout.nodes.filter((n) => n.node.column === col);
      for (let i = 1; i < inCol.length; i++) {
        expect(inCol[i].y0).toBeGreaterThan(inCol[i - 1].y1);
        expect(inCol[i].labelY).toBeGreaterThanOrEqual(inCol[i - 1].labelY + 18);
      }
    }

    // Skip-column USDT holding ribbon must stay strictly below Col 2's lowest bar & label
    const col2Nodes = layout.nodes.filter((n) => n.node.column === 2);
    const col2Lowest = Math.max(
      ...col2Nodes.map((n) => Math.max(n.y1, n.labelY + (n.showSubline ? 16 : 8)))
    );
    const holdingLink = layout.links.find((l) => l.link.id === "pool:usdt->dest:usdt_holding");
    expect(holdingLink).toBeDefined();
    expect(holdingLink!.sy0).toBeGreaterThan(col2Lowest);
    expect(holdingLink!.ty0).toBeGreaterThan(col2Lowest);

    // Every link produces a valid closed cubic Bézier ribbon path
    for (const l of layout.links) {
      expect(l.path.startsWith("M")).toBe(true);
      expect(l.path).toContain("C");
      expect(l.path.endsWith("Z")).toBe(true);
      expect([0, 1, 2]).toContain(l.sourceColumn);
    }
  });

  it("handles 100% holding (zero outflows) and tiny routes next to large holding cleanly", () => {
    const base = makeBaseWorkspace();
    // 100% holding, zero batches & zero USDT usages
    const holdOnly = buildOfframpFlowGraph(
      makeBaseWorkspace({
        batches: [],
        usdtUsages: [],
        overview: {
          ...base.overview,
          holdingCostCny: "100000.00",
          holdingUsdt: "14000.00",
          hkdPoolRemainingCost: "0.00",
          inTransitCostCny: "0.00",
          totalRealizedCostCny: "0.00",
          realizedCny: "0.00",
          realizedCostDiffCny: "0.00"
        }
      })
    );
    const holdLayout = layoutOfframpFlow(holdOnly, { width: 760 });
    expect(holdLayout.nodes.filter((n) => n.node.column === 2)).toHaveLength(0);
    expect(holdLayout.links.some((l) => l.link.id === "pool:usdt->dest:usdt_holding")).toBe(true);

    // Tiny routes (total ¥300) next to ¥99,700 holding: skip ribbon must still clear all Col 2 labels
    const tinyRoutes = buildOfframpFlowGraph(
      makeBaseWorkspace({
        batches: [
          {
            ...base.batches[0],
            batchTotalCostCny: "100.00",
            allocations: [
              {
                ...base.batches[0].allocations[0],
                allocatedCostCny: "100.00",
                realizedCny: "99.00",
                pnlCny: "-1.00"
              }
            ]
          },
          {
            ...base.batches[1],
            batchTotalCostCny: "100.00",
            remainingCostCny: "0.00",
            allocations: [
              {
                ...base.batches[1].allocations[0],
                allocatedCostCny: "100.00",
                realizedCny: "99.00",
                pnlCny: "-1.00"
              }
            ]
          }
        ],
        usdtUsages: [
          {
            ...base.usdtUsages[0],
            netCostCny: "100.00",
            spendCny: "99.50"
          }
        ],
        overview: {
          ...base.overview,
          holdingCostCny: "99700.00",
          holdingUsdt: "13958.00",
          hkdPoolRemainingCost: "0.00",
          inTransitCostCny: "0.00",
          totalRealizedCostCny: "300.00"
        }
      })
    );
    const tinyLayout = layoutOfframpFlow(tinyRoutes, { width: 820 });
    const col2Nodes = tinyLayout.nodes.filter((n) => n.node.column === 2);
    const col2Lowest = Math.max(
      ...col2Nodes.map((n) => Math.max(n.y1, n.labelY + (n.showSubline ? 16 : 8)))
    );
    const skipLink = tinyLayout.links.find((l) => l.link.id === "pool:usdt->dest:usdt_holding")!;
    expect(skipLink.sy0).toBeGreaterThan(col2Lowest);
    expect(skipLink.ty0).toBeGreaterThan(col2Lowest);
  });

  it("highlights complete upstream/downstream paths for nodes and focused paths for links", () => {
    const graph = buildOfframpFlowGraph(makeBaseWorkspace());

    // Selecting HSBC destination illuminates both GBP路 and EUR路 upstream all the way to buy years
    const hsbcHl = computeFlowHighlight(graph, { type: "node", id: "dest:hkd_spend:HSBC" })!;
    expect(hsbcHl.nodeIds.has("dest:hkd_spend:HSBC")).toBe(true);
    expect(hsbcHl.nodeIds.has("route:batch:GBP路")).toBe(true);
    expect(hsbcHl.nodeIds.has("route:batch:EUR路")).toBe(true);
    expect(hsbcHl.nodeIds.has("pool:usdt")).toBe(true);
    expect(hsbcHl.nodeIds.has("buy:2025")).toBe(true);
    expect(hsbcHl.nodeIds.has("buy:2026")).toBe(true);
    // Unrelated siblings stay unhighlighted
    expect(hsbcHl.nodeIds.has("dest:hkd_spend:ZA")).toBe(false);
    expect(hsbcHl.nodeIds.has("route:direct:ether.fi")).toBe(false);
    expect(hsbcHl.nodeIds.has("dest:usdt_holding")).toBe(false);

    // Selecting specific link GBP路 -> HSBC excludes EUR路 and ZA Bank
    const linkHl = computeFlowHighlight(graph, {
      type: "link",
      id: "route:batch:GBP路->dest:hkd_spend:HSBC"
    })!;
    expect(linkHl.linkIds.has("route:batch:GBP路->dest:hkd_spend:HSBC")).toBe(true);
    expect(linkHl.linkIds.has("pool:usdt->route:batch:GBP路")).toBe(true);
    expect(linkHl.linkIds.has("buy:2025->pool:usdt")).toBe(true);
    expect(linkHl.nodeIds.has("route:batch:EUR路")).toBe(false);
    expect(linkHl.nodeIds.has("dest:hkd_spend:ZA")).toBe(false);
  });

  it("separates multiple direct USDT channels with each channel's configured currency", () => {
    const base = makeBaseWorkspace();
    const onchainChannel = {
      id: 4,
      code: "onchain",
      name: "链上直付",
      usageScope: "usdt" as const,
      currency: "USDT",
      syncCurrencies: "USD,USDC,USDT",
      sortOrder: 40,
      isActive: true,
      createdAt: "2025-01-01T00:00:00Z"
    };
    const onchainUsage = {
      id: 3,
      seqNo: 3,
      periodInput: "2026-01",
      channelCode: "onchain",
      spendCny: "3450.00",
      feeCny: "0.00",
      grossUsdc: "500.000",
      note: "",
      createdAt: "2026-01-22T00:00:00Z",
      updatedAt: "2026-01-22T00:00:00Z",
      usageCode: "US-0003",
      pricingPeriodCode: "COST-202512",
      consumeDate: "2026-01-31",
      monthKey: "2026-01",
      isCashbackRateLocked: false,
      cashbackUsdc: "0.00",
      netUsdc: "500.000",
      netCostCny: "3500.00",
      costDiffCny: "-50.00",
      costDiffPct: "-1.43",
      checkStatusCode: "ok" as const,
      checkStatus: "OK",
      needsAttention: false
    };

    const graph = buildOfframpFlowGraph(
      makeBaseWorkspace({
        channels: [...base.channels, onchainChannel],
        usdtUsages: [base.usdtUsages[0], onchainUsage],
        overview: {
          ...base.overview,
          holdingCostCny: "21500.00",
          holdingUsdt: "3000.00"
        }
      })
    );

    const ethRoute = graph.nodeById["route:direct:ether.fi"];
    const ocRoute = graph.nodeById["route:direct:onchain"];
    const ocDest = graph.nodeById["dest:usdt_spend:onchain"];

    expect(ethRoute.qtyCurrency).toBe("USDC");
    expect(ocRoute.qtyCurrency).toBe("USDT");
    expect(ocDest.qtyCurrency).toBe("USDT");
    expect(ocDest.label).toBe("链上直付 消费");
    expect(ocRoute.color).not.toBe(ethRoute.color);

    const col0Sum = graph.nodes.filter((n) => n.column === 0).reduce((s, n) => s + n.costCents, 0);
    const col1Sum = graph.nodes.filter((n) => n.column === 1).reduce((s, n) => s + n.costCents, 0);
    const col2Sum = graph.nodes.filter((n) => n.column === 2).reduce((s, n) => s + n.costCents, 0);
    const holdingUsdt = graph.nodeById["dest:usdt_holding"].costCents;
    const col3Sum = graph.nodes.filter((n) => n.column === 3).reduce((s, n) => s + n.costCents, 0);
    expect(col0Sum).toBe(10_000_000);
    expect(col1Sum).toBe(10_000_000);
    expect(col2Sum + holdingUsdt).toBe(10_000_000);
    expect(col3Sum).toBe(10_000_000);
  });
});
