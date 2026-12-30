<script lang="ts">
  import { ChevronDown, ChevronRight, Pencil, Plus, Trash2 } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import {
    checkBadgeVariant,
    closureBadgeVariant,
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

    <div class="inline-flex border border-border bg-surface-subtle p-0.5 text-xs">
      {#each [
        { id: "all", label: `全部 (${batches.length})` },
        { id: "open", label: "未闭环" },
        { id: "closed", label: "已闭环" },
        { id: "void", label: "作废" }
      ] as tab (tab.id)}
        <button
          type="button"
          onclick={() => (filter = tab.id as typeof filter)}
          class={cn(
            "focus-ring-inset px-2.5 py-1 font-display font-medium transition-colors",
            filter === tab.id ? "bg-card text-foreground" : "text-muted-foreground hover:text-foreground"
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
        <Button type="button" size="sm" onclick={onAdd}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>登记出金批次</span>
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
                  onclick={() => toggleExpand(b.id)}
                  class="focus-ring inline-flex items-center gap-1 font-mono text-sm font-semibold text-foreground hover:underline hover:decoration-primary-signal"
                >
                  {#if expandedId === b.id}
                    <ChevronDown class="size-4 text-muted-foreground" aria-hidden="true" />
                  {:else}
                    <ChevronRight class="size-4 text-muted-foreground" aria-hidden="true" />
                  {/if}
                  <span class="num">{b.batchCode}</span>
                </button>
                <Badge variant={closureBadgeVariant(b.closureStatusCode)}>{b.closureStatus}</Badge>
                <Badge variant="outline">{RECORD_STATUS_LABELS[b.recordStatus]}</Badge>
                {#if b.checkStatus && b.checkStatusCode !== "ok"}
                  <Badge variant={checkBadgeVariant(b.checkStatusCode)}>{b.checkStatus}</Badge>
                {/if}
              </div>

              <div class="flex flex-wrap items-center gap-x-3 gap-y-1 font-body text-xs text-muted-foreground">
                <span class="num">{b.withdrawalDate}</span>
                {#if b.effectivePoolDate && b.effectivePoolDate !== b.withdrawalDate}
                  <span>入池 <span class="num text-foreground">{b.effectivePoolDate}</span></span>
                {/if}
                <span>{b.routeSource} · {ROUTE_TYPE_LABELS[b.routeType]}</span>
                <span>成本期次 <span class="num text-foreground">{b.costPeriodCode}</span></span>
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
            <div class="flex flex-wrap items-center justify-between gap-4 lg:justify-end">
              <div class="grid grid-cols-2 gap-x-5 gap-y-1 text-right sm:grid-cols-4">
                <div>
                  <p class="font-body text-[11px] text-muted-foreground">起始 USDT / 成本</p>
                  <p class="num font-mono text-sm font-medium text-foreground">{formatQty(b.startUsdt, 2)}</p>
                  <p class="num font-mono text-xs text-muted-foreground">
                    {b.batchTotalCostCny ? formatCNY(b.batchTotalCostCny) : "—"}
                  </p>
                </div>

                <div>
                  <p class="font-body text-[11px] text-muted-foreground">HKD 到账 / 剩余</p>
                  <p class="num font-mono text-sm text-foreground">
                    {b.hkdArrivalAmount ? formatQty(b.hkdArrivalAmount, 4) : "—"}
                  </p>
                  <p class="num font-mono text-xs text-muted-foreground">
                    余 {b.remainingHkd ? formatQty(b.remainingHkd, 4) : "—"}
                  </p>
                </div>

                <div>
                  <p class="font-body text-[11px] text-muted-foreground">已实现 CNY / 综合率</p>
                  <p class="num font-mono text-sm text-foreground">{b.realizedCny ? formatCNY(b.realizedCny) : "—"}</p>
                  <p class="num font-mono text-xs text-muted-foreground">
                    {b.actualCombinedRate ? `${formatRate(b.actualCombinedRate, 4)}` : "未闭环"}
                  </p>
                </div>

                <div>
                  <p class="font-body text-[11px] text-muted-foreground">成本差 / 比例</p>
                  <p class={cn("num font-mono text-sm font-medium", pnlTextClass(b.costDiffCny))}>
                    {formatSignedCNY(b.costDiffCny)}
                  </p>
                  <p class={cn("num font-mono text-xs", pnlTextClass(b.costDiffPct))}>
                    {formatSignedPct(b.costDiffPct)}
                  </p>
                </div>
              </div>

              <div class="inline-flex items-center gap-1">
                <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEdit(b)} aria-label={`编辑 ${b.batchCode}`}>
                  <Pencil class="size-3.5" aria-hidden="true" />
                </Button>
                <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDelete(b)} aria-label={`删除 ${b.batchCode}`}>
                  <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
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
                  <span class="font-body text-muted-foreground">Kraken 交易/提现费</span>
                  <p class="num font-mono text-foreground">{formatQty(b.krakenTradeFee, 2)} / {formatQty(b.krakenWithdrawFee, 2)}</p>
                </div>
                <div>
                  <span class="font-body text-muted-foreground">Wise 入金 / 出金费</span>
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
                <div class="overflow-x-auto border border-border bg-card">
                  <table class="w-full text-left text-xs">
                    <thead class="border-b border-border bg-surface-subtle/50 font-body text-muted-foreground">
                      <tr>
                        <th class="px-3 py-1.5">去向流水</th>
                        <th class="px-2 py-1.5">结算日</th>
                        <th class="px-2 py-1.5">类型 / 渠道</th>
                        <th class="px-2 py-1.5">方式</th>
                        <th class="px-2 py-1.5 text-right">分摊 HKD</th>
                        <th class="px-2 py-1.5 text-right">返现 HKD</th>
                        <th class="px-2 py-1.5 text-right">实现 CNY</th>
                        <th class="px-2 py-1.5 text-right">分摊成本</th>
                        <th class="px-3 py-1.5 text-right">成本差</th>
                      </tr>
                    </thead>
                    <tbody class="divide-y divide-border">
                      {#each b.allocations as a (`${a.usageCode}-${a.batchCode}-${a.legIndex}`)}
                        <tr>
                          <td class="num px-3 py-1.5 font-mono font-medium">{a.usageCode}</td>
                          <td class="num px-2 py-1.5 font-mono text-muted-foreground">{a.settlementDate}</td>
                          <td class="px-2 py-1.5 font-body">
                            {HKD_USAGE_TYPE_LABELS[a.usageType as OfframpHKDUsageType] ?? a.usageType}
                            {#if a.channelCode}<span class="ml-1 text-muted-foreground">· {a.channelCode}</span>{/if}
                          </td>
                          <td class="px-2 py-1.5">
                            <Badge variant={a.mode === "pinned" ? "outline" : "info"} class="text-[10px]">
                              {a.mode === "pinned" ? "原批次" : "FIFO"}
                              {#if a.splitCount > 1} ({a.legIndex}/{a.splitCount}){/if}
                            </Badge>
                          </td>
                          <td class="num px-2 py-1.5 text-right font-mono">{formatQty(a.allocatedHkd, 2)}</td>
                          <td class="num px-2 py-1.5 text-right font-mono text-muted-foreground">{formatQty(a.cashbackHkd, 2)}</td>
                          <td class="num px-2 py-1.5 text-right font-mono">{formatCNY(a.realizedCny)}</td>
                          <td class="num px-2 py-1.5 text-right font-mono text-muted-foreground">{formatCNY(a.allocatedCostCny)}</td>
                          <td class={cn("num px-3 py-1.5 text-right font-mono", pnlTextClass(a.pnlCny))}>
                            {formatSignedCNY(a.pnlCny)}
                          </td>
                        </tr>
                      {/each}
                    </tbody>
                  </table>
                </div>
              {/if}
            </div>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>
