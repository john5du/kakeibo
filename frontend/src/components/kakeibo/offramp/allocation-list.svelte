<script lang="ts">
  import { Badge } from "@/components/ui/badge";
  import {
    formatQty,
    formatRate,
    formatSignedCNY,
    formatSignedPct,
    HKD_USAGE_TYPE_LABELS,
    pnlTextClass
  } from "@/components/kakeibo/offramp/formatters";
  import { formatCNY } from "@/lib/format";
  import type { ComputedAllocation, OfframpHKDUsageType } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    allocations,
    resolveBatchDisplay,
    showUsage = false
  }: {
    allocations: ComputedAllocation[];
    resolveBatchDisplay: (batchId: number, batchCode: string) => string;
    showUsage?: boolean;
  } = $props();
</script>

{#snippet usageLabel(a: ComputedAllocation)}
  {HKD_USAGE_TYPE_LABELS[a.usageType as OfframpHKDUsageType] ?? a.usageType}
  {#if a.channelCode}<span class="ml-1 font-mono text-muted-foreground">· {a.channelCode}</span>{/if}
{/snippet}

{#snippet modeBadge(a: ComputedAllocation)}
  <Badge variant={a.mode === "pinned" ? "outline" : "info"} class="text-xs">
    {a.mode === "pinned" ? "原批次" : "FIFO"}
    {#if a.splitCount > 1} {a.legIndex}/{a.splitCount}{/if}
  </Badge>
{/snippet}

<div class="divide-y divide-border overflow-clip rounded-card border border-border bg-card [overflow-wrap:anywhere] lg:hidden">
  {#each allocations as a (`m-${a.usageCode}-${a.batchCode}-${a.legIndex}`)}
    <div class="space-y-2 p-3 text-xs">
      <div class="flex flex-wrap items-center justify-between gap-1.5">
        {#if showUsage}
          <div class="flex min-w-0 flex-wrap items-center gap-1.5">
            <span class="num font-mono font-medium text-foreground">{a.settlementDate}</span>
            <span class="font-body text-foreground">{@render usageLabel(a)}</span>
          </div>
        {:else}
          <span class="num font-medium text-foreground">{resolveBatchDisplay(a.batchId, a.batchCode)}</span>
        {/if}
        {@render modeBadge(a)}
      </div>
      {#if showUsage}
        <p class="num font-body text-muted-foreground">{resolveBatchDisplay(a.batchId, a.batchCode)}</p>
      {/if}
      <dl class="grid grid-cols-2 gap-x-4 gap-y-2 border-t border-border/70 pt-2">
        <div>
          <dt class="font-body text-xs text-muted-foreground">分摊 HKD / 单价</dt>
          <dd class="num font-mono text-sm font-medium text-foreground">{formatQty(a.allocatedHkd, 2)}</dd>
          <dd class="num font-mono text-xs text-muted-foreground">单价 {formatRate(a.unitCostCny, 4)}</dd>
        </div>
        <div class="text-right">
          <dt class="font-body text-xs text-muted-foreground">已实现 / 成本 CNY</dt>
          <dd class="num font-mono text-sm text-foreground">{formatCNY(a.realizedCny)}</dd>
          <dd class="num font-mono text-xs text-muted-foreground">成本 {formatCNY(a.allocatedCostCny)}</dd>
        </div>
        <div class="col-span-2 flex flex-wrap items-baseline justify-between gap-x-2 border-t border-dashed border-border/60 pt-1.5">
          <dt class="font-body text-xs text-muted-foreground">成本差 / 比例</dt>
          <dd class={cn("num font-mono font-medium", pnlTextClass(a.pnlCny))}>
            {formatSignedCNY(a.pnlCny)} ({formatSignedPct(a.costDiffPct)})
          </dd>
        </div>
      </dl>
    </div>
  {/each}
</div>
<div class="hidden overflow-x-auto border border-border lg:block">
  <table class="w-full text-left text-xs">
    <thead class="border-b border-border bg-surface-subtle/50 font-body text-muted-foreground [&_th]:font-medium">
      <tr>
        {#if showUsage}
          <th class="px-3 py-2 whitespace-nowrap">结算日</th>
          <th class="px-2 py-2 whitespace-nowrap">类型 / 渠道</th>
        {/if}
        <th class={cn("py-2 whitespace-nowrap", showUsage ? "px-2" : "px-3")}>出金批次</th>
        <th class="px-2 py-2 whitespace-nowrap">方式</th>
        <th class="px-2 py-2 text-right whitespace-nowrap">分摊 HKD</th>
        <th class="px-2 py-2 text-right whitespace-nowrap">批次单价{showUsage ? "" : " (CNY/HKD)"}</th>
        <th class="px-2 py-2 text-right whitespace-nowrap">分摊成本 CNY</th>
        <th class="px-2 py-2 text-right whitespace-nowrap">已实现 CNY</th>
        <th class="px-3 py-2 text-right whitespace-nowrap">成本差 / 比例</th>
      </tr>
    </thead>
    <tbody class="divide-y divide-border bg-card">
      {#each allocations as a (`${a.usageCode}-${a.batchCode}-${a.legIndex}`)}
        <tr class="hover:bg-surface-subtle/40">
          {#if showUsage}
            <td class="num px-3 py-2 font-mono font-medium whitespace-nowrap">{a.settlementDate}</td>
            <td class="px-2 py-2 font-body whitespace-nowrap">{@render usageLabel(a)}</td>
          {/if}
          <td class={cn("num py-2 whitespace-nowrap", showUsage ? "px-2" : "px-3 font-medium")}>
            {resolveBatchDisplay(a.batchId, a.batchCode)}
          </td>
          <td class="px-2 py-2 whitespace-nowrap">{@render modeBadge(a)}</td>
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
