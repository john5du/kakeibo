<script lang="ts">
  import { FileSpreadsheet, Layers, Pencil, Plus, Trash2 } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import {
    Dialog,
    DialogBody,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle
  } from "@/components/ui/dialog";
  import {
    buildDuplicateBatchDateRouteKeys,
    checkBadgeVariant,
    entryModeBadgeVariant,
    formatBatchRefLabel,
    formatCashbackRatePct,
    formatCostPeriodLabel,
    formatHKDUsageLabel,
    formatQty,
    formatRate,
    formatSignedCNY,
    formatSignedPct,
    formatUSDTUsageLabel,
    HKD_ENTRY_MODE_LABELS,
    HKD_USAGE_TYPE_LABELS,
    pnlTextClass
  } from "@/components/kakeibo/offramp/formatters";
  import { decimalToNumber, formatCNY, parseDecimalToCents } from "@/lib/format";
  import type {
    ComputedAllocation,
    ComputedBatch,
    ComputedHKDUsage,
    ComputedUSDTUsage,
    OfframpHKDUsageType
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    subView = $bindable<"usdt" | "hkd">("usdt"),
    batches = [],
    hkdUsages = [],
    usdtUsages = [],
    allocations = [],
    onAddHKD,
    onEditHKD,
    onDeleteHKD,
    onAddUSDT,
    onEditUSDT,
    onDeleteUSDT
  }: {
    subView?: "usdt" | "hkd";
    batches?: ComputedBatch[];
    hkdUsages: ComputedHKDUsage[];
    usdtUsages: ComputedUSDTUsage[];
    allocations: ComputedAllocation[];
    onAddHKD: () => void;
    onEditHKD: (u: ComputedHKDUsage) => void;
    onDeleteHKD: (u: ComputedHKDUsage) => void;
    onAddUSDT: () => void;
    onEditUSDT: (u: ComputedUSDTUsage) => void;
    onDeleteUSDT: (u: ComputedUSDTUsage) => void;
  } = $props();

  let hkdFilter = $state<"all" | "card_spend" | "fx_to_cny" | "attention">("all");
  let showExFeeCompare = $state(true);

  const batchById = $derived(new Map(batches.map((b) => [b.id, b])));
  const batchByCode = $derived(new Map(batches.map((b) => [b.batchCode, b])));
  const duplicateBatchKeys = $derived(buildDuplicateBatchDateRouteKeys(batches));

  function resolveBatchDisplay(batchId: number, batchCode: string): string {
    const batch = batchById.get(batchId) ?? batchByCode.get(batchCode);
    return formatBatchRefLabel(batch, batchCode, duplicateBatchKeys);
  }

  function hasPaymentFee(feeCny?: string | null): boolean {
    return (parseDecimalToCents(feeCny ?? "0") ?? 0) > 0;
  }

  function hasHkdRowMeta(u: ComputedHKDUsage): boolean {
    return Boolean(
      (u.channelCode && u.appliedCashbackRate) ||
        u.ledgerTxCount ||
        u.allocations.length > 0 ||
        (!showExFeeCompare && hasPaymentFee(u.feeCny))
    );
  }

  let allocDialogOpen = $state(false);
  let allocUsageId = $state<number | null>(null);
  const allocUsage = $derived(
    allocUsageId !== null ? hkdUsages.find((u) => u.id === allocUsageId) ?? null : null
  );

  let auditDialogOpen = $state(false);
  let auditModeFilter = $state<"all" | "auto" | "pinned">("all");

  const attentionCount = $derived(hkdUsages.filter((u) => u.needsAttention).length);

  const filteredHKD = $derived.by(() => {
    const rev = [...hkdUsages].reverse();
    switch (hkdFilter) {
      case "card_spend":
        return rev.filter((u) => u.usageType === "card_spend");
      case "fx_to_cny":
        return rev.filter((u) => u.usageType === "fx_to_cny" || u.usageType === "planned_fx");
      case "attention":
        return rev.filter((u) => u.needsAttention);
      default:
        return rev;
    }
  });

  const reversedUSDT = $derived([...usdtUsages].reverse());
  const reversedAllocs = $derived([...allocations].reverse());
  const hkdFeeCount = $derived(filteredHKD.filter((u) => hasPaymentFee(u.feeCny)).length);
  const usdtFeeCount = $derived(reversedUSDT.filter((u) => hasPaymentFee(u.feeCny)).length);

  const filteredAuditAllocs = $derived.by(() => {
    switch (auditModeFilter) {
      case "auto":
        return reversedAllocs.filter((a) => a.mode === "auto");
      case "pinned":
        return reversedAllocs.filter((a) => a.mode === "pinned");
      default:
        return reversedAllocs;
    }
  });

  function openHkdAllocations(u: ComputedHKDUsage) {
    allocUsageId = u.id;
    allocDialogOpen = true;
  }
</script>

{#snippet exFeeToggle(count: number)}
  <label class="inline-flex cursor-pointer items-center gap-1.5 border border-border bg-surface-subtle px-2.5 py-1 font-display text-xs font-medium text-foreground select-none">
    <input
      type="checkbox"
      bind:checked={showExFeeCompare}
      class="size-3.5 accent-[var(--color-accent)]"
    />
    <span>不含手续费对照</span>
    {#if count > 0}
      <span class="num font-mono text-[11px] text-muted-foreground">({count})</span>
    {/if}
  </label>
{/snippet}

{#snippet exFeeCompareStrip(params: {
  feeCny: string;
  grossSpendCny: string;
  exFeeRate?: string | null;
  exFeeCostDiffCny?: string | null;
  exFeeCostDiffPct?: string | null;
  spacerClass: string;
})}
  <div class="border-t border-dashed border-border/80 bg-surface-subtle/35 px-4 py-2 sm:px-6">
    <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 text-xs md:hidden">
      <span class="font-body text-muted-foreground">
        不含手续费 <span class="num font-mono text-warning-muted">(费 {formatCNY(params.feeCny)})</span>
      </span>
      <div class="num flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5 font-mono">
        <span class="text-foreground">实付 {formatCNY(params.grossSpendCny)}</span>
        <span class="text-muted-foreground">
          汇率 <span class="text-foreground">{formatRate(params.exFeeRate, 4)}</span>
        </span>
        {#if params.exFeeCostDiffCny}
          <span class={pnlTextClass(params.exFeeCostDiffCny)}>
            {formatSignedCNY(params.exFeeCostDiffCny)}{#if params.exFeeCostDiffPct} ({formatSignedPct(params.exFeeCostDiffPct)}){/if}
          </span>
        {/if}
      </div>
    </div>

    <div class="hidden items-center justify-between gap-4 md:flex lg:justify-end">
      <div class="grid grid-cols-[11.5rem_8.5rem_6.5rem_6.5rem] items-start gap-x-4 text-right xl:gap-x-5">
        <div>
          <p class="font-body text-xs whitespace-nowrap text-muted-foreground">不含手续费</p>
          <p class="num font-mono text-[11px] whitespace-nowrap text-warning-muted">
            支付手续费 {formatCNY(params.feeCny)}
          </p>
        </div>
        <div>
          <p class="num font-mono text-xs whitespace-nowrap text-foreground">
            {formatCNY(params.grossSpendCny)}
          </p>
          <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">含费实付总额</p>
        </div>
        <div>
          <p class="num font-mono text-xs whitespace-nowrap text-foreground">
            {formatRate(params.exFeeRate, 4)}
          </p>
          <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">不含费汇率</p>
        </div>
        <div>
          {#if params.exFeeCostDiffCny}
            <p class={cn("num font-mono text-xs font-medium whitespace-nowrap", pnlTextClass(params.exFeeCostDiffCny))}>
              {formatSignedCNY(params.exFeeCostDiffCny)}
            </p>
            {#if params.exFeeCostDiffPct}
              <p class={cn("num font-mono text-[11px] whitespace-nowrap", pnlTextClass(params.exFeeCostDiffPct))}>
                {formatSignedPct(params.exFeeCostDiffPct)}
              </p>
            {/if}
          {:else}
            <p class="num font-mono text-xs whitespace-nowrap text-muted-foreground">—</p>
          {/if}
        </div>
      </div>
      <div class={cn("shrink-0", params.spacerClass)} aria-hidden="true"></div>
    </div>
  </div>
{/snippet}

<div class="space-y-4">
  <!-- Sub-view Switcher -->
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div class="inline-flex border border-rule-2 bg-card p-0.5 text-sm">
      <button
        type="button"
        onclick={() => (subView = "usdt")}
        class={cn(
          "focus-ring-inset px-3 py-1.5 font-display text-xs font-medium sm:text-sm",
          subView === "usdt" ? "bg-foreground text-card" : "text-muted-foreground hover:text-foreground"
        )}
      >
        USDT 直刷 <span class="num ml-1 opacity-75">{usdtUsages.length}</span>
      </button>
      <button
        type="button"
        onclick={() => (subView = "hkd")}
        class={cn(
          "focus-ring-inset px-3 py-1.5 font-display text-xs font-medium sm:text-sm",
          subView === "hkd" ? "bg-foreground text-card" : "text-muted-foreground hover:text-foreground"
        )}
      >
        HKD 去向 <span class="num ml-1 opacity-75">{hkdUsages.length}</span>
      </button>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <Button
        type="button"
        variant="outline"
        size="sm"
        onclick={() => (auditDialogOpen = true)}
      >
        <FileSpreadsheet class="size-3.5" aria-hidden="true" />
        <span>FIFO 分摊审计 <span class="num ml-0.5 opacity-75">({allocations.length})</span></span>
      </Button>
      {#if subView === "usdt"}
        <Button type="button" variant="outline" size="sm" onclick={onAddUSDT}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>新增 USDT 直刷</span>
        </Button>
      {:else}
        <Button type="button" variant="outline" size="sm" onclick={onAddHKD}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>新增 HKD 去向</span>
        </Button>
      {/if}
    </div>
  </div>

  <!-- 1. HKD Usages -->
  {#if subView === "hkd"}
    <div class="almanac-sheet overflow-hidden">
      <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
        <div class="space-y-0.5">
          <h2 class="font-display text-base font-semibold">HKD 去向</h2>
          <p class="font-body text-xs text-muted-foreground">
            刷卡消费返现截断抵扣净用量后按入池顺序 FIFO 分摊。
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          {@render exFeeToggle(hkdFeeCount)}

          <div class="inline-flex border border-border bg-surface-subtle p-0.5 text-xs">
            {#each [
              { id: "all", label: "全部" },
              { id: "card_spend", label: "刷卡消费" },
              { id: "fx_to_cny", label: "换汇 / 计划" },
              { id: "attention", label: `待核 (${attentionCount})` }
            ] as f (f.id)}
              <button
                type="button"
                onclick={() => (hkdFilter = f.id as typeof hkdFilter)}
                class={cn(
                  "focus-ring-inset px-2.5 py-1 font-display font-medium transition-colors",
                  hkdFilter === f.id ? "bg-card text-foreground" : "text-muted-foreground hover:text-foreground"
                )}
              >
                {f.label}
              </button>
            {/each}
          </div>
        </div>
      </div>

      {#if filteredHKD.length === 0}
        <p class="px-6 py-12 text-center font-body text-sm text-muted-foreground">暂无匹配的 HKD 去向记录。</p>
      {:else}
        <div class="divide-y divide-border">
          {#each filteredHKD as u (u.id)}
            <div class={cn(u.entryMode === "excluded" && "opacity-60")}>
              <div class="flex flex-col gap-3 px-4 py-3.5 hover:bg-surface-subtle/40 sm:px-6 lg:flex-row lg:items-center lg:justify-between">
                <!-- Left identity & metadata -->
                <div class="min-w-0 space-y-1.5">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="num font-mono text-sm font-semibold text-foreground">
                      {u.periodInput || "未填日期"}
                    </span>
                    <span class="font-body text-sm font-medium text-foreground">
                      {HKD_USAGE_TYPE_LABELS[u.usageType]}
                    </span>
                    {#if u.channelCode}
                      <Badge variant="outline" class="font-mono text-[11px]">{u.channelCode}</Badge>
                    {/if}
                    <Badge variant={entryModeBadgeVariant(u.entryMode)} class="text-[11px]">
                      {HKD_ENTRY_MODE_LABELS[u.entryMode]}
                    </Badge>
                    {#if u.splitCount > 1}
                      <Badge variant="outline" class="text-[11px]">跨 {u.splitCount} 批</Badge>
                    {/if}
                    <Badge variant={checkBadgeVariant(u.checkStatusCode)} class="text-[11px]">
                      {u.checkStatus || "OK"}
                    </Badge>
                  </div>

                  {#if hasHkdRowMeta(u)}
                    <div class="flex flex-wrap items-center gap-x-3 gap-y-1 font-body text-xs text-muted-foreground">
                      {#if u.channelCode && u.appliedCashbackRate}
                        <span>返现 <span class="num text-foreground">{formatCashbackRatePct(u.appliedCashbackRate)}</span></span>
                      {/if}
                      {#if u.ledgerTxCount}
                        <span>账本 <span class="num text-foreground">{u.ledgerTxCount}</span> 笔</span>
                      {/if}
                      {#if u.allocations.length > 0}
                        <span>分摊 <span class="num text-foreground">{u.allocations.length}</span> 批</span>
                      {/if}
                      {#if !showExFeeCompare && hasPaymentFee(u.feeCny)}
                        <span>手续费 <span class="num font-mono text-warning-muted">{formatCNY(u.feeCny)}</span></span>
                      {/if}
                    </div>
                  {/if}
                  {#if u.note || u.auditNote}
                    <p class="font-body text-xs text-muted-foreground">{u.auditNote || u.note}</p>
                  {/if}
                </div>

                <!-- Right aligned metrics + actions -->
                <div class="flex shrink-0 flex-wrap items-center justify-between gap-4 lg:flex-nowrap lg:justify-end">
                  <div class="grid w-full grid-cols-2 items-start gap-x-4 gap-y-2 text-right sm:grid-cols-4 md:w-auto md:grid-cols-[11.5rem_8.5rem_6.5rem_6.5rem] md:gap-x-4 xl:gap-x-5">
                    <div>
                      <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">净用 HKD</p>
                      <p class="num font-mono text-sm font-medium whitespace-nowrap text-foreground">
                        {formatQty(u.netUsedHkd ?? u.usedHkd, 2)}
                      </p>
                      {#if u.cashbackHkd && decimalToNumber(u.cashbackHkd) > 0}
                        <p class="num font-mono text-[11px] whitespace-nowrap text-muted-foreground">
                          毛 {formatQty(u.usedHkd, 2)} · 返 -{formatQty(u.cashbackHkd, 2)}
                        </p>
                      {/if}
                    </div>

                    <div>
                      <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">已实现 CNY</p>
                      <p class="num font-mono text-sm whitespace-nowrap text-foreground">
                        {u.realizedCny ? formatCNY(u.realizedCny) : "—"}
                      </p>
                      {#if u.allocatedCostCny}
                        <p class="num font-mono text-[11px] whitespace-nowrap text-muted-foreground">
                          成本 {formatCNY(u.allocatedCostCny)}
                        </p>
                      {/if}
                    </div>

                    <div>
                      <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">有效 / 成本汇率</p>
                      <p class="num font-mono text-sm whitespace-nowrap text-foreground">
                        {formatRate(u.effectiveRateCnyPerHkd, 4)}
                      </p>
                      {#if u.costRateCnyPerHkd}
                        <p class="num font-mono text-[11px] whitespace-nowrap text-muted-foreground">
                          成本 {formatRate(u.costRateCnyPerHkd, 4)}
                        </p>
                      {/if}
                    </div>

                    <div>
                      <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">成本差 / 比例</p>
                      <p class={cn("num font-mono text-sm font-medium whitespace-nowrap", pnlTextClass(u.costDiffCny))}>
                        {formatSignedCNY(u.costDiffCny)}
                      </p>
                      {#if u.costDiffPct}
                        <p class={cn("num font-mono text-[11px] whitespace-nowrap", pnlTextClass(u.costDiffPct))}>
                          {formatSignedPct(u.costDiffPct)}
                        </p>
                      {/if}
                    </div>
                  </div>

                  <div class="inline-flex shrink-0 items-center gap-1">
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      disabled={u.allocations.length === 0}
                      onclick={() => openHkdAllocations(u)}
                      title={u.allocations.length > 0 ? `查看关联批次（${u.allocations.length} 批）` : "暂无关联批次"}
                      aria-label={u.allocations.length > 0 ? `查看 ${formatHKDUsageLabel(u)} 关联批次（${u.allocations.length} 批）` : `${formatHKDUsageLabel(u)} 暂无关联批次`}
                    >
                      <Layers class="size-3.5" aria-hidden="true" />
                    </Button>
                    <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditHKD(u)} title="编辑" aria-label={`编辑 ${formatHKDUsageLabel(u)}`}>
                      <Pencil class="size-3.5" aria-hidden="true" />
                    </Button>
                    <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteHKD(u)} title="删除" aria-label={`删除 ${formatHKDUsageLabel(u)}`}>
                      <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
                    </Button>
                  </div>
                </div>
              </div>

              {#if showExFeeCompare && hasPaymentFee(u.feeCny) && u.grossSpendCny}
                {@render exFeeCompareStrip({
                  feeCny: u.feeCny,
                  grossSpendCny: u.grossSpendCny,
                  exFeeRate: u.exFeeEffectiveRateCnyPerHkd,
                  exFeeCostDiffCny: u.exFeeCostDiffCny,
                  exFeeCostDiffPct: u.exFeeCostDiffPct,
                  spacerClass: "w-[7.25rem]"
                })}
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>
  {:else}
    <!-- 2. USDT Direct-Spend Usages -->
    <div class="almanac-sheet overflow-hidden">
      <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
        <div class="space-y-0.5">
          <h2 class="font-display text-base font-semibold">USDT 直刷</h2>
          <p class="font-body text-xs text-muted-foreground">
            直接扣减 USDT 原池库存，按消费月上月末原池均价结转成本。
          </p>
        </div>

        {@render exFeeToggle(usdtFeeCount)}
      </div>

      {#if reversedUSDT.length === 0}
        <p class="px-6 py-12 text-center font-body text-sm text-muted-foreground">暂无 USDT 直刷记录。</p>
      {:else}
        <div class="divide-y divide-border">
          {#each reversedUSDT as u (u.id)}
            <div>
              <div class="flex flex-col gap-3 px-4 py-3.5 hover:bg-surface-subtle/40 sm:px-6 lg:flex-row lg:items-center lg:justify-between">
                <!-- Left identity & metadata -->
                <div class="min-w-0 space-y-1.5">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="num font-mono text-sm font-semibold text-foreground">{u.periodInput}</span>
                    <Badge variant="outline" class="font-mono text-[11px]">{u.channelCode}</Badge>
                    {#if u.isCashbackRateLocked}
                      <Badge variant="secondary" class="text-[11px]">锁定</Badge>
                    {/if}
                    <Badge variant={checkBadgeVariant(u.checkStatusCode)} class="text-[11px]">
                      {u.checkStatus}
                    </Badge>
                  </div>

                  <div class="flex flex-wrap items-center gap-x-3 gap-y-1 font-body text-xs text-muted-foreground">
                    <span>返现 <span class="num text-foreground">{formatCashbackRatePct(u.appliedCashbackRate)}</span></span>
                    <span>取价 <span class="num font-mono text-foreground">{formatCostPeriodLabel(u.pricingPeriodCode)}</span></span>
                    {#if u.ledgerTxCount}
                      <span>账本 <span class="num text-foreground">{u.ledgerTxCount}</span> 笔</span>
                    {/if}
                    {#if !showExFeeCompare && hasPaymentFee(u.feeCny)}
                      <span>手续费 <span class="num font-mono text-warning-muted">{formatCNY(u.feeCny)}</span></span>
                    {/if}
                  </div>
                  {#if u.note}
                    <p class="font-body text-xs text-muted-foreground">{u.note}</p>
                  {/if}
                </div>

                <!-- Right aligned metrics + actions -->
                <div class="flex shrink-0 flex-wrap items-center justify-between gap-4 lg:flex-nowrap lg:justify-end">
                  <div class="grid w-full grid-cols-2 items-start gap-x-4 gap-y-2 text-right sm:grid-cols-4 md:w-auto md:grid-cols-[11.5rem_8.5rem_6.5rem_6.5rem] md:gap-x-4 xl:gap-x-5">
                    <div>
                      <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">净用 USDC</p>
                      <p class="num font-mono text-sm font-medium whitespace-nowrap text-foreground">{formatQty(u.netUsdc, 3)}</p>
                      {#if u.cashbackUsdc && decimalToNumber(u.cashbackUsdc) > 0}
                        <p class="num font-mono text-[11px] whitespace-nowrap text-muted-foreground">
                          毛 {formatQty(u.grossUsdc, 3)} · 返 -{formatQty(u.cashbackUsdc, 2)}
                        </p>
                      {:else}
                        <p class="num font-mono text-[11px] whitespace-nowrap text-muted-foreground">
                          毛 {formatQty(u.grossUsdc, 3)}
                        </p>
                      {/if}
                    </div>

                    <div>
                      <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">已实现 CNY</p>
                      <p class="num font-mono text-sm whitespace-nowrap text-foreground">{formatCNY(u.spendCny)}</p>
                      <p class="num font-mono text-[11px] whitespace-nowrap text-muted-foreground">
                        {u.netCostCny ? `成本 ${formatCNY(u.netCostCny)}` : "成本 —"}
                      </p>
                    </div>

                    <div>
                      <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">有效 / 取价均价</p>
                      <p class="num font-mono text-sm whitespace-nowrap text-foreground">
                        {formatRate(u.effectiveRateCny, 4)}
                      </p>
                      <p class="num font-mono text-[11px] whitespace-nowrap text-muted-foreground">
                        均价 {formatRate(u.prevMonthUnitCost, 4)}
                      </p>
                    </div>

                    <div>
                      <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">成本差 / 比例</p>
                      <p class={cn("num font-mono text-sm font-medium whitespace-nowrap", pnlTextClass(u.costDiffCny))}>
                        {formatSignedCNY(u.costDiffCny)}
                      </p>
                      {#if u.costDiffPct}
                        <p class={cn("num font-mono text-[11px] whitespace-nowrap", pnlTextClass(u.costDiffPct))}>
                          {formatSignedPct(u.costDiffPct)}
                        </p>
                      {/if}
                    </div>
                  </div>

                  <div class="inline-flex shrink-0 items-center gap-1">
                    <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditUSDT(u)} title="编辑" aria-label={`编辑 ${formatUSDTUsageLabel(u)}`}>
                      <Pencil class="size-3.5" aria-hidden="true" />
                    </Button>
                    <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteUSDT(u)} title="删除" aria-label={`删除 ${formatUSDTUsageLabel(u)}`}>
                      <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
                    </Button>
                  </div>
                </div>
              </div>

              {#if showExFeeCompare && hasPaymentFee(u.feeCny) && u.grossSpendCny}
                {@render exFeeCompareStrip({
                  feeCny: u.feeCny,
                  grossSpendCny: u.grossSpendCny,
                  exFeeRate: u.exFeeEffectiveRateCny,
                  exFeeCostDiffCny: u.exFeeCostDiffCny,
                  exFeeCostDiffPct: u.exFeeCostDiffPct,
                  spacerClass: "w-[4.75rem]"
                })}
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>
  {/if}
</div>

<!-- Single HKD Usage Associated Batches Dialog -->
<Dialog bind:open={allocDialogOpen}>
  <DialogContent size="md" class="sm:w-[min(52rem,94vw)] sm:max-w-[52rem]">
    {#if allocUsage}
      <DialogHeader>
        <DialogTitle>{formatHKDUsageLabel(allocUsage)} · 关联出金批次</DialogTitle>
        <DialogDescription>
          结算日 <span class="num font-mono text-foreground">{allocUsage.settlementDate || "—"}</span> · {HKD_USAGE_TYPE_LABELS[allocUsage.usageType]}{#if allocUsage.channelCode} · <span class="font-mono text-foreground">{allocUsage.channelCode}</span>{/if} · 共分摊 <span class="num font-mono text-foreground">{allocUsage.allocations.length}</span> 批
        </DialogDescription>
      </DialogHeader>
      <DialogBody class="space-y-3">
        <div class="almanac-well grid grid-cols-2 gap-3 p-3.5 text-xs sm:grid-cols-4">
          <div class="space-y-0.5">
            <span class="font-body text-muted-foreground">净用 HKD</span>
            <p class="num font-mono text-sm font-medium text-foreground">
              {formatQty(allocUsage.netUsedHkd ?? allocUsage.usedHkd, 2)}
            </p>
            {#if allocUsage.cashbackHkd && decimalToNumber(allocUsage.cashbackHkd) > 0}
              <p class="num font-mono text-[11px] text-muted-foreground">
                毛 {formatQty(allocUsage.usedHkd, 2)} · 返 -{formatQty(allocUsage.cashbackHkd, 2)}
              </p>
            {/if}
          </div>
          <div class="space-y-0.5">
            <span class="font-body text-muted-foreground">已实现 / 成本 CNY</span>
            <p class="num font-mono text-sm text-foreground">
              {allocUsage.realizedCny ? formatCNY(allocUsage.realizedCny) : "—"}
            </p>
            <p class="num font-mono text-[11px] text-muted-foreground">
              成本 {allocUsage.allocatedCostCny ? formatCNY(allocUsage.allocatedCostCny) : "—"}
            </p>
          </div>
          <div class="space-y-0.5">
            <span class="font-body text-muted-foreground">有效 / 成本汇率 (CNY/HKD)</span>
            <p class="num font-mono text-sm text-foreground">
              {formatRate(allocUsage.effectiveRateCnyPerHkd, 4)}
            </p>
            <p class="num font-mono text-[11px] text-muted-foreground">
              成本 {formatRate(allocUsage.costRateCnyPerHkd, 4)}
            </p>
          </div>
          <div class="space-y-0.5">
            <span class="font-body text-muted-foreground">成本差 / 比例</span>
            <p class={cn("num font-mono text-sm font-medium", pnlTextClass(allocUsage.costDiffCny))}>
              {formatSignedCNY(allocUsage.costDiffCny)}
            </p>
            {#if allocUsage.costDiffPct}
              <p class={cn("num font-mono text-[11px]", pnlTextClass(allocUsage.costDiffPct))}>
                {formatSignedPct(allocUsage.costDiffPct)}
              </p>
            {/if}
          </div>
        </div>

        {#if hasPaymentFee(allocUsage.feeCny) && allocUsage.grossSpendCny}
          <div class="flex flex-wrap items-baseline justify-between gap-2 border border-dashed border-border bg-surface-subtle/35 px-3.5 py-2 text-xs">
            <span class="font-body text-muted-foreground">
              不含手续费对照（支付手续费 <span class="num font-mono text-warning-muted">{formatCNY(allocUsage.feeCny)}</span>）
            </span>
            <div class="num flex flex-wrap items-baseline gap-x-3 gap-y-0.5 font-mono">
              <span class="text-muted-foreground">实付 <span class="text-foreground">{formatCNY(allocUsage.grossSpendCny)}</span></span>
              <span class="text-muted-foreground">汇率 <span class="text-foreground">{formatRate(allocUsage.exFeeEffectiveRateCnyPerHkd, 4)}</span></span>
              {#if allocUsage.exFeeCostDiffCny}
                <span class={cn("font-medium", pnlTextClass(allocUsage.exFeeCostDiffCny))}>
                  {formatSignedCNY(allocUsage.exFeeCostDiffCny)}{#if allocUsage.exFeeCostDiffPct} ({formatSignedPct(allocUsage.exFeeCostDiffPct)}){/if}
                </span>
              {/if}
            </div>
          </div>
        {/if}

        {#if allocUsage.allocations.length === 0}
          <p class="py-8 text-center font-body text-sm text-muted-foreground">暂无关联出金批次。</p>
        {:else}
          <div class="overflow-x-auto border border-border">
            <table class="w-full text-left text-xs">
              <thead class="border-b border-border bg-surface-subtle/50 font-body text-muted-foreground">
                <tr>
                  <th class="px-3 py-2 whitespace-nowrap">出金批次</th>
                  <th class="px-2 py-2 whitespace-nowrap">方式</th>
                  <th class="px-2 py-2 text-right whitespace-nowrap">分摊 HKD</th>
                  <th class="px-2 py-2 text-right whitespace-nowrap">批次单价 (CNY/HKD)</th>
                  <th class="px-2 py-2 text-right whitespace-nowrap">分摊成本 CNY</th>
                  <th class="px-2 py-2 text-right whitespace-nowrap">已实现 CNY</th>
                  <th class="px-3 py-2 text-right whitespace-nowrap">成本差 / 比例</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-border bg-card">
                {#each allocUsage.allocations as a (`${a.batchCode}-${a.legIndex}`)}
                  <tr class="hover:bg-surface-subtle/40">
                    <td class="num px-3 py-2 font-medium whitespace-nowrap">{resolveBatchDisplay(a.batchId, a.batchCode)}</td>
                    <td class="px-2 py-2 whitespace-nowrap">
                      <Badge variant={a.mode === "pinned" ? "outline" : "info"} class="text-[10px]">
                        {a.mode === "pinned" ? "原批次" : "FIFO"}
                        {#if a.splitCount > 1} {a.legIndex}/{a.splitCount}{/if}
                      </Badge>
                    </td>
                    <td class="num px-2 py-2 text-right font-mono whitespace-nowrap">{formatQty(a.allocatedHkd, 2)}</td>
                    <td class="num px-2 py-2 text-right font-mono text-muted-foreground whitespace-nowrap">{formatRate(a.unitCostCny, 6)}</td>
                    <td class="num px-2 py-2 text-right font-mono text-muted-foreground whitespace-nowrap">{formatCNY(a.allocatedCostCny)}</td>
                    <td class="num px-2 py-2 text-right font-mono whitespace-nowrap">{formatCNY(a.realizedCny)}</td>
                    <td class={cn("num px-3 py-2 text-right font-mono whitespace-nowrap", pnlTextClass(a.pnlCny))}>
                      {formatSignedCNY(a.pnlCny)} ({formatSignedPct(a.costDiffPct)})
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </DialogBody>
      <DialogFooter>
        <Button type="button" variant="outline" onclick={() => (allocDialogOpen = false)}>关闭</Button>
      </DialogFooter>
    {/if}
  </DialogContent>
</Dialog>

<!-- Full FIFO Allocation Audit Dialog -->
<Dialog bind:open={auditDialogOpen}>
  <DialogContent size="md" class="sm:w-[min(64rem,94vw)] sm:max-w-[64rem]">
    <DialogHeader>
      <DialogTitle>HKD 池分摊审计明细</DialogTitle>
      <DialogDescription>
        共 <span class="num font-mono text-foreground">{allocations.length}</span> 条记录。由引擎每次实时计算生成，展示每笔 HKD 去向如何匹配到具体出金批次。
      </DialogDescription>
    </DialogHeader>
    <DialogBody class="space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="inline-flex border border-border bg-surface-subtle p-0.5 text-xs">
          {#each [
            { id: "all", label: `全部 (${reversedAllocs.length})` },
            { id: "auto", label: "自动 FIFO" },
            { id: "pinned", label: "原批次" }
          ] as f (f.id)}
            <button
              type="button"
              onclick={() => (auditModeFilter = f.id as typeof auditModeFilter)}
              class={cn(
                "focus-ring-inset px-2.5 py-1 font-display font-medium transition-colors",
                auditModeFilter === f.id ? "bg-card text-foreground" : "text-muted-foreground hover:text-foreground"
              )}
            >
              {f.label}
            </button>
          {/each}
        </div>
      </div>

      {#if filteredAuditAllocs.length === 0}
        <p class="py-10 text-center font-body text-sm text-muted-foreground">暂无匹配的 HKD 分摊记录。</p>
      {:else}
        <div class="overflow-x-auto border border-border">
          <table class="w-full text-left text-xs">
            <thead class="border-b border-border bg-surface-subtle/50 font-body text-muted-foreground">
              <tr>
                <th class="px-3 py-2 whitespace-nowrap">结算日</th>
                <th class="px-2 py-2 whitespace-nowrap">类型 / 渠道</th>
                <th class="px-2 py-2 whitespace-nowrap">出金批次</th>
                <th class="px-2 py-2 whitespace-nowrap">方式</th>
                <th class="px-2 py-2 text-right whitespace-nowrap">分摊 HKD</th>
                <th class="px-2 py-2 text-right whitespace-nowrap">批次单价</th>
                <th class="px-2 py-2 text-right whitespace-nowrap">分摊成本 CNY</th>
                <th class="px-2 py-2 text-right whitespace-nowrap">已实现 CNY</th>
                <th class="px-3 py-2 text-right whitespace-nowrap">成本差 / 比例</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border bg-card">
              {#each filteredAuditAllocs as a (`${a.usageCode}-${a.batchCode}-${a.legIndex}`)}
                <tr class="hover:bg-surface-subtle/40">
                  <td class="num px-3 py-2 font-mono font-medium whitespace-nowrap">{a.settlementDate}</td>
                  <td class="px-2 py-2 font-body whitespace-nowrap">
                    {HKD_USAGE_TYPE_LABELS[a.usageType as OfframpHKDUsageType] ?? a.usageType}
                    {#if a.channelCode}<span class="ml-1 font-mono text-muted-foreground">· {a.channelCode}</span>{/if}
                  </td>
                  <td class="num px-2 py-2 whitespace-nowrap">{resolveBatchDisplay(a.batchId, a.batchCode)}</td>
                  <td class="px-2 py-2 whitespace-nowrap">
                    <Badge variant={a.mode === "pinned" ? "outline" : "info"} class="text-[10px]">
                      {a.mode === "pinned" ? "原批次" : "FIFO"}
                      {#if a.splitCount > 1} {a.legIndex}/{a.splitCount}{/if}
                    </Badge>
                  </td>
                  <td class="num px-2 py-2 text-right font-mono whitespace-nowrap">{formatQty(a.allocatedHkd, 2)}</td>
                  <td class="num px-2 py-2 text-right font-mono text-muted-foreground whitespace-nowrap">{formatRate(a.unitCostCny, 6)}</td>
                  <td class="num px-2 py-2 text-right font-mono text-muted-foreground whitespace-nowrap">{formatCNY(a.allocatedCostCny)}</td>
                  <td class="num px-2 py-2 text-right font-mono whitespace-nowrap">{formatCNY(a.realizedCny)}</td>
                  <td class={cn("num px-3 py-2 text-right font-mono whitespace-nowrap", pnlTextClass(a.pnlCny))}>
                    {formatSignedCNY(a.pnlCny)} ({formatSignedPct(a.costDiffPct)})
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </DialogBody>
    <DialogFooter>
      <Button type="button" variant="outline" onclick={() => (auditDialogOpen = false)}>关闭</Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
