<script lang="ts">
  import { ArrowLeftRight } from "@lucide/svelte";
  import EmptyState from "@/components/ui/empty-state.svelte";
  import OfframpRowActions from "@/components/kakeibo/offramp/offramp-row-actions.svelte";
  import OfframpRecord from "./offramp-record.svelte";
  import { Badge } from "@/components/ui/badge";
  import {
    checkBadgeVariant,
    formatCheckStatus,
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
  import { decimalToNumber, formatCNY, maxCNYLength, hasPaymentFee } from "@/lib/format";
  import type { ComputedUSDTUsage, OfframpChannel } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    channels = [],
    usdtUsages = [],
    showExFeeCompare = $bindable(true),
    onEdit,
    onDelete
  }: {
    channels?: OfframpChannel[];
    usdtUsages: ComputedUSDTUsage[];
    showExFeeCompare?: boolean;
    onEdit: (u: ComputedUSDTUsage) => void;
    onDelete: (u: ComputedUSDTUsage) => void;
  } = $props();

  const channelByCode = $derived(new Map(channels.map((c) => [c.code, c])));

  function resolveCurrency(code: string): string {
    return channelByCode.get(code)?.currency?.trim().toUpperCase() || "USDC";
  }

  const reversedUSDT = $derived([...usdtUsages].reverse());
  const usdtFeeCount = $derived(reversedUSDT.filter((u) => hasPaymentFee(u.feeCny)).length);
</script>

<div class="almanac-sheet overflow-hidden">
  <div class="almanac-rule-firm sheet-heading flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
    <h2 class="font-display text-base font-semibold">USDT 去向</h2>

    {#if usdtFeeCount > 0}
      <label class="inline-flex min-h-9 cursor-pointer items-center gap-1.5 rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-display text-xs font-medium text-foreground select-none focus-within:outline-2 focus-within:outline-[var(--ring)] pointer-coarse:min-h-11">
        <input
          type="checkbox"
          bind:checked={showExFeeCompare}
          class="size-3.5 accent-[var(--color-accent)]"
        />
        <span>不含费对照</span>
        <span class="num font-mono text-xs text-muted-foreground">({usdtFeeCount})</span>
      </label>
    {/if}
  </div>

  {#if reversedUSDT.length === 0}
    <EmptyState icon={ArrowLeftRight} title="暂无 USDT 去向" description="可手动录入直刷消费，或同步当月流水。" />
  {:else}
    <div class="divide-y divide-border">
      {#each reversedUSDT as u (u.id)}
        <div>
          <OfframpRecord
            kind="usage"
            longAmounts={maxCNYLength(u.spendCny, u.netCostCny ?? "0", u.costDiffCny ?? "0") > 13}
          >
            {#snippet identity()}
              <div class="flex flex-wrap items-center gap-2">
                <span class="num font-mono text-sm font-semibold text-foreground">{u.periodInput}</span>
                <Badge variant="outline" class="font-mono text-xs">{u.channelCode}</Badge>
              </div>

              <div class="flex flex-wrap items-center gap-x-2 gap-y-1 font-body text-xs text-muted-foreground">
                {#if u.isCashbackRateLocked}
                  <Badge variant="secondary" class="text-xs">锁定</Badge>
                {/if}
                <Badge variant={checkBadgeVariant(u.checkStatusCode)} class="text-xs">
                  {formatCheckStatus(u.checkStatus)}
                </Badge>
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
            {/snippet}
            {#snippet figures()}
              <div>
                <p class="font-body text-xs text-muted-foreground">净用 {resolveCurrency(u.channelCode)}</p>
                <p class="num font-mono text-sm font-medium text-foreground">{formatQty(u.netUsdc, 3)}</p>
                {#if u.cashbackUsdc && decimalToNumber(u.cashbackUsdc) > 0}
                  <p class="num font-mono text-xs text-muted-foreground">
                    <span class="inline-block">毛 {formatQty(u.grossUsdc, 3)}</span> <span class="inline-block">返 -{formatQty(u.cashbackUsdc, 2)}</span>
                  </p>
                {:else}
                  <p class="num font-mono text-xs text-muted-foreground">
                    毛 {formatQty(u.grossUsdc, 3)}
                  </p>
                {/if}
              </div>

              <div>
                <p class="font-body text-xs text-muted-foreground">已实现 CNY</p>
                <p class="num font-mono text-sm text-foreground">{formatCNY(u.spendCny)}</p>
                <p class="num font-mono text-xs text-muted-foreground">
                  {u.netCostCny ? `成本 ${formatCNY(u.netCostCny)}` : "成本 —"}
                </p>
              </div>

              <div>
                <p class="font-body text-xs text-muted-foreground">有效 / 取价均价</p>
                <p class="num font-mono text-sm text-foreground">
                  {formatRate(u.effectiveRateCny, 4)}
                </p>
                <p class="num font-mono text-xs text-muted-foreground">
                  均价 {formatRate(u.prevMonthUnitCost, 4)}
                </p>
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
              <OfframpRowActions label={formatUSDTUsageLabel(u)} onEdit={() => onEdit(u)} onDelete={() => onDelete(u)} />
            {/snippet}
          </OfframpRecord>

          {#if showExFeeCompare && hasPaymentFee(u.feeCny) && u.grossSpendCny}
            <OfframpExFeeStrip
              feeCny={u.feeCny}
              grossSpendCny={u.grossSpendCny}
              exFeeRate={u.exFeeEffectiveRateCny}
              exFeeCostDiffCny={u.exFeeCostDiffCny}
              exFeeCostDiffPct={u.exFeeCostDiffPct}
            />
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>
