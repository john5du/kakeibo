<script lang="ts">
  import AllocationList from "@/components/kakeibo/offramp/allocation-list.svelte";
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
  import { decimalToNumber, formatCNY, hasPaymentFee } from "@/lib/format";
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
</script>

<Dialog bind:open>
  <DialogContent size="md" class="sm:w-[min(52rem,94vw)] sm:max-w-[52rem]">
    {#if usage}
      <DialogHeader>
        <DialogTitle>{formatHKDUsageLabel(usage)} · 分摊批次</DialogTitle>
        <DialogDescription>
          结算日 <span class="num font-mono text-foreground">{usage.settlementDate || "—"}</span> · {HKD_USAGE_TYPE_LABELS[usage.usageType]}{#if usage.channelCode} · <span class="font-mono text-foreground">{usage.channelCode}</span>{/if} · 共分摊 <span class="num font-mono text-foreground">{usage.allocations.length}</span> 批
        </DialogDescription>
      </DialogHeader>
      <DialogBody class="space-y-3">
        <div class="almanac-well grid grid-cols-2 gap-x-4 gap-y-2.5 p-3.5 text-xs sm:grid-cols-4">
          <div class="space-y-0.5">
            <span class="font-body text-muted-foreground">净用 HKD</span>
            <p class="num font-mono text-sm font-medium text-foreground">
              {formatQty(usage.netUsedHkd ?? usage.usedHkd, 2)}
            </p>
            {#if usage.cashbackHkd && decimalToNumber(usage.cashbackHkd) > 0}
              <p class="num font-mono text-[11px] text-muted-foreground">
                <span class="inline-block">毛 {formatQty(usage.usedHkd, 2)}</span> <span class="inline-block">返 -{formatQty(usage.cashbackHkd, 2)}</span>
              </p>
            {/if}
          </div>
          <div class="space-y-0.5 max-sm:text-right">
            <span class="font-body text-muted-foreground">已实现 / 成本 CNY</span>
            <p class="num font-mono text-sm text-foreground">
              {usage.realizedCny ? formatCNY(usage.realizedCny) : "—"}
            </p>
            <p class="num font-mono text-[11px] text-muted-foreground">
              成本 {usage.allocatedCostCny ? formatCNY(usage.allocatedCostCny) : "—"}
            </p>
          </div>
          <div class="space-y-0.5">
            <span class="font-body text-muted-foreground">有效 / 成本汇率</span>
            <p class="num font-mono text-sm text-foreground">
              {formatRate(usage.effectiveRateCnyPerHkd, 4)}
            </p>
            <p class="num font-mono text-[11px] text-muted-foreground">
              成本 {formatRate(usage.costRateCnyPerHkd, 4)}
            </p>
          </div>
          <div class="space-y-0.5 max-sm:text-right">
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
          <dl class="grid grid-cols-2 gap-x-4 gap-y-2 border border-dashed border-border bg-surface-subtle/35 px-3.5 py-2.5 text-xs text-muted-foreground [overflow-wrap:anywhere] sm:grid-cols-4">
            <div>
              <dt>手续费</dt>
              <dd class="num text-sm text-warning-muted">{formatCNY(usage.feeCny)}</dd>
            </div>
            <div class="max-sm:text-right">
              <dt>含费实付</dt>
              <dd class="num text-sm text-foreground">{formatCNY(usage.grossSpendCny)}</dd>
            </div>
            <div>
              <dt>不含费汇率</dt>
              <dd class="num text-sm text-foreground">{formatRate(usage.exFeeEffectiveRateCnyPerHkd, 4)}</dd>
            </div>
            <div class="max-sm:text-right">
              <dt>不含费成本差 / 比例</dt>
              <dd class={cn("num", pnlTextClass(usage.exFeeCostDiffCny))}>
                <span class="block text-sm font-medium">{formatSignedCNY(usage.exFeeCostDiffCny)}</span>
                {#if usage.exFeeCostDiffCny && usage.exFeeCostDiffPct}
                  <span>{formatSignedPct(usage.exFeeCostDiffPct)}</span>
                {/if}
              </dd>
            </div>
          </dl>
        {/if}

        {#if usage.allocations.length === 0}
          <p class="py-8 text-center font-body text-sm text-muted-foreground">暂无关联批次</p>
        {:else}
          <AllocationList allocations={usage.allocations} {resolveBatchDisplay} />
        {/if}
      </DialogBody>
      <DialogFooter>
        <Button type="button" variant="outline" onclick={() => (open = false)}>关闭</Button>
      </DialogFooter>
    {/if}
  </DialogContent>
</Dialog>
