<script lang="ts">
  import { Pencil, Plus, Trash2 } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { checkBadgeVariant, formatQty, formatRate } from "@/components/kakeibo/offramp/formatters";
  import { decimalToNumber, formatCNY } from "@/lib/format";
  import type { ComputedCostPeriod } from "@/lib/types";

  let {
    periods = [],
    onAdd,
    onAddZeroMonth,
    onEdit,
    onDelete
  }: {
    periods: ComputedCostPeriod[];
    onAdd: () => void;
    onAddZeroMonth: () => void;
    onEdit: (p: ComputedCostPeriod) => void;
    onDelete: (p: ComputedCostPeriod) => void;
  } = $props();

  let reverseOrder = $state(true);

  const displayed = $derived(reverseOrder ? [...periods].reverse() : periods);
</script>

<div class="almanac-sheet overflow-hidden">
  <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
    <div class="space-y-0.5">
      <h2 class="font-display text-base font-semibold">USDT 统一原池成本表</h2>
      <p class="font-body text-xs text-muted-foreground">
        按月移动加权平均核算。出金批次按关联期次「当期自动均价」转出；加密卡直刷按消费月「上月末均价」当月扣减。
      </p>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <Button type="button" variant="outline" size="sm" onclick={() => (reverseOrder = !reverseOrder)}>
        {reverseOrder ? "按时间正序" : "按最新倒序"}
      </Button>
      <Button type="button" variant="outline" size="sm" onclick={onAddZeroMonth}>
        <Plus class="size-3.5" aria-hidden="true" />
        <span>补 0 买入月</span>
      </Button>
    </div>
  </div>

  {#if periods.length === 0}
    <div class="flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
      <p class="font-display text-base font-semibold text-foreground">暂无成本期次</p>
      <p class="max-w-md font-body text-sm text-muted-foreground">
        先录入每月的 CNY 投入与入池 USDT，系统将自动滚动计算移动加权持仓均价。
      </p>
      <Button type="button" size="sm" onclick={onAdd}>
        <Plus class="size-3.5" aria-hidden="true" />
        <span>新增成本期次</span>
      </Button>
    </div>
  {:else}
    <div class="overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead class="border-b border-border bg-surface-subtle/50 font-body text-xs text-muted-foreground">
          <tr>
            <th class="px-4 py-2 sm:px-6">期次</th>
            <th class="px-2.5 py-2 text-right">投入 CNY</th>
            <th class="px-2.5 py-2 text-right">入池 USDT</th>
            <th class="px-2.5 py-2 text-right">当月买价</th>
            <th class="px-2.5 py-2 text-right">本期自动均价</th>
            <th class="px-2.5 py-2 text-right">批次转出</th>
            <th class="px-2.5 py-2 text-right">直刷净扣</th>
            <th class="px-2.5 py-2 text-right">期末 USDT</th>
            <th class="px-2.5 py-2 text-right">期末成本 CNY</th>
            <th class="px-2.5 py-2 text-right">期末均价</th>
            <th class="px-2.5 py-2">状态</th>
            <th class="px-4 py-2 text-right sm:px-6">操作</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-border">
          {#each displayed as p (p.id)}
            <tr class="hover:bg-surface-subtle/40">
              <td class="px-4 py-2.5 whitespace-nowrap sm:px-6">
                <span class="num font-mono font-medium text-foreground">{p.periodCode}</span>
                {#if p.manualOutCost}
                  <Badge variant="warning" class="ml-1.5 text-[10px]">手动 {formatRate(p.manualOutCost, 4)}</Badge>
                {/if}
                {#if p.note}
                  <p class="mt-0.5 max-w-44 truncate font-body text-xs text-muted-foreground" title={p.note}>{p.note}</p>
                {/if}
              </td>
              <td class="num px-2.5 py-2.5 text-right font-mono whitespace-nowrap">
                {decimalToNumber(p.investedCny) > 0 ? formatCNY(p.investedCny) : "0.00"}
              </td>
              <td class="num px-2.5 py-2.5 text-right font-mono whitespace-nowrap">
                {formatQty(p.purchasedUsdt, 2)}
              </td>
              <td class="num px-2.5 py-2.5 text-right font-mono text-xs text-muted-foreground whitespace-nowrap">
                {formatRate(p.monthBuyAvg, 4)}
              </td>
              <td class="num px-2.5 py-2.5 text-right font-mono text-xs whitespace-nowrap">
                {formatRate(p.periodAutoAvg, 4)}
              </td>
              <td class="num px-2.5 py-2.5 text-right font-mono whitespace-nowrap">
                {#if decimalToNumber(p.batchOutUsdt) > 0}
                  <span>{formatQty(p.batchOutUsdt, 2)}</span>
                  <span class="ml-1 text-xs text-muted-foreground">({p.batchOutCount})</span>
                {:else}
                  <span class="text-muted-foreground">—</span>
                {/if}
              </td>
              <td class="num px-2.5 py-2.5 text-right font-mono whitespace-nowrap">
                {decimalToNumber(p.directOutUsdt) > 0 ? formatQty(p.directOutUsdt, 3) : "—"}
              </td>
              <td class="num px-2.5 py-2.5 text-right font-mono font-medium whitespace-nowrap">
                {formatQty(p.endingUsdt, 3)}
              </td>
              <td class="num px-2.5 py-2.5 text-right font-mono whitespace-nowrap">
                {p.endingCostCny ? formatCNY(p.endingCostCny) : "—"}
              </td>
              <td class="num px-2.5 py-2.5 text-right font-mono text-xs text-foreground whitespace-nowrap">
                {formatRate(p.endingAvgCost, 6)}
              </td>
              <td class="px-2.5 py-2.5 whitespace-nowrap">
                <Badge variant={checkBadgeVariant(p.checkStatusCode)}>{p.checkStatus}</Badge>
              </td>
              <td class="px-4 py-2.5 text-right whitespace-nowrap sm:px-6">
                <div class="inline-flex items-center gap-1">
                  <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEdit(p)} aria-label={`编辑 ${p.periodCode}`}>
                    <Pencil class="size-3.5" aria-hidden="true" />
                  </Button>
                  <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDelete(p)} aria-label={`删除 ${p.periodCode}`}>
                    <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
                  </Button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>
