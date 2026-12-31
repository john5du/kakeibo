<script lang="ts">
  import { Layers, Pencil, Trash2 } from "@lucide/svelte";
  import OfframpRecord from "./offramp-record.svelte";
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
  import { decimalToNumber, formatCNY, maxCNYLength, parseDecimalToCents } from "@/lib/format";
  import { slidingIndicator } from "@/lib/sliding-indicator";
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

    {#if hkdUsages.length > 0}
      <div class="flex flex-wrap items-center gap-2">
        {#if hkdFeeCount > 0}
          <label class="inline-flex min-h-9 cursor-pointer items-center gap-1.5 rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-display text-xs font-medium text-foreground select-none focus-within:outline-2 focus-within:outline-[var(--ring)] pointer-coarse:min-h-11">
            <input
              type="checkbox"
              bind:checked={showExFeeCompare}
              class="size-3.5 accent-[var(--color-accent)]"
            />
            <span>不含手续费对照</span>
            <span class="num font-mono text-[11px] text-muted-foreground">({hkdFeeCount})</span>
          </label>
        {/if}

        <div
          {@attach slidingIndicator()}
          class="relative inline-flex max-w-full overflow-x-auto rounded-pill border border-border bg-surface-subtle p-0.5 text-xs"
        >
          <span
            aria-hidden="true"
            class="almanac-indicator-pill pointer-events-none absolute z-0 rounded-pill bg-card ring-1 ring-border"
          ></span>
          {#each [
            { id: "all", label: "全部" },
            { id: "card_spend", label: "刷卡消费" },
            { id: "fx_to_cny", label: "换汇 / 计划" },
            { id: "attention", label: `待核 (${attentionCount})` }
          ] as f (f.id)}
            <button
              type="button"
              aria-pressed={hkdFilter === f.id}
              onclick={() => (hkdFilter = f.id as typeof hkdFilter)}
              class={cn(
                "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 shrink-0 items-center rounded-pill px-1.5 py-1 font-display min-[375px]:px-2.5 pointer-coarse:min-h-11",
                hkdFilter === f.id
                  ? "font-semibold text-foreground"
                  : "font-medium text-muted-foreground hover:text-foreground"
              )}
            >
              {f.label}
            </button>
          {/each}
        </div>
      </div>
    {/if}
  </div>

  {#if filteredHKD.length === 0}
    <div class="flex flex-col items-center justify-center gap-3 px-6 py-12 text-center">
      <p class="font-body text-sm text-muted-foreground">{hkdUsages.length ? "暂无匹配的 HKD 去向记录。" : "暂无 HKD 去向记录。"}</p>
    </div>
  {:else}
    <div class="divide-y divide-border">
      {#each filteredHKD as u (u.id)}
        <div class={cn(u.entryMode === "excluded" && "opacity-60")}>
          <OfframpRecord
            kind="usage"
            longAmounts={maxCNYLength(u.realizedCny ?? "0", u.allocatedCostCny ?? "0", u.costDiffCny ?? "0") > 13}
          >
            {#snippet identity()}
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
                    <button
                      type="button"
                      class="focus-ring inline-flex items-center gap-1 text-primary-signal hover:underline"
                      onclick={() => onOpenAllocations(u)}
                      aria-label={`查看 ${formatHKDUsageLabel(u)} 关联批次（${u.allocations.length} 批）`}
                    >
                      <Layers class="size-3.5" aria-hidden="true" />
                      分摊 {u.allocations.length} 批
                    </button>
                  {/if}
                  {#if !showExFeeCompare && hasPaymentFee(u.feeCny)}
                    <span>手续费 <span class="num font-mono text-warning-muted">{formatCNY(u.feeCny)}</span></span>
                  {/if}
                </div>
              {/if}
              {#if u.note || u.auditNote}
                <p class="font-body text-xs text-muted-foreground">{u.auditNote || u.note}</p>
              {/if}
            {/snippet}
            {#snippet figures()}
              <div>
                <p class="font-body text-xs text-muted-foreground">净用 HKD</p>
                <p class="num font-mono text-sm font-medium text-foreground">
                  {formatQty(u.netUsedHkd ?? u.usedHkd, 2)}
                </p>
                {#if u.cashbackHkd && decimalToNumber(u.cashbackHkd) > 0}
                  <p class="num font-mono text-xs text-muted-foreground">
                    <span class="inline-block">毛 {formatQty(u.usedHkd, 2)}</span> <span class="inline-block">返 -{formatQty(u.cashbackHkd, 2)}</span>
                  </p>
                {/if}
              </div>

              <div>
                <p class="font-body text-xs text-muted-foreground">已实现 CNY</p>
                <p class="num font-mono text-sm text-foreground">
                  {u.realizedCny ? formatCNY(u.realizedCny) : "—"}
                </p>
                {#if u.allocatedCostCny}
                  <p class="num font-mono text-xs text-muted-foreground">
                    成本 {formatCNY(u.allocatedCostCny)}
                  </p>
                {/if}
              </div>

              <div>
                <p class="font-body text-xs text-muted-foreground">有效 / 成本汇率</p>
                <p class="num font-mono text-sm text-foreground">
                  {formatRate(u.effectiveRateCnyPerHkd, 4)}
                </p>
                {#if u.costRateCnyPerHkd}
                  <p class="num font-mono text-xs text-muted-foreground">
                    成本 {formatRate(u.costRateCnyPerHkd, 4)}
                  </p>
                {/if}
              </div>

              <div>
                <p class="font-body text-xs text-muted-foreground">成本差 / 比例</p>
                <p class={cn("num font-mono text-sm font-medium", pnlTextClass(u.costDiffCny))}>
                  {formatSignedCNY(u.costDiffCny)}
                </p>
                {#if u.costDiffPct}
                  <p class={cn("num font-mono text-xs", pnlTextClass(u.costDiffPct))}>
                    {formatSignedPct(u.costDiffPct)}
                  </p>
                {/if}
              </div>
            {/snippet}
            {#snippet actions()}
              <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-foreground" onclick={() => onEdit(u)} title="编辑" aria-label={`编辑 ${formatHKDUsageLabel(u)}`}>
                <Pencil class="size-3.5" aria-hidden="true" />
              </Button>
              <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-destructive-muted" onclick={() => onDelete(u)} title="删除" aria-label={`删除 ${formatHKDUsageLabel(u)}`}>
                <Trash2 class="size-3.5" aria-hidden="true" />
              </Button>
            {/snippet}
          </OfframpRecord>

          {#if showExFeeCompare && hasPaymentFee(u.feeCny) && u.grossSpendCny}
            <OfframpExFeeStrip
              feeCny={u.feeCny}
              grossSpendCny={u.grossSpendCny}
              exFeeRate={u.exFeeEffectiveRateCnyPerHkd}
              exFeeCostDiffCny={u.exFeeCostDiffCny}
              exFeeCostDiffPct={u.exFeeCostDiffPct}
            />
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>
