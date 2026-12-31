<script lang="ts">
  import { Pencil, Trash2 } from "@lucide/svelte";
  import OfframpRecord from "./offramp-record.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { formatQty, formatRate } from "@/components/kakeibo/offramp/formatters";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import type { ComputedReconciliation } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    reconciliations = [],
    onEdit,
    onDelete
  }: {
    reconciliations: ComputedReconciliation[];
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
        <h2 class="font-display text-base font-semibold">返现核对</h2>
        {#if reconciliations.length > 0}
          <span class="num font-mono text-xs text-muted-foreground">{reconciliations.length} 条</span>
        {/if}
      </div>
      <p class="font-body text-xs text-muted-foreground">
        累计快照，不反写原池库存。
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
            "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 shrink-0 items-center rounded-pill px-2.5 py-1 font-display pointer-coarse:min-h-11",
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
              "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 shrink-0 items-center rounded-pill px-2.5 py-1 font-mono pointer-coarse:min-h-11",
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
    <div class="flex flex-col items-center justify-center gap-3 px-6 py-10 text-center sm:py-14">
      <p class="font-display text-base font-semibold text-foreground">暂无核对记录</p>
    </div>
  {:else}
    <!-- Latest Snapshot Summary -->
    <div class="space-y-3 p-4 [overflow-wrap:anywhere] sm:p-6">
      <div class="flex items-start justify-between gap-2">
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          <Badge variant="info" class="text-[11px]">最新快照</Badge>
          <span class="num font-mono text-sm font-semibold text-foreground">{latestRecon.reconcileDate}</span>
          <span class="font-mono text-xs text-muted-foreground">{latestRecon.channelCode}</span>
          {#if latestRecon.note}
            <span class="font-body text-xs text-muted-foreground">{latestRecon.note}</span>
          {/if}
        </div>
        <div class="inline-flex shrink-0 items-center gap-1">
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
          <p class="font-body text-[11px] text-muted-foreground">App 累计返现</p>
          <p class="num font-mono text-base font-medium text-foreground sm:text-lg">{formatQty(latestRecon.appTotalCashbackUsd, 2)}</p>
        </div>
        <div class="min-w-0 space-y-1 bg-card p-3 sm:p-3.5">
          <p class="font-body text-[11px] text-muted-foreground">已兑 USDC / 未兑</p>
          <p class="num font-mono text-base font-medium text-foreground sm:text-lg">{formatQty(latestRecon.redeemedUsdc, 2)}</p>
          <p class="num font-mono text-xs text-muted-foreground">未兑 {formatQty(latestRecon.unredeemedUsd, 2)} USD</p>
        </div>
        <div class="min-w-0 space-y-1 bg-card p-3 sm:p-3.5">
          <p class="font-body text-[11px] text-muted-foreground">差额 / 较基准</p>
          <p class="num font-mono text-base font-medium text-foreground sm:text-lg">{formatQty(latestRecon.diffUsd, 2)}</p>
          <p class="num font-mono text-xs text-muted-foreground">较基准 {formatQty(latestRecon.diffFromBaselineUsd, 2)}</p>
        </div>
        <div class="min-w-0 space-y-1 bg-card p-3 sm:p-3.5">
          <p class="font-body text-[11px] text-muted-foreground">已兑代币 / 均价</p>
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
          历史快照（<span class="num">{olderRecons.length}</span>）
        </div>
        <div class="divide-y divide-border border-t border-border">
          {#each olderRecons as rec (rec.id)}
            <OfframpRecord kind="reconciliation">
              {#snippet identity()}
                <div class="flex flex-wrap items-center gap-2">
                  <span class="num font-mono text-sm font-medium text-foreground">{rec.reconcileDate}</span>
                  <span class="font-mono text-muted-foreground">{rec.channelCode}</span>
                </div>
                {#if rec.note}
                  <p class="font-body text-muted-foreground">{rec.note}</p>
                {/if}
              {/snippet}
              {#snippet figures()}
                <div>
                  <p class="font-body text-xs text-muted-foreground">App 累计返现</p>
                  <p class="num font-mono text-sm font-medium text-foreground">{formatQty(rec.appTotalCashbackUsd, 2)}</p>
                  <p class="num font-mono text-xs text-muted-foreground">USD</p>
                </div>
                <div>
                  <p class="font-body text-xs text-muted-foreground">已兑 USDC / 未兑</p>
                  <p class="num font-mono text-sm text-foreground">{formatQty(rec.redeemedUsdc, 2)}</p>
                  <p class="num font-mono text-xs text-muted-foreground">未兑 {formatQty(rec.unredeemedUsd, 2)}</p>
                </div>
                <div>
                  <p class="font-body text-xs text-muted-foreground">差额 / 较基准</p>
                  <p class="num font-mono text-sm font-medium text-foreground">{formatQty(rec.diffUsd, 2)}</p>
                  <p class="num font-mono text-xs text-muted-foreground">较基准 {formatQty(rec.diffFromBaselineUsd, 2)}</p>
                </div>
                <div>
                  <p class="font-body text-xs text-muted-foreground">已兑代币 / 均价</p>
                  <p class="num font-mono text-sm text-foreground">
                    {rec.redeemedTokenQty ? formatQty(rec.redeemedTokenQty, 2) : "—"}
                  </p>
                  <p class="num font-mono text-xs text-muted-foreground">
                    {rec.avgRedeemPriceUsdc ? `${formatRate(rec.avgRedeemPriceUsdc, 4)} USDC` : "—"}
                  </p>
                </div>
              {/snippet}
              {#snippet actions()}
                <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-foreground" onclick={() => onEdit(rec)} aria-label="编辑核对快照">
                  <Pencil class="size-3.5" aria-hidden="true" />
                </Button>
                <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-destructive-muted" onclick={() => onDelete(rec)} aria-label="删除核对快照">
                  <Trash2 class="size-3.5" aria-hidden="true" />
                </Button>
              {/snippet}
            </OfframpRecord>
          {/each}
        </div>
      </div>
    {/if}
  {/if}
</div>
