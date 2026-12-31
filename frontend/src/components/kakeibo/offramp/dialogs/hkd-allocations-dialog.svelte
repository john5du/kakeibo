<script lang="ts">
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
    formatHKDUsageLabel,
    formatQty,
    formatRate,
    formatSignedCNY,
    formatSignedPct,
    HKD_USAGE_TYPE_LABELS,
    pnlTextClass
  } from "@/components/kakeibo/offramp/formatters";
  import { decimalToNumber, formatCNY, parseDecimalToCents } from "@/lib/format";
  import type { ComputedHKDUsage } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    open = $bindable(false),
    usage = null,
    resolveBatchDisplay
  }: {
    open?: boolean;
    usage: ComputedHKDUsage | null;
    resolveBatchDisplay: (batchId: number, batchCode: string) => string;
  } = $props();

  function hasPaymentFee(feeCny?: string | null): boolean {
    return (parseDecimalToCents(feeCny ?? "0") ?? 0) > 0;
  }
</script>

<Dialog bind:open>
  <DialogContent size="md" class="sm:w-[min(52rem,94vw)] sm:max-w-[52rem]">
    {#if usage}
      <DialogHeader>
        <DialogTitle>{formatHKDUsageLabel(usage)} · 关联出金批次</DialogTitle>
        <DialogDescription>
          结算日 <span class="num font-mono text-foreground">{usage.settlementDate || "—"}</span> · {HKD_USAGE_TYPE_LABELS[usage.usageType]}{#if usage.channelCode} · <span class="font-mono text-foreground">{usage.channelCode}</span>{/if} · 共分摊 <span class="num font-mono text-foreground">{usage.allocations.length}</span> 批
        </DialogDescription>
      </DialogHeader>
      <DialogBody class="space-y-3">
        <div class="almanac-well grid grid-cols-2 gap-3 p-3.5 text-xs sm:grid-cols-4">
          <div class="space-y-0.5">
            <span class="font-body text-muted-foreground">净用 HKD</span>
            <p class="num font-mono text-sm font-medium text-foreground">
              {formatQty(usage.netUsedHkd ?? usage.usedHkd, 2)}
            </p>
            {#if usage.cashbackHkd && decimalToNumber(usage.cashbackHkd) > 0}
              <p class="num font-mono text-[11px] text-muted-foreground">
                毛 {formatQty(usage.usedHkd, 2)} · 返 -{formatQty(usage.cashbackHkd, 2)}
              </p>
            {/if}
          </div>
          <div class="space-y-0.5">
            <span class="font-body text-muted-foreground">已实现 / 成本 CNY</span>
            <p class="num font-mono text-sm text-foreground">
              {usage.realizedCny ? formatCNY(usage.realizedCny) : "—"}
            </p>
            <p class="num font-mono text-[11px] text-muted-foreground">
              成本 {usage.allocatedCostCny ? formatCNY(usage.allocatedCostCny) : "—"}
            </p>
          </div>
          <div class="space-y-0.5">
            <span class="font-body text-muted-foreground">有效 / 成本汇率 (CNY/HKD)</span>
            <p class="num font-mono text-sm text-foreground">
              {formatRate(usage.effectiveRateCnyPerHkd, 4)}
            </p>
            <p class="num font-mono text-[11px] text-muted-foreground">
              成本 {formatRate(usage.costRateCnyPerHkd, 4)}
            </p>
          </div>
          <div class="space-y-0.5">
            <span class="font-body text-muted-foreground">成本差 / 比例</span>
            <p class={cn("num font-mono text-sm font-medium", pnlTextClass(usage.costDiffCny))}>
              {formatSignedCNY(usage.costDiffCny)}
            </p>
            {#if usage.costDiffPct}
              <p class={cn("num font-mono text-[11px]", pnlTextClass(usage.costDiffPct))}>
                {formatSignedPct(usage.costDiffPct)}
              </p>
            {/if}
          </div>
        </div>

        {#if hasPaymentFee(usage.feeCny) && usage.grossSpendCny}
          <div class="flex flex-wrap items-baseline justify-between gap-2 border border-dashed border-border bg-surface-subtle/35 px-3.5 py-2 text-xs">
            <span class="font-body text-muted-foreground">
              不含手续费对照（支付手续费 <span class="num font-mono text-warning-muted">{formatCNY(usage.feeCny)}</span>）
            </span>
            <div class="num flex flex-wrap items-baseline gap-x-3 gap-y-0.5 font-mono">
              <span class="text-muted-foreground">实付 <span class="text-foreground">{formatCNY(usage.grossSpendCny)}</span></span>
              <span class="text-muted-foreground">汇率 <span class="text-foreground">{formatRate(usage.exFeeEffectiveRateCnyPerHkd, 4)}</span></span>
              {#if usage.exFeeCostDiffCny}
                <span class={cn("font-medium", pnlTextClass(usage.exFeeCostDiffCny))}>
                  {formatSignedCNY(usage.exFeeCostDiffCny)}{#if usage.exFeeCostDiffPct} ({formatSignedPct(usage.exFeeCostDiffPct)}){/if}
                </span>
              {/if}
            </div>
          </div>
        {/if}

        {#if usage.allocations.length === 0}
          <p class="py-8 text-center font-body text-sm text-muted-foreground">暂无关联出金批次。</p>
        {:else}
          <div class="divide-y divide-border border border-border bg-card [overflow-wrap:anywhere] lg:hidden">
            {#each usage.allocations as a (`m-${a.batchCode}-${a.legIndex}`)}
              <div class="space-y-2 p-3 text-xs">
                <div class="flex flex-wrap items-center justify-between gap-1.5">
                  <span class="num font-medium text-foreground">{resolveBatchDisplay(a.batchId, a.batchCode)}</span>
                  <Badge variant={a.mode === "pinned" ? "outline" : "info"} class="text-[10px]">
                    {a.mode === "pinned" ? "原批次" : "FIFO"}
                    {#if a.splitCount > 1} {a.legIndex}/{a.splitCount}{/if}
                  </Badge>
                </div>
                <div class="grid grid-cols-2 gap-x-3 gap-y-1.5">
                  <div>
                    <span class="font-body text-[11px] text-muted-foreground">分摊 HKD / 单价</span>
                    <p class="num font-mono text-foreground">{formatQty(a.allocatedHkd, 2)} <span class="text-muted-foreground">· {formatRate(a.unitCostCny, 4)}</span></p>
                  </div>
                  <div>
                    <span class="font-body text-[11px] text-muted-foreground">成本 / 已实现 CNY</span>
                    <p class="num font-mono text-foreground">{formatCNY(a.allocatedCostCny)} / {formatCNY(a.realizedCny)}</p>
                  </div>
                  <div class="col-span-2 flex flex-wrap items-baseline justify-between gap-x-2 border-t border-dashed border-border/60 pt-1.5">
                    <span class="font-body text-[11px] text-muted-foreground">成本差 / 比例</span>
                    <span class={cn("num font-mono font-medium", pnlTextClass(a.pnlCny))}>
                      {formatSignedCNY(a.pnlCny)} ({formatSignedPct(a.costDiffPct)})
                    </span>
                  </div>
                </div>
              </div>
            {/each}
          </div>
          <div class="hidden overflow-x-auto border border-border lg:block">
            <table class="w-full text-left text-xs">
              <thead class="border-b border-border bg-surface-subtle/50 font-body text-muted-foreground [&_th]:font-medium">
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
                {#each usage.allocations as a (`${a.batchCode}-${a.legIndex}`)}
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
        <Button type="button" variant="outline" onclick={() => (open = false)}>关闭</Button>
      </DialogFooter>
    {/if}
  </DialogContent>
</Dialog>
