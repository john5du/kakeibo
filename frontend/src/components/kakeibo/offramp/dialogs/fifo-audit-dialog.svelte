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
    formatQty,
    formatRate,
    formatSignedCNY,
    formatSignedPct,
    HKD_USAGE_TYPE_LABELS,
    pnlTextClass
  } from "@/components/kakeibo/offramp/formatters";
  import { formatCNY } from "@/lib/format";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import type { ComputedAllocation, OfframpHKDUsageType } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    open = $bindable(false),
    allocations = [],
    resolveBatchDisplay
  }: {
    open?: boolean;
    allocations: ComputedAllocation[];
    resolveBatchDisplay: (batchId: number, batchCode: string) => string;
  } = $props();

  let auditModeFilter = $state<"all" | "auto" | "pinned">("all");

  const reversedAllocs = $derived([...allocations].reverse());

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
</script>

<Dialog bind:open>
  <DialogContent size="md" class="sm:w-[min(64rem,94vw)] sm:max-w-[64rem]">
    <DialogHeader>
      <DialogTitle>HKD 分摊审计</DialogTitle>
      <DialogDescription>
        共 <span class="num font-mono text-foreground">{allocations.length}</span> 条，展示 HKD 去向与出金批次的匹配明细。
      </DialogDescription>
    </DialogHeader>
    <DialogBody class="space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div
          {@attach slidingIndicator()}
          class="relative inline-flex max-w-full overflow-x-auto rounded-pill border border-border bg-surface-subtle p-0.5 text-xs"
        >
          <span
            aria-hidden="true"
            class="almanac-indicator-pill pointer-events-none absolute z-0 rounded-pill bg-card ring-1 ring-border"
          ></span>
          {#each [
            { id: "all", label: `全部 (${reversedAllocs.length})` },
            { id: "auto", label: "自动 FIFO" },
            { id: "pinned", label: "原批次" }
          ] as f (f.id)}
            <button
              type="button"
              aria-pressed={auditModeFilter === f.id}
              onclick={() => (auditModeFilter = f.id as typeof auditModeFilter)}
              class={cn(
                "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 shrink-0 items-center rounded-pill px-2.5 py-1 font-display pointer-coarse:min-h-11",
                auditModeFilter === f.id
                  ? "font-semibold text-foreground"
                  : "font-medium text-muted-foreground hover:text-foreground"
              )}
            >
              {f.label}
            </button>
          {/each}
        </div>
      </div>

      {#if filteredAuditAllocs.length === 0}
        <p class="py-10 text-center font-body text-sm text-muted-foreground">暂无分摊记录</p>
      {:else}
        <div class="divide-y divide-border border border-border bg-card [overflow-wrap:anywhere] lg:hidden">
          {#each filteredAuditAllocs as a (`m-${a.usageCode}-${a.batchCode}-${a.legIndex}`)}
            <div class="space-y-2 p-3 text-xs">
              <div class="flex flex-wrap items-center justify-between gap-1.5">
                <div class="flex min-w-0 flex-wrap items-center gap-1.5">
                  <span class="num font-mono font-medium text-foreground">{a.settlementDate}</span>
                  <span class="font-body text-foreground">
                    {HKD_USAGE_TYPE_LABELS[a.usageType as OfframpHKDUsageType] ?? a.usageType}
                    {#if a.channelCode}<span class="ml-1 font-mono text-muted-foreground">· {a.channelCode}</span>{/if}
                  </span>
                </div>
                <Badge variant={a.mode === "pinned" ? "outline" : "info"} class="text-[10px]">
                  {a.mode === "pinned" ? "原批次" : "FIFO"}
                  {#if a.splitCount > 1} {a.legIndex}/{a.splitCount}{/if}
                </Badge>
              </div>
              <p class="num font-body text-muted-foreground">{resolveBatchDisplay(a.batchId, a.batchCode)}</p>
              <dl class="grid grid-cols-2 gap-x-4 gap-y-2 border-t border-border/70 pt-2">
                <div>
                  <dt class="font-body text-[11px] text-muted-foreground">分摊 HKD / 单价</dt>
                  <dd class="num font-mono text-sm font-medium text-foreground">{formatQty(a.allocatedHkd, 2)}</dd>
                  <dd class="num font-mono text-[11px] text-muted-foreground">单价 {formatRate(a.unitCostCny, 4)}</dd>
                </div>
                <div class="text-right">
                  <dt class="font-body text-[11px] text-muted-foreground">已实现 / 成本 CNY</dt>
                  <dd class="num font-mono text-sm text-foreground">{formatCNY(a.realizedCny)}</dd>
                  <dd class="num font-mono text-[11px] text-muted-foreground">成本 {formatCNY(a.allocatedCostCny)}</dd>
                </div>
                <div class="col-span-2 flex flex-wrap items-baseline justify-between gap-x-2 border-t border-dashed border-border/60 pt-1.5">
                  <dt class="font-body text-[11px] text-muted-foreground">成本差 / 比例</dt>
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
      <Button type="button" variant="outline" onclick={() => (open = false)}>关闭</Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
