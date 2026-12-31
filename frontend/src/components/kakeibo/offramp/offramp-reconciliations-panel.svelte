<script lang="ts">
  import { Pencil, Plus, Trash2 } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { formatQty, formatRate } from "@/components/kakeibo/offramp/formatters";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import type { ComputedReconciliation } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    reconciliations = [],
    onAdd,
    onEdit,
    onDelete
  }: {
    reconciliations: ComputedReconciliation[];
    onAdd: () => void;
    onEdit: (rec: ComputedReconciliation) => void;
    onDelete: (rec: ComputedReconciliation) => void;
  } = $props();

  let channelFilter = $state<string>("all");

  const distinctChannels = $derived.by(() => {
    const seen = new Set<string>();
    const list: string[] = [];
    for (const rec of reconciliations) {
      if (rec.channelCode && !seen.has(rec.channelCode)) {
        seen.add(rec.channelCode);
        list.push(rec.channelCode);
      }
    }
    return list;
  });

  const activeFilter = $derived(
    channelFilter === "all" || distinctChannels.includes(channelFilter) ? channelFilter : "all"
  );

  const filteredReversed = $derived.by(() => {
    const rev = [...reconciliations].reverse();
    if (activeFilter === "all") return rev;
    return rev.filter((r) => r.channelCode === activeFilter);
  });

  const latestRecon = $derived(filteredReversed[0] ?? null);
  const olderRecons = $derived(filteredReversed.slice(1));
</script>

<div class="almanac-sheet overflow-hidden">
  <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
    <div class="space-y-0.5">
      <div class="flex items-baseline gap-2">
        <h2 class="font-display text-base font-semibold">返现代币兑换核对</h2>
        {#if reconciliations.length > 0}
          <span class="num font-mono text-xs text-muted-foreground">{reconciliations.length} 条</span>
        {/if}
      </div>
      <p class="font-body text-xs text-muted-foreground">
        每次核对新增一条累计快照，按渠道独立跟踪代币兑换磨损与平均兑换价格，不反写原池库存。
      </p>
    </div>

    {#if distinctChannels.length > 1}
      <div
        {@attach slidingIndicator()}
        class="relative inline-flex max-w-full overflow-x-auto rounded-pill border border-border bg-surface-subtle p-0.5 text-xs"
      >
        <span
          aria-hidden="true"
          class="almanac-indicator-pill pointer-events-none absolute z-0 rounded-pill bg-card ring-1 ring-border"
        ></span>
        <button
          type="button"
          aria-pressed={activeFilter === "all"}
          onclick={() => (channelFilter = "all")}
          class={cn(
            "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 shrink-0 items-center rounded-pill px-2.5 py-1 font-display pointer-coarse:min-h-10",
            activeFilter === "all"
              ? "font-semibold text-foreground"
              : "font-medium text-muted-foreground hover:text-foreground"
          )}
        >
          全部 ({reconciliations.length})
        </button>
        {#each distinctChannels as code (code)}
          <button
            type="button"
            aria-pressed={activeFilter === code}
            onclick={() => (channelFilter = code)}
            class={cn(
              "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 shrink-0 items-center rounded-pill px-2.5 py-1 font-mono pointer-coarse:min-h-10",
              activeFilter === code
                ? "font-semibold text-foreground"
                : "font-medium text-muted-foreground hover:text-foreground"
            )}
          >
            {code}
          </button>
        {/each}
      </div>
    {/if}
  </div>

  {#if !latestRecon}
    <div class="flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
      <p class="font-display text-base font-semibold text-foreground">暂无返现兑换核对记录</p>
      <p class="max-w-md font-body text-sm text-muted-foreground">
        每次核对新增一条累计快照，独立跟踪代币兑换实得与平均兑换价格。
      </p>
      <Button type="button" variant="outline" size="sm" onclick={onAdd}>
        <Plus class="size-3.5" aria-hidden="true" />
        <span>新增核对快照</span>
      </Button>
    </div>
  {:else}
    <!-- Latest Snapshot Summary -->
    <div class="space-y-3 p-4 sm:p-6">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <Badge variant="info" class="text-[11px]">最新快照</Badge>
          <span class="num font-mono text-sm font-semibold text-foreground">{latestRecon.reconcileDate}</span>
          <span class="font-mono text-xs text-muted-foreground">{latestRecon.channelCode}</span>
          {#if latestRecon.note}
            <span class="font-body text-xs text-muted-foreground">· {latestRecon.note}</span>
          {/if}
        </div>
        <div class="inline-flex items-center gap-1">
          <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-foreground" onclick={() => onEdit(latestRecon)} aria-label="编辑核对快照">
            <Pencil class="size-3.5" aria-hidden="true" />
          </Button>
          <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-destructive-muted" onclick={() => onDelete(latestRecon)} aria-label="删除核对快照">
            <Trash2 class="size-3.5" aria-hidden="true" />
          </Button>
        </div>
      </div>

      <div class="grid grid-cols-2 gap-px border border-border bg-border lg:grid-cols-4">
        <div class="min-w-0 space-y-1 bg-card p-3 sm:p-3.5">
          <p class="font-body text-[11px] text-muted-foreground">App 累计返现 (USD)</p>
          <p class="num font-mono text-base font-medium text-foreground sm:text-lg">{formatQty(latestRecon.appTotalCashbackUsd, 2)}</p>
        </div>
        <div class="min-w-0 space-y-1 bg-card p-3 sm:p-3.5">
          <p class="font-body text-[11px] text-muted-foreground">累计实得 USDC / 未兑换</p>
          <p class="num font-mono text-base font-medium text-foreground sm:text-lg">{formatQty(latestRecon.redeemedUsdc, 2)}</p>
          <p class="num font-mono text-xs text-muted-foreground">未兑 {formatQty(latestRecon.unredeemedUsd, 2)} USD</p>
        </div>
        <div class="min-w-0 space-y-1 bg-card p-3 sm:p-3.5">
          <p class="font-body text-[11px] text-muted-foreground">差额 (USD) / 较基准</p>
          <p class="num font-mono text-base font-medium text-foreground sm:text-lg">{formatQty(latestRecon.diffUsd, 2)}</p>
          <p class="num font-mono text-xs text-muted-foreground">较基准 {formatQty(latestRecon.diffFromBaselineUsd, 2)}</p>
        </div>
        <div class="min-w-0 space-y-1 bg-card p-3 sm:p-3.5">
          <p class="font-body text-[11px] text-muted-foreground">已兑换代币 / 均价</p>
          <p class="num font-mono text-base font-medium text-foreground sm:text-lg">
            {latestRecon.redeemedTokenQty ? formatQty(latestRecon.redeemedTokenQty, 2) : "—"}
          </p>
          <p class="num font-mono text-xs text-muted-foreground">
            {latestRecon.avgRedeemPriceUsdc ? `${formatRate(latestRecon.avgRedeemPriceUsdc, 4)} USDC` : "—"}
          </p>
        </div>
      </div>
    </div>

    <!-- History Records -->
    {#if olderRecons.length > 0}
      <div class="border-t border-border">
        <div class="bg-surface-subtle/35 px-4 py-2 font-display text-xs font-medium text-muted-foreground sm:px-6">
          历史核对快照（<span class="num">{olderRecons.length}</span> 条）
        </div>
        <div class="divide-y divide-border border-t border-border">
          {#each olderRecons as rec (rec.id)}
            <div class="flex flex-col gap-2 px-4 py-3 text-xs hover:bg-surface-subtle/35 sm:px-6 lg:flex-row lg:items-center lg:justify-between">
              <div class="min-w-0 space-y-0.5">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="num font-mono text-sm font-medium text-foreground">{rec.reconcileDate}</span>
                  <span class="font-mono text-muted-foreground">{rec.channelCode}</span>
                </div>
                {#if rec.note}
                  <p class="font-body text-muted-foreground">{rec.note}</p>
                {/if}
              </div>

              <div class="flex shrink-0 flex-wrap items-center justify-between gap-2.5 md:gap-4 lg:flex-nowrap lg:justify-end">
                <div class="grid w-full grid-cols-2 items-start gap-x-4 gap-y-2 text-left sm:grid-cols-4 sm:text-right md:w-auto md:grid-cols-[6.5rem_9.5rem_9rem_9rem] md:gap-x-5">
                  <div>
                    <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">App 累计 USD</p>
                    <p class="num font-mono whitespace-nowrap text-foreground">{formatQty(rec.appTotalCashbackUsd, 2)}</p>
                  </div>
                  <div>
                    <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">实得 / 未兑</p>
                    <p class="num font-mono whitespace-nowrap text-foreground">{formatQty(rec.redeemedUsdc, 2)} / {formatQty(rec.unredeemedUsd, 2)}</p>
                  </div>
                  <div>
                    <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">差额 / 基准</p>
                    <p class="num font-mono font-medium whitespace-nowrap text-foreground">
                      {formatQty(rec.diffUsd, 2)}
                      <span class="font-normal text-muted-foreground">({formatQty(rec.diffFromBaselineUsd, 2)})</span>
                    </p>
                  </div>
                  <div>
                    <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">代币 / 均价</p>
                    <p class="num font-mono whitespace-nowrap text-foreground">
                      {rec.redeemedTokenQty ? formatQty(rec.redeemedTokenQty, 2) : "—"}
                      {#if rec.avgRedeemPriceUsdc}
                        <span class="text-muted-foreground"> · {formatRate(rec.avgRedeemPriceUsdc, 4)}</span>
                      {/if}
                    </p>
                  </div>
                </div>

                <div class="ml-auto inline-flex w-full shrink-0 items-center justify-end gap-0.5 border-t border-border/60 pt-2 md:ml-0 md:w-auto md:border-t-0 md:pt-0">
                  <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-foreground" onclick={() => onEdit(rec)} aria-label="编辑核对快照">
                    <Pencil class="size-3.5" aria-hidden="true" />
                  </Button>
                  <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-destructive-muted" onclick={() => onDelete(rec)} aria-label="删除核对快照">
                    <Trash2 class="size-3.5" aria-hidden="true" />
                  </Button>
                </div>
              </div>
            </div>
          {/each}
        </div>
      </div>
    {/if}
  {/if}
</div>
