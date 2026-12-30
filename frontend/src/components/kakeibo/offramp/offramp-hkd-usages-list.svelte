<script lang="ts">
  import { Layers, Pencil, Trash2 } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import {
    checkBadgeVariant,
    entryModeBadgeVariant,
    formatCashbackRatePct,
    formatHKDUsageLabel,
    formatQty,
    formatRate,
    formatSignedCNY,
    formatSignedPct,
    HKD_ENTRY_MODE_LABELS,
    HKD_USAGE_TYPE_LABELS,
    pnlTextClass
  } from "@/components/kakeibo/offramp/formatters";
  import OfframpExFeeStrip from "@/components/kakeibo/offramp/offramp-ex-fee-strip.svelte";
  import { decimalToNumber, formatCNY, parseDecimalToCents } from "@/lib/format";
  import type { ComputedHKDUsage } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    hkdUsages = [],
    showExFeeCompare = $bindable(true),
    onOpenAllocations,
    onEdit,
    onDelete
  }: {
    hkdUsages: ComputedHKDUsage[];
    showExFeeCompare?: boolean;
    onOpenAllocations: (u: ComputedHKDUsage) => void;
    onEdit: (u: ComputedHKDUsage) => void;
    onDelete: (u: ComputedHKDUsage) => void;
  } = $props();

  let hkdFilter = $state<"all" | "card_spend" | "fx_to_cny" | "attention">("all");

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

  const hkdFeeCount = $derived(filteredHKD.filter((u) => hasPaymentFee(u.feeCny)).length);
</script>

<div class="almanac-sheet overflow-hidden">
  <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
    <div class="space-y-0.5">
      <h2 class="font-display text-base font-semibold">HKD 去向</h2>
      <p class="font-body text-xs text-muted-foreground">
        刷卡消费返现截断抵扣净用量后按入池顺序 FIFO 分摊。
      </p>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <label class="inline-flex cursor-pointer items-center gap-1.5 border border-border bg-surface-subtle px-2.5 py-1 font-display text-xs font-medium text-foreground select-none">
        <input
          type="checkbox"
          bind:checked={showExFeeCompare}
          class="size-3.5 accent-[var(--color-accent)]"
        />
        <span>不含手续费对照</span>
        {#if hkdFeeCount > 0}
          <span class="num font-mono text-[11px] text-muted-foreground">({hkdFeeCount})</span>
        {/if}
      </label>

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
                  onclick={() => onOpenAllocations(u)}
                  title={u.allocations.length > 0 ? `查看关联批次（${u.allocations.length} 批）` : "暂无关联批次"}
                  aria-label={u.allocations.length > 0 ? `查看 ${formatHKDUsageLabel(u)} 关联批次（${u.allocations.length} 批）` : `${formatHKDUsageLabel(u)} 暂无关联批次`}
                >
                  <Layers class="size-3.5" aria-hidden="true" />
                </Button>
                <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEdit(u)} title="编辑" aria-label={`编辑 ${formatHKDUsageLabel(u)}`}>
                  <Pencil class="size-3.5" aria-hidden="true" />
                </Button>
                <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDelete(u)} title="删除" aria-label={`删除 ${formatHKDUsageLabel(u)}`}>
                  <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
                </Button>
              </div>
            </div>
          </div>

          {#if showExFeeCompare && hasPaymentFee(u.feeCny) && u.grossSpendCny}
            <OfframpExFeeStrip
              feeCny={u.feeCny}
              grossSpendCny={u.grossSpendCny}
              exFeeRate={u.exFeeEffectiveRateCnyPerHkd}
              exFeeCostDiffCny={u.exFeeCostDiffCny}
              exFeeCostDiffPct={u.exFeeCostDiffPct}
              spacerClass="w-[7.25rem]"
            />
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>
