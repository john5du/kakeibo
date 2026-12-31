<script lang="ts">
  import { ArrowUpDown, ChevronDown, ChevronRight, Pencil, Plus, Trash2 } from "@lucide/svelte";
  import OfframpCostChart from "@/components/kakeibo/offramp/offramp-cost-chart.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { checkBadgeVariant, formatCostPeriodLabel, formatQty, formatRate } from "@/components/kakeibo/offramp/formatters";
  import { decimalToNumber, formatCNY, maxCNYLength } from "@/lib/format";
  import { cn } from "@/lib/utils";
  import type { ComputedCostPeriod } from "@/lib/types";

  let {
    periods = [],
    onAddZeroMonth,
    onEdit,
    onDelete
  }: {
    periods: ComputedCostPeriod[];
    onAddZeroMonth: () => void;
    onEdit: (p: ComputedCostPeriod) => void;
    onDelete: (p: ComputedCostPeriod) => void;
  } = $props();

  let reverseOrder = $state(true);
  let expandedId = $state<number | null>(null);

  const displayed = $derived(reverseOrder ? [...periods].reverse() : periods);

  function toggleExpand(id: number) {
    expandedId = expandedId === id ? null : id;
  }
</script>

<div class="space-y-4 sm:space-y-6">
  {#if periods.length >= 2}
    <OfframpCostChart {periods} />
  {/if}

  <div class="almanac-sheet overflow-hidden">
    <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
      <div class="space-y-0.5">
        <h2 class="font-display text-base font-semibold">USDT 原池成本表</h2>
        <p class="font-body text-xs text-muted-foreground">
          按月移动加权平均核算。点击月份查看累计买入、批次与直刷结转成本。
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        {#if periods.length > 1}
          <Button type="button" variant="outline" size="sm" onclick={() => (reverseOrder = !reverseOrder)}>
            <ArrowUpDown class="size-3.5" aria-hidden="true" />
            <span>{reverseOrder ? "按时间正序" : "按最新倒序"}</span>
          </Button>
        {/if}
        <Button type="button" variant="outline" size="sm" onclick={onAddZeroMonth}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>补 0 买入月</span>
        </Button>
      </div>
    </div>

    {#if periods.length === 0}
      <div class="flex flex-col items-center justify-center gap-3 px-6 py-10 text-center sm:py-14">
        <p class="font-display text-base font-semibold text-foreground">暂无成本期次</p>
        <p class="max-w-md font-body text-sm text-muted-foreground">
          先录入每月的 CNY 投入与入池 USDT，系统将自动滚动计算移动加权持仓均价。
        </p>
      </div>
    {:else}
      <!-- Mobile Card List -->
      <div class="divide-y divide-border lg:hidden">
        {#each displayed as p (p.id)}
          {const hasBatchOut = $derived(decimalToNumber(p.batchOutUsdt) > 0)}
          {const hasDirectOut = $derived(decimalToNumber(p.directOutUsdt) > 0)}
          <div>
            <div class="space-y-2.5 px-4 py-3.5">
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0 space-y-1">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <button
                      type="button"
                      aria-expanded={expandedId === p.id}
                      onclick={() => toggleExpand(p.id)}
                      class="focus-ring inline-flex min-h-9 items-center gap-1 font-mono text-sm font-semibold text-foreground hover:underline hover:decoration-primary-signal pointer-coarse:min-h-11"
                    >
                      {#if expandedId === p.id}
                        <ChevronDown class="size-4 text-muted-foreground" aria-hidden="true" />
                      {:else}
                        <ChevronRight class="size-4 text-muted-foreground" aria-hidden="true" />
                      {/if}
                      <span class="num">{formatCostPeriodLabel(p.periodCode)}</span>
                    </button>
                    {#if p.manualOutCost}
                      <Badge variant="warning" class="text-[10px]">手动 {formatRate(p.manualOutCost, 4)}</Badge>
                    {/if}
                    <Badge variant={checkBadgeVariant(p.checkStatusCode)} class="text-[11px]">{p.checkStatus}</Badge>
                  </div>
                  {#if p.note}
                    <p class="font-body text-xs text-muted-foreground [overflow-wrap:anywhere]">{p.note}</p>
                  {/if}
                </div>
                <div class="inline-flex shrink-0 items-center gap-0.5">
                  <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-foreground" onclick={() => onEdit(p)} aria-label={`编辑 ${formatCostPeriodLabel(p.periodCode)}`}>
                    <Pencil class="size-3.5" aria-hidden="true" />
                  </Button>
                  <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-destructive-muted" onclick={() => onDelete(p)} aria-label={`删除 ${formatCostPeriodLabel(p.periodCode)}`}>
                    <Trash2 class="size-3.5" aria-hidden="true" />
                  </Button>
                </div>
              </div>

              <div class={cn(
                "grid gap-x-4 gap-y-2.5 text-left [overflow-wrap:anywhere]",
                maxCNYLength(p.investedCny, p.endingCostCny ?? "0") > 14
                  ? "min-[384px]:grid-cols-2 md:grid-cols-4"
                  : "grid-cols-2 sm:grid-cols-4"
              )}>
                <div class="min-w-0">
                  <p class="font-body text-[11px] text-muted-foreground">投入 / 入池</p>
                  <p class="num font-mono text-sm {decimalToNumber(p.investedCny) > 0 ? 'text-foreground' : 'text-muted-foreground'}">
                    {formatCNY(p.investedCny)}
                  </p>
                  <p class="num font-mono text-[11px] text-muted-foreground">
                    {formatQty(p.purchasedUsdt, 2)} USDT
                    {#if decimalToNumber(p.purchasedUsdt) > 0 && p.monthBuyAvg}
                      · {formatRate(p.monthBuyAvg, 4)}
                    {/if}
                  </p>
                </div>

                <div class="min-w-0">
                  <p class="font-body text-[11px] text-muted-foreground">本期转出</p>
                  {#if !hasBatchOut && !hasDirectOut}
                    <p class="num font-mono text-sm text-muted-foreground">—</p>
                  {:else}
                    {#if hasBatchOut}
                      <p class="num font-mono text-sm text-foreground">
                        批次 {formatQty(p.batchOutUsdt, 2)}
                        <span class="text-[11px] text-muted-foreground">({p.batchOutCount})</span>
                      </p>
                    {/if}
                    {#if hasDirectOut}
                      <p class="num font-mono {hasBatchOut ? 'text-[11px] text-muted-foreground' : 'text-sm text-foreground'}">
                        直刷 {formatQty(p.directOutUsdt, 3)}
                      </p>
                    {/if}
                  {/if}
                </div>

                <div class="min-w-0">
                  <p class="font-body text-[11px] text-muted-foreground">期末结余</p>
                  <p class="num font-mono text-sm font-medium text-foreground">{formatQty(p.endingUsdt, 3)} USDT</p>
                  <p class="num font-mono text-[11px] text-muted-foreground">
                    {p.endingCostCny ? formatCNY(p.endingCostCny) : "—"}
                  </p>
                </div>

                <div class="min-w-0">
                  <p class="font-body text-[11px] text-muted-foreground">期末 / 本期均价</p>
                  <p class="num font-mono text-sm text-foreground">{formatRate(p.endingAvgCost, 6)}</p>
                  <p class="num font-mono text-[11px] text-muted-foreground">
                    本期 {formatRate(p.periodAutoAvg, 4)}
                  </p>
                </div>
              </div>
            </div>

            {#if expandedId === p.id}
              <div class="almanac-well px-4 py-3">
                <div class="grid grid-cols-2 gap-3 text-xs [overflow-wrap:anywhere] sm:grid-cols-3">
                  <div>
                    <span class="font-body text-muted-foreground">累计投入 CNY</span>
                    <p class="num font-mono text-foreground">{formatCNY(p.cumInvestedCny)}</p>
                  </div>
                  <div>
                    <span class="font-body text-muted-foreground">累计买入 USDT</span>
                    <p class="num font-mono text-foreground">{formatQty(p.cumPurchasedUsdt, 2)}</p>
                  </div>
                  <div>
                    <span class="font-body text-muted-foreground">累计买价</span>
                    <p class="num font-mono text-foreground">{formatRate(p.cumBuyAvg, 4)}</p>
                  </div>
                  <div>
                    <span class="font-body text-muted-foreground">批次转出成本 CNY</span>
                    <p class="num font-mono text-foreground">{p.batchOutCostCny ? formatCNY(p.batchOutCostCny) : "—"}</p>
                  </div>
                  <div>
                    <span class="font-body text-muted-foreground">直刷结转成本 CNY</span>
                    <p class="num font-mono text-foreground">{decimalToNumber(p.directOutCostCny) > 0 ? formatCNY(p.directOutCostCny) : "—"}</p>
                  </div>
                  <div>
                    <span class="font-body text-muted-foreground">直刷检查状态</span>
                    <p class="font-body text-foreground">{p.directCheckStatus || "—"}</p>
                  </div>
                </div>
              </div>
            {/if}
          </div>
        {/each}
      </div>

      <!-- Desktop Table -->
      <div class="hidden overflow-x-auto lg:block">
        <table class="w-full text-left text-sm max-xl:[&_td]:px-2 max-xl:[&_th]:px-2">
          <thead class="border-b border-border bg-surface-subtle/50 font-body text-xs text-muted-foreground [&_th]:font-medium">
            <tr>
              <th class="px-4 py-2 sm:px-6">期次</th>
              <th class="px-3 py-2 text-right whitespace-nowrap">投入 / 入池</th>
              <th class="px-3 py-2 text-right whitespace-nowrap">本期转出</th>
              <th class="px-3 py-2 text-right whitespace-nowrap">期末结余</th>
              <th class="px-3 py-2 text-right whitespace-nowrap">期末 / 本期均价</th>
              <th class="px-4 py-2 text-right whitespace-nowrap sm:px-6">状态 / 操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            {#each displayed as p (p.id)}
              {const hasBatchOut = $derived(decimalToNumber(p.batchOutUsdt) > 0)}
              {const hasDirectOut = $derived(decimalToNumber(p.directOutUsdt) > 0)}
              <tr class="hover:bg-surface-subtle/40">
                <td class="px-4 py-2.5 align-top whitespace-nowrap sm:px-6">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <button
                      type="button"
                      aria-expanded={expandedId === p.id}
                      onclick={() => toggleExpand(p.id)}
                      class="focus-ring inline-flex items-center gap-1 font-mono font-medium text-foreground hover:underline hover:decoration-primary-signal"
                    >
                      {#if expandedId === p.id}
                        <ChevronDown class="size-3.5 text-muted-foreground" aria-hidden="true" />
                      {:else}
                        <ChevronRight class="size-3.5 text-muted-foreground" aria-hidden="true" />
                      {/if}
                      <span class="num">{formatCostPeriodLabel(p.periodCode)}</span>
                    </button>
                    {#if p.manualOutCost}
                      <Badge variant="warning" class="text-[10px]">手动 {formatRate(p.manualOutCost, 4)}</Badge>
                    {/if}
                  </div>
                  {#if p.note}
                    <p class="mt-0.5 max-w-32 truncate xl:max-w-48 pl-5 font-body text-xs text-muted-foreground" title={p.note}>{p.note}</p>
                  {/if}
                </td>

                <td class="num px-3 py-2.5 text-right align-top font-mono whitespace-nowrap">
                  <div class={decimalToNumber(p.investedCny) > 0 ? "text-foreground" : "text-muted-foreground"}>
                    {formatCNY(p.investedCny)}
                  </div>
                  <div class="text-[11px] text-muted-foreground">
                    {formatQty(p.purchasedUsdt, 2)} USDT
                    {#if decimalToNumber(p.purchasedUsdt) > 0 && p.monthBuyAvg}
                      · 买价 {formatRate(p.monthBuyAvg, 4)}
                    {/if}
                  </div>
                </td>

                <td class="num px-3 py-2.5 text-right align-top font-mono whitespace-nowrap">
                  {#if !hasBatchOut && !hasDirectOut}
                    <span class="text-muted-foreground">—</span>
                  {:else}
                    {#if hasBatchOut}
                      <div class="text-foreground">
                        批次 {formatQty(p.batchOutUsdt, 2)}
                        <span class="text-[11px] text-muted-foreground">({p.batchOutCount})</span>
                      </div>
                    {/if}
                    {#if hasDirectOut}
                      <div class={hasBatchOut ? "text-[11px] text-muted-foreground" : "text-foreground"}>
                        直刷 {formatQty(p.directOutUsdt, 3)}
                      </div>
                    {/if}
                  {/if}
                </td>

                <td class="num px-3 py-2.5 text-right align-top font-mono whitespace-nowrap">
                  <div class="font-medium text-foreground">{formatQty(p.endingUsdt, 3)} USDT</div>
                  <div class="text-[11px] text-muted-foreground">
                    {p.endingCostCny ? formatCNY(p.endingCostCny) : "—"}
                  </div>
                </td>

                <td class="num px-3 py-2.5 text-right align-top font-mono whitespace-nowrap">
                  <div class="text-foreground">{formatRate(p.endingAvgCost, 6)}</div>
                  <div class="text-[11px] text-muted-foreground">
                    本期 {formatRate(p.periodAutoAvg, 4)}
                  </div>
                </td>

                <td class="px-4 py-2.5 text-right align-top whitespace-nowrap sm:px-6">
                  <div class="inline-flex items-center justify-end gap-2">
                    <Badge variant={checkBadgeVariant(p.checkStatusCode)}>{p.checkStatus}</Badge>
                    <div class="inline-flex items-center gap-0.5">
                      <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-foreground" onclick={() => onEdit(p)} aria-label={`编辑 ${formatCostPeriodLabel(p.periodCode)}`}>
                        <Pencil class="size-3.5" aria-hidden="true" />
                      </Button>
                      <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-destructive-muted" onclick={() => onDelete(p)} aria-label={`删除 ${formatCostPeriodLabel(p.periodCode)}`}>
                        <Trash2 class="size-3.5" aria-hidden="true" />
                      </Button>
                    </div>
                  </div>
                </td>
              </tr>

              {#if expandedId === p.id}
                <tr class="bg-paper-2">
                  <td colspan="6" class="px-4 py-3 sm:px-6">
                    <div class="grid grid-cols-2 gap-3 text-xs [overflow-wrap:anywhere] sm:grid-cols-3 lg:grid-cols-6">
                      <div>
                        <span class="font-body text-muted-foreground">累计投入 CNY</span>
                        <p class="num font-mono text-foreground">{formatCNY(p.cumInvestedCny)}</p>
                      </div>
                      <div>
                        <span class="font-body text-muted-foreground">累计买入 USDT</span>
                        <p class="num font-mono text-foreground">{formatQty(p.cumPurchasedUsdt, 2)}</p>
                      </div>
                      <div>
                        <span class="font-body text-muted-foreground">累计买价</span>
                        <p class="num font-mono text-foreground">{formatRate(p.cumBuyAvg, 4)}</p>
                      </div>
                      <div>
                        <span class="font-body text-muted-foreground">批次转出成本 CNY</span>
                        <p class="num font-mono text-foreground">{p.batchOutCostCny ? formatCNY(p.batchOutCostCny) : "—"}</p>
                      </div>
                      <div>
                        <span class="font-body text-muted-foreground">直刷结转成本 CNY</span>
                        <p class="num font-mono text-foreground">{decimalToNumber(p.directOutCostCny) > 0 ? formatCNY(p.directOutCostCny) : "—"}</p>
                      </div>
                      <div>
                        <span class="font-body text-muted-foreground">直刷检查状态</span>
                        <p class="font-body text-foreground">{p.directCheckStatus || "—"}</p>
                      </div>
                    </div>
                  </td>
                </tr>
              {/if}
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
</div>
