<script lang="ts">
  import { Pencil, Plus, Trash2 } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import {
    checkBadgeVariant,
    formatCashbackRatePct,
    formatCostPeriodLabel,
    formatQty,
    formatRate,
    formatSignedCNY,
    formatSignedPct,
    formatUSDTUsageLabel,
    pnlTextClass
  } from "@/components/kakeibo/offramp/formatters";
  import OfframpExFeeStrip from "@/components/kakeibo/offramp/offramp-ex-fee-strip.svelte";
  import { decimalToNumber, formatCNY, parseDecimalToCents } from "@/lib/format";
  import type { ComputedUSDTUsage, OfframpChannel } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    channels = [],
    usdtUsages = [],
    showExFeeCompare = $bindable(true),
    onAdd,
    onEdit,
    onDelete
  }: {
    channels?: OfframpChannel[];
    usdtUsages: ComputedUSDTUsage[];
    showExFeeCompare?: boolean;
    onAdd?: () => void;
    onEdit: (u: ComputedUSDTUsage) => void;
    onDelete: (u: ComputedUSDTUsage) => void;
  } = $props();

  const channelByCode = $derived(new Map(channels.map((c) => [c.code, c])));

  function resolveCurrency(code: string): string {
    return channelByCode.get(code)?.currency?.trim().toUpperCase() || "USDC";
  }

  function hasPaymentFee(feeCny?: string | null): boolean {
    return (parseDecimalToCents(feeCny ?? "0") ?? 0) > 0;
  }

  const reversedUSDT = $derived([...usdtUsages].reverse());
  const usdtFeeCount = $derived(reversedUSDT.filter((u) => hasPaymentFee(u.feeCny)).length);
</script>

<div class="almanac-sheet overflow-hidden">
  <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
    <div class="space-y-0.5">
      <h2 class="font-display text-base font-semibold">USDT 去向</h2>
      <p class="font-body text-xs text-muted-foreground">
        直接扣减 USDT 原池库存，按消费月上月末原池均价结转成本。
      </p>
    </div>

    <label class="inline-flex min-h-9 cursor-pointer items-center gap-1.5 rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-display text-xs font-medium text-foreground select-none focus-within:outline-2 focus-within:outline-[var(--ring)] pointer-coarse:min-h-10">
      <input
        type="checkbox"
        bind:checked={showExFeeCompare}
        class="size-3.5 accent-[var(--color-accent)]"
      />
      <span>不含手续费对照</span>
      {#if usdtFeeCount > 0}
        <span class="num font-mono text-[11px] text-muted-foreground">({usdtFeeCount})</span>
      {/if}
    </label>
  </div>

  {#if reversedUSDT.length === 0}
    <div class="flex flex-col items-center justify-center gap-3 px-6 py-12 text-center">
      <p class="font-body text-sm text-muted-foreground">暂无 USDT 去向记录。</p>
      {#if onAdd}
        <Button type="button" variant="outline" size="sm" onclick={onAdd}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>新增 USDT 去向</span>
        </Button>
      {/if}
    </div>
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
            <div class="flex shrink-0 flex-wrap items-center justify-between gap-2.5 md:gap-4 lg:flex-nowrap lg:justify-end">
              <div class="grid w-full grid-cols-2 items-start gap-x-4 gap-y-2 text-left sm:grid-cols-4 sm:text-right md:w-auto md:grid-cols-[11.5rem_8.5rem_6.5rem_6.5rem] md:gap-x-4 xl:gap-x-5">
                <div>
                  <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">净用 {resolveCurrency(u.channelCode)}</p>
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

              <div class="ml-auto inline-flex w-full shrink-0 items-center justify-end gap-1 border-t border-border/60 pt-2 md:ml-0 md:w-auto md:border-t-0 md:pt-0">
                <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-foreground" onclick={() => onEdit(u)} title="编辑" aria-label={`编辑 ${formatUSDTUsageLabel(u)}`}>
                  <Pencil class="size-3.5" aria-hidden="true" />
                </Button>
                <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-destructive-muted" onclick={() => onDelete(u)} title="删除" aria-label={`删除 ${formatUSDTUsageLabel(u)}`}>
                  <Trash2 class="size-3.5" aria-hidden="true" />
                </Button>
              </div>
            </div>
          </div>

          {#if showExFeeCompare && hasPaymentFee(u.feeCny) && u.grossSpendCny}
            <OfframpExFeeStrip
              feeCny={u.feeCny}
              grossSpendCny={u.grossSpendCny}
              exFeeRate={u.exFeeEffectiveRateCny}
              exFeeCostDiffCny={u.exFeeCostDiffCny}
              exFeeCostDiffPct={u.exFeeCostDiffPct}
              spacerClass="w-[4.75rem]"
            />
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>
