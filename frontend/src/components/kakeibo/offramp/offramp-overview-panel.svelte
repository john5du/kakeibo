<script lang="ts">
  import { AlertTriangle, CheckCircle2, ChevronDown, ChevronRight, ShieldAlert } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import {
    checkBadgeVariant,
    closureBadgeVariant,
    formatQty,
    formatRate,
    formatSignedCNY,
    formatSignedPct,
    pnlTextClass
  } from "@/components/kakeibo/offramp/formatters";
  import { decimalToNumber, formatCNY } from "@/lib/format";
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

  let showClosedArchive = $state(false);

  const priorityBatches = $derived(
    workspace.batches
      .filter((b) => b.priorityScore < 1_000_000_000)
      .sort((a, b) => a.priorityScore - b.priorityScore)
  );

  const closedBatches = $derived(
    workspace.batches
      .filter((b) => b.closureStatusCode === "closed" && b.recordStatus !== "void")
      .reverse()
  );

  const allowanceUsedPct = $derived.by(() => {
    const total = decimalToNumber(ov.totalAllowanceCny);
    if (total <= 0) return 0;
    const loss = Math.max(0, -decimalToNumber(ov.realizedCostDiffCny));
    return Math.min(100, Math.round((loss / total) * 1000) / 10);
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
</script>

<div class="space-y-4 sm:space-y-6">
  <!-- Top 4 Core KPIs + Conservation & FX Allowance Strip -->
  <div class="almanac-sheet">
    <div class="grid grid-cols-1 divide-y divide-border sm:grid-cols-2 sm:divide-y-0 lg:grid-cols-4 lg:divide-x">
      <div class="space-y-1 p-4 sm:p-5">
        <p class="font-body text-xs text-muted-foreground">原池持仓均价 (CNY/USDT)</p>
        <p class="num font-mono text-2xl font-medium tracking-tight text-foreground">
          {formatRate(ov.poolAvgCostCnyPerUsdt, 6)}
        </p>
        <p class="font-body text-xs text-muted-foreground">
          历史累计买价 <span class="num text-foreground">{formatRate(ov.historicalBuyAvg, 4)}</span>
        </p>
      </div>

      <div class="space-y-1 border-border p-4 sm:border-l sm:p-5 lg:border-l-0">
        <p class="font-body text-xs text-muted-foreground">当前 USDT / USDC 持仓</p>
        <p class="num font-mono text-2xl font-medium tracking-tight text-foreground">
          {formatQty(ov.holdingUsdt, 3)}
        </p>
        <p class="font-body text-xs text-muted-foreground">
          含未消费直刷额度 · 最新期次 <span class="num text-foreground">{ov.latestPeriodCode || "—"}</span>
        </p>
      </div>

      <div class="space-y-1 border-border p-4 sm:border-t sm:p-5 lg:border-t-0">
        <p class="font-body text-xs text-muted-foreground">原池持仓总成本</p>
        <p class="num font-mono text-2xl font-medium tracking-tight text-foreground">
          {formatCNY(ov.holdingCostCny)}
        </p>
        <p class="font-body text-xs text-muted-foreground">
          不含 HKD 池与在途 · 累计投入 <span class="num text-foreground">{formatCNY(ov.totalInvestedCny)}</span>
        </p>
      </div>

      <div class="space-y-1 border-border p-4 sm:border-t sm:border-l sm:p-5 lg:border-t-0 lg:border-l-0">
        <p class="font-body text-xs text-muted-foreground">已实现成本差（负数=汇损）</p>
        <div class="flex flex-wrap items-baseline gap-2">
          <p class={cn("num font-mono text-2xl font-medium tracking-tight", pnlTextClass(ov.realizedCostDiffCny))}>
            {formatSignedCNY(ov.realizedCostDiffCny)}
          </p>
          {#if ov.realizedCostDiffPct}
            <span class={cn("num font-mono text-xs", pnlTextClass(ov.realizedCostDiffPct))}>
              {formatSignedPct(ov.realizedCostDiffPct)}
            </span>
          {/if}
        </div>
        <p class="font-body text-xs text-muted-foreground">
          已实现 <span class="num text-foreground">{formatCNY(ov.realizedCny)}</span> / 结转成本
          <span class="num text-foreground">{formatCNY(ov.totalRealizedCostCny)}</span>
        </p>
      </div>
    </div>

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
        <div class="h-2 w-full bg-paper-3">
          <div
            class={cn("h-full transition-all", allowanceUsedPct >= 90 ? "bg-destructive" : "bg-primary")}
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
        </div>
      </div>
    </div>
  </div>

  <!-- Alerts Banner (only when alerts exist) -->
  {#if ov.alerts.length > 0}
    <div class="almanac-sheet border-warning-border">
      <div class="surface-status-warning flex items-center justify-between gap-3 border-b px-4 py-2.5 sm:px-6">
        <div class="flex items-center gap-2 font-display text-sm font-semibold">
          <AlertTriangle class="size-4 shrink-0" aria-hidden="true" />
          <span>待核与异常提示（{ov.alerts.length} 项）</span>
        </div>
        {#if primaryAlertTarget}
          <Button type="button" variant="outline" size="sm" onclick={() => onJumpTab(primaryAlertTarget)}>
            {primaryAlertLabel}
          </Button>
        {/if}
      </div>
      <div class="divide-y divide-border">
        {#each ov.alerts as al, idx (`${al.source}-${al.code}-${idx}`)}
          <div class="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-sm sm:px-6">
            <div class="flex min-w-0 flex-wrap items-center gap-2">
              <span class="num font-mono text-xs font-medium text-foreground">{al.code}</span>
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

  <!-- Pools + Realized Breakdown (2-column Almanac print layout) -->
  <div class="grid grid-cols-1 gap-4 sm:gap-6 lg:grid-cols-2">
    <!-- Left: Pools Breakdown -->
    <div class="almanac-sheet overflow-hidden">
      <div class="almanac-rule-firm flex items-baseline justify-between px-4 py-3 sm:px-6">
        <h2 class="font-display text-base font-semibold">各资金池余额与成本</h2>
        <span class="font-body text-xs text-muted-foreground">已入账口径</span>
      </div>
      <div class="overflow-x-auto">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-border bg-surface-subtle/50 font-body text-xs text-muted-foreground">
            <tr>
              <th class="px-4 py-2 sm:px-6">资金类别</th>
              <th class="px-3 py-2 text-right">余额数量</th>
              <th class="px-3 py-2">币种</th>
              <th class="px-4 py-2 text-right sm:px-6">对应成本 CNY</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            {#each ov.pools as row (row.key)}
              <tr class="hover:bg-surface-subtle/40">
                <td class="px-4 py-2.5 font-body text-foreground sm:px-6">{row.label}</td>
                <td class="num px-3 py-2.5 text-right font-mono text-foreground">{formatQty(row.quantity, 4)}</td>
                <td class="num px-3 py-2.5 font-mono text-xs text-muted-foreground">{row.currency}</td>
                <td class="num px-4 py-2.5 text-right font-mono text-foreground sm:px-6">{formatCNY(row.costCny)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>

    <!-- Right: Realized P&L by Usage -->
    <div class="almanac-sheet overflow-hidden">
      <div class="almanac-rule-firm flex items-baseline justify-between px-4 py-3 sm:px-6">
        <h2 class="font-display text-base font-semibold">已实现盈亏按用途拆解</h2>
        <span class="font-body text-xs text-muted-foreground">统一负数亏损</span>
      </div>
      <div class="overflow-x-auto">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-border bg-surface-subtle/50 font-body text-xs text-muted-foreground">
            <tr>
              <th class="px-4 py-2 sm:px-6">用途</th>
              <th class="px-2 py-2 text-right">已实现</th>
              <th class="px-2 py-2 text-right">结转成本</th>
              <th class="px-2 py-2 text-right">成本差</th>
              <th class="px-4 py-2 text-right sm:px-6">比例 / 笔</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            {#each ov.realizedBreakdown as row (row.key)}
              <tr class={cn("hover:bg-surface-subtle/40", row.key === "total" && "bg-surface-subtle/50 font-medium")}>
                <td class="px-4 py-2.5 font-body text-foreground sm:px-6">
                  <span>{row.label}</span>
                  {#if row.netQuantity && decimalToNumber(row.netQuantity) > 0}
                    <span class="num ml-1.5 font-mono text-xs text-muted-foreground">
                      ({formatQty(row.netQuantity, 2)} {row.currency})
                    </span>
                  {/if}
                </td>
                <td class="num px-2 py-2.5 text-right font-mono text-foreground whitespace-nowrap">{formatCNY(row.realizedCny)}</td>
                <td class="num px-2 py-2.5 text-right font-mono text-muted-foreground whitespace-nowrap">{formatCNY(row.realizedCostCny)}</td>
                <td class={cn("num px-2 py-2.5 text-right font-mono whitespace-nowrap", pnlTextClass(row.costDiffCny))}>
                  {formatSignedCNY(row.costDiffCny)}
                </td>
                <td class="num px-4 py-2.5 text-right font-mono text-xs whitespace-nowrap sm:px-6">
                  <span class={pnlTextClass(row.costDiffPct)}>{formatSignedPct(row.costDiffPct)}</span>
                  <span class="ml-1.5 text-muted-foreground">({row.count})</span>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  </div>

  <!-- Route Performance Table -->
  <div class="almanac-sheet overflow-hidden">
    <div class="almanac-rule-firm flex flex-wrap items-baseline justify-between gap-2 px-4 py-3 sm:px-6">
      <h2 class="font-display text-base font-semibold">出金路线表现对比</h2>
      <span class="font-body text-xs text-muted-foreground">
        有效出金批次 <span class="num text-foreground">{ov.activeBatchCount}</span> 笔 ·
        未闭环 <span class="num text-foreground">{ov.openBatchCount}</span> 笔 ·
        跨批消费 <span class="num text-foreground">{ov.spendCrossBatchUsages}</span> 笔
      </span>
    </div>
    <div class="overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead class="border-b border-border bg-surface-subtle/50 font-body text-xs text-muted-foreground">
          <tr>
            <th class="px-4 py-2 sm:px-6">路线来源</th>
            <th class="px-3 py-2 text-right">笔数</th>
            <th class="px-3 py-2 text-right">总 USDT</th>
            <th class="px-3 py-2 text-right">已闭环 USDT</th>
            <th class="px-3 py-2 text-right">已实现 CNY</th>
            <th class="px-3 py-2 text-right">闭环汇率</th>
            <th class="px-3 py-2 text-right">成本差 CNY</th>
            <th class="px-4 py-2 text-right sm:px-6">已闭环 / 未完成</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-border">
          {#each ov.routeStats as st (st.routeSource)}
            <tr class="hover:bg-surface-subtle/40">
              <td class="px-4 py-2.5 font-display font-medium text-foreground sm:px-6">{st.routeSource}</td>
              <td class="num px-3 py-2.5 text-right font-mono">{st.count}</td>
              <td class="num px-3 py-2.5 text-right font-mono">{formatQty(st.totalUsdt, 3)}</td>
              <td class="num px-3 py-2.5 text-right font-mono text-muted-foreground">{formatQty(st.closedUsdt, 3)}</td>
              <td class="num px-3 py-2.5 text-right font-mono">{formatCNY(st.realizedCny)}</td>
              <td class="num px-3 py-2.5 text-right font-mono text-foreground">{formatRate(st.closedRate, 4)}</td>
              <td class={cn("num px-3 py-2.5 text-right font-mono", pnlTextClass(st.costDiffCny))}>
                {formatSignedCNY(st.costDiffCny)}
                {#if st.costDiffPct}
                  <span class="ml-1 text-xs">({formatSignedPct(st.costDiffPct)})</span>
                {/if}
              </td>
              <td class="num px-4 py-2.5 text-right font-mono text-xs text-muted-foreground sm:px-6">
                {st.closedCount} / {st.openCount}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  <!-- Priority Open Batches -->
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

    {#if priorityBatches.length === 0}
      <p class="px-6 py-8 text-center font-body text-sm text-muted-foreground">当前所有有效出金批次均已闭环。</p>
    {:else}
      <div class="overflow-x-auto">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-border bg-surface-subtle/50 font-body text-xs text-muted-foreground">
            <tr>
              <th class="px-4 py-2 sm:px-6">批次号</th>
              <th class="px-3 py-2">状态</th>
              <th class="px-3 py-2 text-right">起始 USDT</th>
              <th class="px-3 py-2 text-right">当前余额</th>
              <th class="px-3 py-2 text-right">已实现 CNY</th>
              <th class="px-3 py-2 text-right">成本差 CNY</th>
              <th class="px-4 py-2 text-right sm:px-6">检查</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            {#each priorityBatches as b (b.id)}
              <tr class="hover:bg-surface-subtle/40">
                <td class="px-4 py-2.5 sm:px-6">
                  <button
                    type="button"
                    onclick={() => onEditBatch(b)}
                    class="focus-ring num font-mono text-sm font-medium text-foreground hover:underline hover:decoration-primary-signal"
                  >
                    {b.batchCode}
                  </button>
                  <span class="ml-2 font-body text-xs text-muted-foreground">{b.routeSource}</span>
                </td>
                <td class="px-3 py-2.5">
                  <Badge variant={closureBadgeVariant(b.closureStatusCode)}>{b.closureStatus}</Badge>
                </td>
                <td class="num px-3 py-2.5 text-right font-mono">{formatQty(b.startUsdt, 2)}</td>
                <td class="num px-3 py-2.5 text-right font-mono">
                  {#if b.currentBalance}
                    {formatQty(b.currentBalance, 2)} <span class="text-xs text-muted-foreground">{b.currentCurrency}</span>
                  {:else}
                    <span class="text-muted-foreground">—</span>
                  {/if}
                </td>
                <td class="num px-3 py-2.5 text-right font-mono">{b.realizedCny ? formatCNY(b.realizedCny) : "—"}</td>
                <td class={cn("num px-3 py-2.5 text-right font-mono", pnlTextClass(b.costDiffCny))}>
                  {formatSignedCNY(b.costDiffCny)}
                </td>
                <td class="px-4 py-2.5 text-right sm:px-6">
                  <Badge variant={checkBadgeVariant(b.checkStatusCode)}>{b.checkStatus || "OK"}</Badge>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>

  <!-- Collapsible Closed Batches Archive -->
  {#if closedBatches.length > 0}
    <div class="almanac-sheet overflow-hidden">
      <button
        type="button"
        onclick={() => (showClosedArchive = !showClosedArchive)}
        class="focus-ring-inset flex w-full items-center justify-between px-4 py-3 text-left hover:bg-surface-subtle/50 sm:px-6"
      >
        <span class="flex items-center gap-2 font-display text-sm font-semibold text-foreground">
          {#if showClosedArchive}
            <ChevronDown class="size-4 text-muted-foreground" aria-hidden="true" />
          {:else}
            <ChevronRight class="size-4 text-muted-foreground" aria-hidden="true" />
          {/if}
          <span>已闭环历史归档</span>
          <span class="num font-mono text-xs font-normal text-muted-foreground">{closedBatches.length} 笔</span>
        </span>
        <span class="font-body text-xs text-muted-foreground">{showClosedArchive ? "收起" : "展开查看"}</span>
      </button>

      {#if showClosedArchive}
        <div class="overflow-x-auto border-t border-border">
          <table class="w-full text-left text-sm">
            <thead class="border-b border-border bg-surface-subtle/50 font-body text-xs text-muted-foreground">
              <tr>
                <th class="px-4 py-2 sm:px-6">批次号</th>
                <th class="px-3 py-2">日期</th>
                <th class="px-3 py-2 text-right">起始 USDT</th>
                <th class="px-3 py-2 text-right">整批成本</th>
                <th class="px-3 py-2 text-right">已实现 CNY</th>
                <th class="px-3 py-2 text-right">实际综合汇率</th>
                <th class="px-4 py-2 text-right sm:px-6">成本差 / 比例</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              {#each closedBatches as b (b.id)}
                <tr class="hover:bg-surface-subtle/40">
                  <td class="num px-4 py-2.5 font-mono font-medium sm:px-6">{b.batchCode}</td>
                  <td class="num px-3 py-2.5 font-mono text-xs text-muted-foreground">{b.withdrawalDate}</td>
                  <td class="num px-3 py-2.5 text-right font-mono">{formatQty(b.startUsdt, 2)}</td>
                  <td class="num px-3 py-2.5 text-right font-mono text-muted-foreground">{b.batchTotalCostCny ? formatCNY(b.batchTotalCostCny) : "—"}</td>
                  <td class="num px-3 py-2.5 text-right font-mono">{b.realizedCny ? formatCNY(b.realizedCny) : "—"}</td>
                  <td class="num px-3 py-2.5 text-right font-mono text-foreground">{formatRate(b.actualCombinedRate, 4)}</td>
                  <td class={cn("num px-4 py-2.5 text-right font-mono sm:px-6", pnlTextClass(b.costDiffCny))}>
                    {formatSignedCNY(b.costDiffCny)}
                    <span class="ml-1 text-xs">({formatSignedPct(b.costDiffPct)})</span>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>
  {/if}
</div>
