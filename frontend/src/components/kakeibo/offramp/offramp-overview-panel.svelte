<script lang="ts">
  import { AlertTriangle, CheckCircle2, ShieldAlert } from "@lucide/svelte";
  import OfframpFlowChart from "@/components/kakeibo/offramp/offramp-flow-chart.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import {
    checkBadgeVariant,
    closureBadgeVariant,
    formatCostPeriodLabel,
    formatOfframpAlertLabel,
    formatQty,
    formatRate,
    formatSignedCNY,
    formatSignedPct,
    pnlTextClass,
    ROUTE_TYPE_LABELS
  } from "@/components/kakeibo/offramp/formatters";
  import { decimalToNumber, formatCNY, parseDecimalToCents } from "@/lib/format";
  import type { ComputedBatch, OfframpAlert, OfframpTab, OfframpWorkspace } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    workspace,
    onJumpTab,
    onEditBatch
  }: {
    workspace: OfframpWorkspace;
    onJumpTab: (tab: OfframpTab) => void;
    onEditBatch: (batch: ComputedBatch) => void;
  } = $props();

  const ov = $derived(workspace.overview);
  const amountChars = $derived(Math.max(
    formatRate(ov.poolAvgCostCnyPerUsdt, 6).length,
    formatQty(ov.holdingUsdt, 3).length,
    formatCNY(ov.holdingCostCny).length,
    formatSignedCNY(ov.realizedCostDiffCny).length
  ));
  const hasTotalPaymentFee = $derived((parseDecimalToCents(ov.totalPaymentFeeCny ?? "0") ?? 0) > 0);

  const priorityBatches = $derived(
    workspace.batches
      .filter((b) => b.priorityScore < 1_000_000_000)
      .sort((a, b) => a.priorityScore - b.priorityScore)
  );

  const allowanceUsedPct = $derived.by(() => {
    const total = decimalToNumber(ov.totalAllowanceCny);
    if (total <= 0) return 0;
    const loss = Math.max(0, -decimalToNumber(ov.realizedCostDiffCny));
    return Math.min(100, Math.round((loss / total) * 1000) / 10);
  });

  // Strictly mutually-exclusive segments matching the cost conservation identity
  const conservationSegments = $derived.by(() => {
    const raw = [
      { key: "usdt", label: "USDT 原池", value: Math.max(0, decimalToNumber(ov.holdingCostCny)), color: "var(--chart-swatch-2)" },
      { key: "hkd", label: "HKD 池", value: Math.max(0, decimalToNumber(ov.hkdPoolRemainingCost)), color: "var(--chart-swatch-6)" },
      { key: "transit", label: "在途出金", value: Math.max(0, decimalToNumber(ov.inTransitCostCny)), color: "var(--chart-swatch-4)" },
      { key: "realized", label: "累计已结转", value: Math.max(0, decimalToNumber(ov.totalRealizedCostCny)), color: "var(--chart-swatch-3)" }
    ];
    const sum = raw.reduce((acc, s) => acc + s.value, 0);
    const total = Math.max(decimalToNumber(ov.totalInvestedCny), sum);
    return raw.map((s) => ({
      ...s,
      pct: total > 0 ? Math.round((s.value / total) * 1000) / 10 : 0
    }));
  });

  const breakdownItems = $derived(ov.realizedBreakdown.filter((r) => r.key !== "total"));
  const breakdownTotal = $derived(ov.realizedBreakdown.find((r) => r.key === "total") ?? null);
  const breakdownPeak = $derived(
    breakdownItems.reduce((max, row) => Math.max(max, Math.max(0, decimalToNumber(row.realizedCny))), 0)
  );

  const visibleRouteStats = $derived(ov.routeStats.filter((st) => st.count > 0));
  const routeGridClass = $derived.by(() => {
    switch (visibleRouteStats.length) {
      case 1:
        return "grid-cols-1";
      case 2:
        return "grid-cols-1 sm:grid-cols-2";
      case 3:
        return "grid-cols-1 md:grid-cols-3";
      default:
        return "grid-cols-1 sm:grid-cols-2 xl:grid-cols-4";
    }
  });

  function alertTargetTab(alert: OfframpAlert): OfframpTab {
    switch (alert.source) {
      case "cost_period":
        return "cost";
      case "batch":
        return "batches";
      case "hkd_usage":
      case "usdt_usage":
        return "usages";
      default:
        return "overview";
    }
  }

  const primaryAlertTarget = $derived.by(() => {
    for (const al of ov.alerts) {
      const target = alertTargetTab(al);
      if (target !== "overview") return target;
    }
    return null;
  });

  const primaryAlertLabel = $derived.by(() => {
    switch (primaryAlertTarget) {
      case "cost":
        return "前往成本池处理";
      case "batches":
        return "前往出金批次处理";
      case "usages":
        return "前往资金去向处理";
      default:
        return "";
    }
  });

  function routeBarColor(index: number): string {
    return index === 0 ? "var(--color-accent-signal)" : "var(--chart-swatch-2)";
  }
</script>

<div class="space-y-4 [overflow-wrap:anywhere] sm:space-y-6">
  <!-- Top 4 Core KPIs + Conservation & FX Allowance Strip -->
  <div class="almanac-sheet">
    <div class="metrics grid grid-cols-2 gap-px bg-border lg:grid-cols-4"
      style:--amount-chars={amountChars}
      data-long={amountChars > 15}>
      <div class="min-w-0 space-y-1 bg-card p-3 sm:p-5">
        <p class="font-body text-xs text-muted-foreground">原池均价 (CNY/USDT)</p>
        <p class="amount num font-medium tracking-tight text-foreground">
          {formatRate(ov.poolAvgCostCnyPerUsdt, 6)}
        </p>
        <p class="font-body text-xs text-muted-foreground">
          历史累计买价 <span class="num text-foreground">{formatRate(ov.historicalBuyAvg, 4)}</span>
        </p>
      </div>

      <div class="min-w-0 space-y-1 bg-card p-3 sm:p-5">
        <p class="font-body text-xs text-muted-foreground">持仓 (USDT/USDC)</p>
        <p class="amount num font-medium tracking-tight text-foreground">
          {formatQty(ov.holdingUsdt, 3)}
        </p>
        <p class="font-body text-xs text-muted-foreground">
          含未消费直刷额度<span class="block">最新期次 <span class="num text-foreground">{formatCostPeriodLabel(ov.latestPeriodCode)}</span></span>
        </p>
      </div>

      <div class="min-w-0 space-y-1 bg-card p-3 sm:p-5">
        <p class="font-body text-xs text-muted-foreground">原池持仓总成本</p>
        <p class="amount num font-medium tracking-tight text-foreground">
          {formatCNY(ov.holdingCostCny)}
        </p>
        <p class="font-body text-xs text-muted-foreground">
          不含 HKD 池与在途<span class="block">累计投入 <span class="num text-foreground">{formatCNY(ov.totalInvestedCny)}</span></span>
        </p>
      </div>

      <div class="min-w-0 space-y-1 bg-card p-3 sm:p-5">
        <p class="font-body text-xs text-muted-foreground">已实现成本差</p>
        <div class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
          <p class={cn("amount num font-medium tracking-tight", pnlTextClass(ov.realizedCostDiffCny))}>
            {formatSignedCNY(ov.realizedCostDiffCny)}
          </p>
          {#if ov.realizedCostDiffPct}
            <span class={cn("num font-mono text-xs", pnlTextClass(ov.realizedCostDiffPct))}>
              {formatSignedPct(ov.realizedCostDiffPct)}
            </span>
          {/if}
        </div>
        <p class="font-body text-xs text-muted-foreground">
          已实现 <span class="num text-foreground">{formatCNY(ov.realizedCny)}</span>
          <span class="block">结转成本 <span class="num text-foreground">{formatCNY(ov.totalRealizedCostCny)}</span></span>
        </p>
      </div>
    </div>

    {#if hasTotalPaymentFee}
      <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 border-t border-border px-3 py-2.5 text-xs text-muted-foreground sm:px-5">
        <span class="flex flex-wrap items-baseline gap-x-1">
          不含手续费成本差
          <span class={cn("num font-medium", pnlTextClass(ov.exFeeRealizedCostDiffCny))}>
            {formatSignedCNY(ov.exFeeRealizedCostDiffCny)}
          </span>
          {#if ov.exFeeRealizedCostDiffPct}
            <span class={cn("num", pnlTextClass(ov.exFeeRealizedCostDiffPct))}>{formatSignedPct(ov.exFeeRealizedCostDiffPct)}</span>
          {/if}
        </span>
        <span>支付手续费 <span class="num font-medium text-warning-muted">{formatCNY(ov.totalPaymentFeeCny)}</span></span>
      </div>
    {/if}

    <!-- FX Loss Allowance + Conservation Check Bar -->
    <div class="grid grid-cols-1 gap-4 border-t border-border bg-surface-subtle/40 px-4 py-3.5 sm:px-6 lg:grid-cols-2 lg:gap-6">
      <!-- FX Allowance -->
      <div class="space-y-1.5">
        <div class="flex flex-wrap items-baseline justify-between gap-2 text-xs">
          <span class="font-body text-muted-foreground">
            汇损额度预算（<span class="num text-foreground">{formatCNY(ov.monthlyAllowanceCny)}</span>/月 ×
            <span class="num text-foreground">{ov.validBuyMonths}</span> 买入月 =
            <span class="num text-foreground">{formatCNY(ov.totalAllowanceCny)}</span>）
          </span>
          <span class="font-body text-muted-foreground">
            剩余 <span class={cn("num font-medium", decimalToNumber(ov.remainingAllowanceCny) < 0 ? "text-destructive-muted" : "text-foreground")}>{formatCNY(ov.remainingAllowanceCny)}</span>
          </span>
        </div>
        <div class="h-2 w-full overflow-hidden bg-paper-3">
          <div
            class={cn("almanac-bar-fill h-full", allowanceUsedPct >= 90 ? "bg-destructive" : "bg-primary")}
            style={`width: ${allowanceUsedPct}%`}
          ></div>
        </div>
      </div>

      <!-- Cost Conservation Bar -->
      <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
        <div class="flex items-center gap-2">
          {#if ov.conservationBalanced}
            <CheckCircle2 class="size-4 shrink-0 text-success-muted" aria-hidden="true" />
            <span class="font-body text-foreground">
              成本守恒已对齐：差额 <span class="num font-medium text-success-muted">{ov.conservationDiffCny}</span> CNY
            </span>
          {:else}
            <ShieldAlert class="size-4 shrink-0 text-destructive-muted" aria-hidden="true" />
            <span class="font-body text-destructive-muted">
              成本守恒偏差：<span class="num font-medium">{ov.conservationDiffCny}</span> CNY，请核对异常项
            </span>
          {/if}
        </div>
        <div class="flex flex-wrap items-center gap-3 text-muted-foreground">
          <span>闭环出金汇率 <span class="num text-foreground">{formatRate(ov.closedOfframpRate, 4)}</span></span>
          <span>累计返现 <span class="num text-foreground">{formatQty(ov.totalCashbackHkd, 2)} HKD</span> / <span class="num text-foreground">{formatQty(ov.totalCashbackUsdc, 2)} USDC</span></span>
          {#if !hasTotalPaymentFee}
            <span>支付手续费 <span class="num text-foreground">{formatCNY(ov.totalPaymentFeeCny)}</span></span>
          {/if}
        </div>
      </div>
    </div>
  </div>

  <!-- Alerts Banner (only when alerts exist) -->
  {#if ov.alerts.length > 0}
    <div class="almanac-sheet border-warning-border">
      <div class="surface-status-warning flex flex-wrap items-center justify-between gap-3 border-b px-4 py-2.5 sm:px-6">
        <div class="flex items-center gap-2 font-display text-sm font-semibold">
          <AlertTriangle class="size-4 shrink-0" aria-hidden="true" />
          <span>待核与异常提示（{ov.alerts.length} 项）</span>
        </div>
        {#if primaryAlertTarget}
          <Button type="button" variant="outline" size="sm" class="bg-sheet" onclick={() => onJumpTab(primaryAlertTarget)}>
            {primaryAlertLabel}
          </Button>
        {/if}
      </div>
      <div class="divide-y divide-border">
        {#each ov.alerts as al, idx (`${al.source}-${al.code}-${idx}`)}
          <div class="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-sm sm:px-6">
            <div class="flex min-w-0 flex-wrap items-center gap-2">
              <span class="num font-body text-xs font-medium text-foreground">{formatOfframpAlertLabel(al, workspace)}</span>
              <Badge variant={checkBadgeVariant(al.statusCode)}>{al.message}</Badge>
              {#if al.detail}
                <span class="font-body text-xs text-muted-foreground">{al.detail}</span>
              {/if}
            </div>
            {#if alertTargetTab(al) !== "overview"}
              <button
                type="button"
                onclick={() => onJumpTab(alertTargetTab(al))}
                class="focus-ring font-display text-xs font-medium text-primary-signal hover:underline"
              >
                查看 →
              </button>
            {/if}
          </div>
        {/each}
      </div>
    </div>
  {/if}

  <!-- 4-Layer Cost Conservation Flow Topology -->
  <OfframpFlowChart {workspace} {onJumpTab} />

  <!-- Pools Stacked Distribution + Realized Breakdown (2-column Almanac layout) -->
  <div class="grid grid-cols-1 gap-4 sm:gap-6 lg:grid-cols-2">
    <!-- Left: Pools Distribution -->
    <div class="almanac-sheet flex flex-col overflow-hidden">
      <div class="almanac-rule-firm flex flex-wrap items-baseline justify-between gap-1 px-4 py-3 sm:px-6">
        <h2 class="font-display text-base font-semibold">各资金池与成本分布</h2>
        <span class="font-body text-xs text-muted-foreground">已入账口径</span>
      </div>

      <!-- Cost Conservation Stacked Bar -->
      <div class="space-y-2 border-b border-border bg-surface-subtle/35 px-4 py-3.5 sm:px-6">
        <div
          class="flex h-2.5 w-full overflow-hidden bg-paper-3"
          role="img"
          aria-label="成本守恒构成比例条"
        >
          <div class="almanac-bar-fill flex h-full w-full">
            {#each conservationSegments as seg (seg.key)}
              {#if seg.pct > 0}
                <div
                  class="h-full transition-[width] duration-[var(--dur-chart)] ease-[var(--ease-expo-out)]"
                  style={`width: ${seg.pct}%; background-color: ${seg.color}`}
                  title={`${seg.label}: ${seg.pct.toFixed(1)}%`}
                ></div>
              {/if}
            {/each}
          </div>
        </div>
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs">
          {#each conservationSegments as seg (seg.key)}
            <span class="inline-flex items-center gap-1.5 text-muted-foreground">
              <span class="size-2 shrink-0" style={`background-color: ${seg.color}`} aria-hidden="true"></span>
              <span class="font-body">{seg.label}</span>
              <span class="num font-mono text-foreground">{seg.pct.toFixed(1)}%</span>
            </span>
          {/each}
        </div>
      </div>

      <!-- 2x2 Metric Grid -->
      <div class="grid flex-1 grid-cols-1 gap-px bg-border min-[360px]:grid-cols-2">
        {#each ov.pools as row (row.key)}
          <div class="flex min-w-0 flex-col justify-between gap-2 bg-card p-3.5 sm:p-5">
            <div class="flex items-start justify-between gap-2">
              <span class="min-w-0 font-body text-xs text-muted-foreground">{row.label}</span>
              {#if row.key === "direct_spend"}
                <span class="shrink-0 whitespace-nowrap rounded-pill bg-surface-subtle px-1.5 py-0.5 font-display text-[10px] text-muted-foreground">
                  已结转
                </span>
              {/if}
            </div>
            <div class="space-y-0.5">
              <p class="num font-mono text-lg font-medium tracking-tight text-foreground">
                {formatQty(row.quantity, 4)}
                <span class="ml-1 text-xs font-normal text-muted-foreground">{row.currency}</span>
              </p>
              <p class="font-body text-xs text-muted-foreground">
                对应成本 <span class="num font-mono text-foreground">{formatCNY(row.costCny)}</span>
              </p>
            </div>
          </div>
        {/each}
      </div>
    </div>

    <!-- Right: Realized P&L by Usage (bar breakdown list) -->
    <div class="almanac-sheet flex flex-col overflow-hidden">
      <div class="almanac-rule-firm flex flex-wrap items-baseline justify-between gap-1 px-4 py-3 sm:px-6">
        <h2 class="font-display text-base font-semibold">已实现盈亏按用途拆解</h2>
        <span class="font-body text-xs text-muted-foreground">负数表示汇损</span>
      </div>

      <div class="flex-1 divide-y divide-border">
        {#each breakdownItems as row, idx (row.key)}
          {const share = $derived(breakdownPeak > 0 ? Math.max(0, decimalToNumber(row.realizedCny)) / breakdownPeak : 0)}
          <div class="space-y-2 px-4 py-3 hover:bg-surface-subtle/35 sm:px-6">
            <div class="flex flex-wrap items-baseline justify-between gap-2">
              <div class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
                <span class="font-body text-sm font-medium text-foreground">{row.label}</span>
                {#if row.netQuantity && decimalToNumber(row.netQuantity) > 0}
                  <span class="num font-mono text-xs text-muted-foreground">
                    {formatQty(row.netQuantity, 2)} {row.currency}
                  </span>
                {/if}
                <span class="num font-mono text-xs text-muted-foreground">({row.count} 笔)</span>
              </div>
              <div class="num flex items-baseline gap-1.5 font-mono text-sm">
                <span class={cn("font-medium", pnlTextClass(row.costDiffCny))}>
                  {formatSignedCNY(row.costDiffCny)}
                </span>
                {#if row.costDiffPct}
                  <span class={cn("text-xs", pnlTextClass(row.costDiffPct))}>
                    {formatSignedPct(row.costDiffPct)}
                  </span>
                {/if}
              </div>
            </div>

            <div class="flex flex-col gap-1.5 sm:flex-row sm:items-center sm:gap-3">
              <div class="h-1.5 min-w-0 overflow-hidden bg-paper-3 sm:flex-1" aria-hidden="true">
                <div
                  class="almanac-bar-fill h-full"
                  style:--bar-index={idx}
                  style={`width: ${share * 100}%; min-width: ${share > 0 ? "2px" : "0"}; background-color: ${routeBarColor(idx)}`}
                ></div>
              </div>
              <span class="num min-w-0 font-mono text-xs text-muted-foreground">
                已实现 <span class="text-foreground">{formatCNY(row.realizedCny)}</span> / 成本 {formatCNY(row.realizedCostCny)}
              </span>
            </div>

            {#if (parseDecimalToCents(row.feeCny ?? "0") ?? 0) > 0 && row.exFeeCostDiffCny}
              <div class="flex flex-wrap items-baseline justify-between gap-2 font-body text-[11px] text-muted-foreground">
                <span>含支付手续费 <span class="num font-mono text-warning-muted">{formatCNY(row.feeCny)}</span></span>
                <span class="num font-mono">
                  不含手续费
                  <span class={cn("font-medium", pnlTextClass(row.exFeeCostDiffCny))}>
                    {formatSignedCNY(row.exFeeCostDiffCny)}
                  </span>{#if row.exFeeCostDiffPct}
                    <span class={pnlTextClass(row.exFeeCostDiffPct)}> ({formatSignedPct(row.exFeeCostDiffPct)})</span>
                  {/if}
                </span>
              </div>
            {/if}
          </div>
        {/each}
      </div>

      {#if breakdownTotal}
        <div class="border-t border-border bg-surface-subtle/50 px-4 py-3 sm:px-6">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-baseline gap-2">
              <span class="font-display text-sm font-semibold text-foreground">{breakdownTotal.label}</span>
              <span class="num font-mono text-xs text-muted-foreground">({breakdownTotal.count} 笔)</span>
            </div>
            <div class="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 text-right">
              <span class="num font-mono text-xs text-muted-foreground">
                已实现 <span class="text-foreground">{formatCNY(breakdownTotal.realizedCny)}</span> / 成本 {formatCNY(breakdownTotal.realizedCostCny)}
              </span>
              <span class={cn("num font-mono text-sm font-semibold", pnlTextClass(breakdownTotal.costDiffCny))}>
                {formatSignedCNY(breakdownTotal.costDiffCny)}
                {#if breakdownTotal.costDiffPct}
                  <span class="ml-1 text-xs font-normal">{formatSignedPct(breakdownTotal.costDiffPct)}</span>
                {/if}
              </span>
            </div>
          </div>

          {#if (parseDecimalToCents(breakdownTotal.feeCny ?? "0") ?? 0) > 0 && breakdownTotal.exFeeCostDiffCny}
            <div class="mt-2 flex flex-wrap items-baseline justify-between gap-2 border-t border-dashed border-border/80 pt-2 text-xs text-muted-foreground">
              <span class="font-body">
                累计支付手续费 <span class="num font-mono font-medium text-warning-muted">{formatCNY(breakdownTotal.feeCny)}</span>
              </span>
              <span class="num font-mono">
                不含手续费成本差
                <span class={cn("font-medium", pnlTextClass(breakdownTotal.exFeeCostDiffCny))}>
                  {formatSignedCNY(breakdownTotal.exFeeCostDiffCny)}
                </span>{#if breakdownTotal.exFeeCostDiffPct}
                  <span class={pnlTextClass(breakdownTotal.exFeeCostDiffPct)}> ({formatSignedPct(breakdownTotal.exFeeCostDiffPct)})</span>
                {/if}
              </span>
            </div>
          {/if}
        </div>
      {/if}
    </div>
  </div>

  <!-- Route Performance Cards -->
  <div class="almanac-sheet overflow-hidden">
    <div class="almanac-rule-firm flex flex-wrap items-baseline justify-between gap-2 px-4 py-3 sm:px-6">
      <h2 class="font-display text-base font-semibold">出金路线表现对比</h2>
      <span class="font-body text-xs text-muted-foreground">
        有效出金批次 <span class="num text-foreground">{ov.activeBatchCount}</span> 笔 ·
        未闭环 <span class="num text-foreground">{ov.openBatchCount}</span> 笔 ·
        跨批消费 <span class="num text-foreground">{ov.spendCrossBatchUsages}</span> 笔
      </span>
    </div>

    {#if visibleRouteStats.length === 0}
      <p class="px-4 py-8 text-center font-body text-sm text-muted-foreground sm:px-6">
        暂无有效出金路线记录
      </p>
    {:else}
      <div class={cn("grid -mb-px -mr-px bg-card", routeGridClass)}>
        {#each visibleRouteStats as st (st.routeSource)}
          {const closedRatio = $derived(st.count > 0 ? Math.min(100, Math.round((st.closedCount / st.count) * 1000) / 10) : 0)}
          <div class="flex flex-col justify-between gap-3.5 border-b border-r border-border bg-card p-4 hover:bg-surface-subtle/35 sm:p-5">
          <div class="flex items-center justify-between gap-2">
            <span class="font-display text-sm font-semibold text-foreground">{st.routeSource}</span>
            <Badge variant="secondary" class="num font-mono text-[11px]">{st.count} 笔</Badge>
          </div>

          <div class="flex items-baseline justify-between gap-3">
            <div>
              <p class="font-body text-[11px] text-muted-foreground">闭环汇率</p>
              <p class="num font-mono text-xl font-medium tracking-tight text-foreground">
                {formatRate(st.closedRate, 4)}
              </p>
            </div>
            <div class="text-right">
              <p class="font-body text-[11px] text-muted-foreground">成本差 CNY</p>
              <p class={cn("num font-mono text-sm font-medium", pnlTextClass(st.costDiffCny))}>
                {formatSignedCNY(st.costDiffCny)}
              </p>
              {#if st.costDiffPct}
                <p class={cn("num font-mono text-[11px]", pnlTextClass(st.costDiffPct))}>
                  {formatSignedPct(st.costDiffPct)}
                </p>
              {/if}
            </div>
          </div>

          <div class="space-y-1 border-t border-border pt-2.5 text-xs">
            <div class="flex items-baseline justify-between gap-2">
              <span class="font-body text-muted-foreground">总 / 已闭环 USDT</span>
              <span class="num font-mono text-foreground">
                {formatQty(st.totalUsdt, 2)}
                <span class="text-muted-foreground"> / {formatQty(st.closedUsdt, 2)}</span>
              </span>
            </div>
            <div class="flex items-baseline justify-between gap-2">
              <span class="font-body text-muted-foreground">已实现 CNY</span>
              <span class="num font-mono text-foreground">{formatCNY(st.realizedCny)}</span>
            </div>
          </div>

          <div class="space-y-1">
            <div class="flex items-baseline justify-between text-[11px] text-muted-foreground">
              <span class="font-body">闭环进度</span>
              <span class="num font-mono text-foreground">{st.closedCount} / {st.count}</span>
            </div>
            <div class="h-1.5 w-full bg-paper-3">
              <div class="h-full bg-primary" style={`width: ${closedRatio}%`}></div>
            </div>
          </div>
        </div>
      {/each}
      </div>
    {/if}
  </div>

  <!-- Priority Open Batches (compact todo rows, shown only when non-empty) -->
  {#if priorityBatches.length > 0}
    <div class="almanac-sheet overflow-hidden">
      <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-2 px-4 py-3 sm:px-6">
        <div class="flex items-baseline gap-2">
          <h2 class="font-display text-base font-semibold">未闭环与待处理批次</h2>
          <span class="num font-mono text-xs text-muted-foreground">{priorityBatches.length} 笔</span>
        </div>
        <Button type="button" variant="outline" size="sm" onclick={() => onJumpTab("batches")}>
          管理全部批次
        </Button>
      </div>

      <div class="divide-y divide-border">
        {#each priorityBatches as b (b.id)}
          <div class="flex flex-col gap-2 px-4 py-3 hover:bg-surface-subtle/40 sm:px-6 md:flex-row md:items-center md:justify-between">
            <div class="flex min-w-0 flex-wrap items-center gap-2">
              <button
                type="button"
                onclick={() => onEditBatch(b)}
                class="focus-ring inline-flex items-center gap-1.5 text-sm font-semibold text-foreground hover:underline hover:decoration-primary-signal"
              >
                <span class="num font-mono">{b.withdrawalDate}</span>
                <span class="font-body">{b.routeSource}</span>
              </button>
              <span class="font-body text-xs text-muted-foreground">{ROUTE_TYPE_LABELS[b.routeType]}</span>
              <Badge variant={closureBadgeVariant(b.closureStatusCode)}>{b.closureStatus}</Badge>
              {#if b.checkStatus && b.checkStatusCode !== "ok"}
                <Badge variant={checkBadgeVariant(b.checkStatusCode)}>{b.checkStatus}</Badge>
              {/if}
            </div>

            <dl class="batch-totals grid shrink-0 gap-x-4 gap-y-1 text-xs md:text-right">
              <div>
                <dt>起始 USDT</dt>
                <dd class="num">{formatQty(b.startUsdt, 2)}</dd>
              </div>
              <div>
                <dt>当前余额</dt>
                <dd class="num">
                  {#if b.currentBalance}
                    {formatQty(b.currentBalance, 2)} <span class="text-xs text-muted-foreground">{b.currentCurrency}</span>
                  {:else}
                    —
                  {/if}
                </dd>
              </div>
              <div>
                <dt>成本差</dt>
                <dd class={cn("num font-medium", pnlTextClass(b.costDiffCny))}>{formatSignedCNY(b.costDiffCny)}</dd>
              </div>
            </dl>
          </div>
        {/each}
      </div>
    </div>
  {/if}
</div>

<style>
  .metrics > div { container-type: inline-size; }
  .amount { font-size: clamp(var(--text-xs), min(13cqi, 156cqi / var(--amount-chars)), var(--text-xl)); }
  @media (width < 23rem) {
    .metrics[data-long="true"] { grid-template-columns: 1fr; }
  }
  .batch-totals dt { color: var(--color-muted); }
  .batch-totals dd { font-size: var(--text-sm); }
  @media (width < 32rem) {
    .batch-totals > div {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
      gap: var(--space-xs);
    }
  }
  @media (width >= 32rem) {
    .batch-totals { grid-template-columns: 1fr 1.35fr 1fr; }
  }
  @media (width >= 48rem) {
    .batch-totals { width: min(65%, 30rem); }
  }
</style>
