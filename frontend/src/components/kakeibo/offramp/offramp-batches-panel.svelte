<script lang="ts">
  import { ChevronDown, ChevronRight, Pencil, Plus, Trash2 } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import {
    checkBadgeVariant,
    closureBadgeVariant,
    formatBatchLabel,
    formatCostPeriodLabel,
    formatQty,
    formatRate,
    formatSignedCNY,
    formatSignedPct,
    HKD_USAGE_TYPE_LABELS,
    pnlTextClass,
    RECORD_STATUS_LABELS,
    ROUTE_TYPE_LABELS
  } from "@/components/kakeibo/offramp/formatters";
  import { formatCNY } from "@/lib/format";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import type { ComputedBatch, OfframpHKDUsageType } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    batches = [],
    onAdd,
    onEdit,
    onDelete
  }: {
    batches: ComputedBatch[];
    onAdd: () => void;
    onEdit: (b: ComputedBatch) => void;
    onDelete: (b: ComputedBatch) => void;
  } = $props();

  let filter = $state<"all" | "open" | "closed" | "void">("all");
  let expandedId = $state<number | null>(null);

  const filtered = $derived.by(() => {
    const rev = [...batches].reverse();
    switch (filter) {
      case "open":
        return rev.filter((b) => b.recordStatus !== "void" && b.closureStatusCode !== "closed");
      case "closed":
        return rev.filter((b) => b.recordStatus !== "void" && b.closureStatusCode === "closed");
      case "void":
        return rev.filter((b) => b.recordStatus === "void");
      default:
        return rev;
    }
  });

  function toggleExpand(id: number) {
    expandedId = expandedId === id ? null : id;
  }
</script>

<div class="almanac-sheet overflow-hidden">
  <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
    <div class="space-y-0.5">
      <h2 class="font-display text-base font-semibold">出金批次台账</h2>
      <p class="font-body text-xs text-muted-foreground">
        点击任意批次行可展开查看 Kraken/Wise 过程费用及对应 FIFO 资金分摊明细。
      </p>
    </div>

    <div
      {@attach slidingIndicator()}
      class="relative inline-flex max-w-full overflow-x-auto rounded-pill border border-border bg-surface-subtle p-0.5 text-xs"
    >
      <span
        aria-hidden="true"
        class="almanac-indicator-pill pointer-events-none absolute z-0 rounded-pill bg-card ring-1 ring-border"
      ></span>
      {#each [
        { id: "all", label: `全部 (${batches.length})` },
        { id: "open", label: "未闭环" },
        { id: "closed", label: "已闭环" },
        { id: "void", label: "作废" }
      ] as tab (tab.id)}
        <button
          type="button"
          aria-pressed={filter === tab.id}
          onclick={() => (filter = tab.id as typeof filter)}
          class={cn(
            "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 shrink-0 items-center rounded-pill px-2.5 py-1 font-display pointer-coarse:min-h-10",
            filter === tab.id
              ? "font-semibold text-foreground"
              : "font-medium text-muted-foreground hover:text-foreground"
          )}
        >
          {tab.label}
        </button>
      {/each}
    </div>
  </div>

  {#if filtered.length === 0}
    <div class="flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
      <p class="font-display text-base font-semibold text-foreground">暂无匹配的出金批次</p>
      {#if batches.length === 0}
        <Button type="button" variant="outline" size="sm" onclick={onAdd}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>新增出金批次</span>
        </Button>
      {/if}
    </div>
  {:else}
    <div class="divide-y divide-border">
      {#each filtered as b (b.id)}
        <div class={cn(b.recordStatus === "void" && "opacity-60")}>
          <div class="flex flex-col gap-3 px-4 py-3.5 hover:bg-surface-subtle/40 sm:px-6 lg:flex-row lg:items-center lg:justify-between">
            <!-- Left identity & metadata -->
            <div class="min-w-0 space-y-1.5">
              <div class="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  aria-expanded={expandedId === b.id}
                  onclick={() => toggleExpand(b.id)}
                  class="focus-ring inline-flex items-center gap-1.5 text-sm font-semibold text-foreground hover:underline hover:decoration-primary-signal"
                >
                  {#if expandedId === b.id}
                    <ChevronDown class="size-4 text-muted-foreground" aria-hidden="true" />
                  {:else}
                    <ChevronRight class="size-4 text-muted-foreground" aria-hidden="true" />
                  {/if}
                  <span class="num font-mono">{b.withdrawalDate}</span>
                  <span class="font-body">{b.routeSource}</span>
                </button>
                <Badge variant={closureBadgeVariant(b.closureStatusCode)}>{b.closureStatus}</Badge>
                <Badge variant="outline">{RECORD_STATUS_LABELS[b.recordStatus]}</Badge>
                {#if b.checkStatus && b.checkStatusCode !== "ok"}
                  <Badge variant={checkBadgeVariant(b.checkStatusCode)}>{b.checkStatus}</Badge>
                {/if}
              </div>

              <div class="flex flex-wrap items-center gap-x-3 gap-y-1 font-body text-xs text-muted-foreground">
                <span>{ROUTE_TYPE_LABELS[b.routeType]}</span>
                {#if b.effectivePoolDate && b.effectivePoolDate !== b.withdrawalDate}
                  <span>入池 <span class="num text-foreground">{b.effectivePoolDate}</span></span>
                {/if}
                <span>成本期次 <span class="num text-foreground">{formatCostPeriodLabel(b.costPeriodCode)}</span></span>
                {#if b.appliedUnitCost}
                  <span>单价 <span class="num text-foreground">{formatRate(b.appliedUnitCost, 4)}</span></span>
                {/if}
                {#if b.allocations.length > 0}
                  <span>分摊 <span class="num text-foreground">{b.allocations.length}</span> 笔</span>
                {/if}
              </div>
              {#if b.note}
                <p class="font-body text-xs text-muted-foreground">{b.note}</p>
              {/if}
            </div>

            <!-- Right financial metrics + actions -->
            <div class="flex shrink-0 flex-wrap items-center justify-between gap-2.5 md:gap-4 lg:flex-nowrap lg:justify-end">
              <div class="grid w-full grid-cols-2 items-start gap-x-4 gap-y-2 text-left sm:grid-cols-4 sm:text-right md:w-auto md:grid-cols-[8rem_8.5rem_8.5rem_6.5rem] md:gap-x-5">
                <div>
                  <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">起始 USDT / 成本</p>
                  <p class="num font-mono text-sm font-medium whitespace-nowrap text-foreground">{formatQty(b.startUsdt, 2)}</p>
                  <p class="num font-mono text-xs whitespace-nowrap text-muted-foreground">
                    {b.batchTotalCostCny ? formatCNY(b.batchTotalCostCny) : "—"}
                  </p>
                </div>

                <div>
                  <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">HKD 到账 / 剩余</p>
                  <p class="num font-mono text-sm whitespace-nowrap text-foreground">
                    {b.hkdArrivalAmount ? formatQty(b.hkdArrivalAmount, 4) : "—"}
                  </p>
                  <p class="num font-mono text-xs whitespace-nowrap text-muted-foreground">
                    余 {b.remainingHkd ? formatQty(b.remainingHkd, 4) : "—"}
                  </p>
                </div>

                <div>
                  <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">已实现 CNY / 闭环汇率</p>
                  <p class="num font-mono text-sm whitespace-nowrap text-foreground">{b.realizedCny ? formatCNY(b.realizedCny) : "—"}</p>
                  <p class="num font-mono text-xs whitespace-nowrap text-muted-foreground">
                    {b.actualCombinedRate ? `${formatRate(b.actualCombinedRate, 4)}` : "未闭环"}
                  </p>
                </div>

                <div>
                  <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">成本差 / 比例</p>
                  <p class={cn("num font-mono text-sm font-medium whitespace-nowrap", pnlTextClass(b.costDiffCny))}>
                    {formatSignedCNY(b.costDiffCny)}
                  </p>
                  <p class={cn("num font-mono text-xs whitespace-nowrap", pnlTextClass(b.costDiffPct))}>
                    {formatSignedPct(b.costDiffPct)}
                  </p>
                </div>
              </div>

              <div class="ml-auto inline-flex w-full shrink-0 items-center justify-end gap-1 border-t border-border/60 pt-2 md:ml-0 md:w-auto md:border-t-0 md:pt-0">
                <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-foreground" onclick={() => onEdit(b)} aria-label={`编辑 ${formatBatchLabel(b)}`}>
                  <Pencil class="size-3.5" aria-hidden="true" />
                </Button>
                <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-destructive-muted" onclick={() => onDelete(b)} aria-label={`删除 ${formatBatchLabel(b)}`}>
                  <Trash2 class="size-3.5" aria-hidden="true" />
                </Button>
              </div>
            </div>
          </div>

          <!-- Expanded Detail: Kraken/Wise fees + Allocations -->
          {#if expandedId === b.id}
            <div class="almanac-well space-y-3 px-4 py-3.5 sm:px-6">
              <div class="grid grid-cols-2 gap-3 text-xs sm:grid-cols-3 lg:grid-cols-6">
                <div>
                  <span class="font-body text-muted-foreground">Kraken 到账 ({b.derivedKrakenCurrency || "—"})</span>
                  <p class="num font-mono text-foreground">{formatQty(b.krakenGrossAmount, 2)}</p>
                </div>
                <div>
                  <span class="font-body text-muted-foreground">Kraken 交易/提现费 ({b.derivedKrakenCurrency || "—"})</span>
                  <p class="num font-mono text-foreground">{formatQty(b.krakenTradeFee, 2)} / {formatQty(b.krakenWithdrawFee, 2)}</p>
                </div>
                <div>
                  <span class="font-body text-muted-foreground">Wise 入金 / 出金费 ({b.derivedKrakenCurrency || "—"} / {b.wiseOutCurrency || "—"})</span>
                  <p class="num font-mono text-foreground">{formatQty(b.wiseDepositAmount, 2)} / {formatQty(b.wiseFee, 2)}</p>
                </div>
                <div>
                  <span class="font-body text-muted-foreground">HKD 阶段汇率</span>
                  <p class="num font-mono text-foreground">{formatRate(b.hkdStageRate, 4)}</p>
                </div>
                <div>
                  <span class="font-body text-muted-foreground">入池单价 (CNY/HKD)</span>
                  <p class="num font-mono text-foreground">{formatRate(b.poolUnitCost, 6)}</p>
                </div>
                <div>
                  <span class="font-body text-muted-foreground">原批预留 / FIFO 可分摊</span>
                  <p class="num font-mono text-foreground">{formatQty(b.pinnedReservedHkd, 2)} / {formatQty(b.fifoAvailableHkd, 2)}</p>
                </div>
              </div>

              {#if b.allocations.length > 0}
                <div class="divide-y divide-border border border-border bg-card">
                  {#each b.allocations as a (`${a.usageCode}-${a.batchCode}-${a.legIndex}`)}
                    <div class="flex flex-col gap-2 px-3.5 py-2.5 text-xs sm:flex-row sm:items-center sm:justify-between">
                      <div class="flex flex-wrap items-center gap-2">
                        <span class="num font-mono font-medium text-foreground">{a.settlementDate}</span>
                        <span class="font-body text-foreground">
                          {HKD_USAGE_TYPE_LABELS[a.usageType as OfframpHKDUsageType] ?? a.usageType}
                          {#if a.channelCode}<span class="ml-1 font-mono text-muted-foreground">· {a.channelCode}</span>{/if}
                        </span>
                        <Badge variant={a.mode === "pinned" ? "outline" : "info"} class="text-[10px]">
                          {a.mode === "pinned" ? "原批次" : "FIFO"}
                          {#if a.splitCount > 1} ({a.legIndex}/{a.splitCount}){/if}
                        </Badge>
                      </div>
                      <div class="grid w-full shrink-0 grid-cols-1 gap-1 text-left sm:w-auto sm:grid-cols-[11rem_15rem_6rem] sm:items-baseline sm:gap-x-4 sm:text-right">
                        <span class="num font-mono whitespace-nowrap text-foreground">
                          {formatQty(a.allocatedHkd, 2)} HKD
                          {#if a.cashbackHkd && Number(a.cashbackHkd) > 0}
                            <span class="ml-1 text-muted-foreground">返 {formatQty(a.cashbackHkd, 2)}</span>
                          {/if}
                        </span>
                        <span class="num font-mono whitespace-nowrap text-muted-foreground">
                          成本 {formatCNY(a.allocatedCostCny)} / 已实现 <span class="text-foreground">{formatCNY(a.realizedCny)}</span>
                        </span>
                        <span class={cn("num font-mono font-medium whitespace-nowrap", pnlTextClass(a.pnlCny))}>
                          {formatSignedCNY(a.pnlCny)}
                        </span>
                      </div>
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>
