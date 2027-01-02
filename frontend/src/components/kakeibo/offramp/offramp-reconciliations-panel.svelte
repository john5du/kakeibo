<script lang="ts">
  import { ClipboardCheck } from "@lucide/svelte";
  import EmptyState from "@/components/ui/empty-state.svelte";
  import OfframpRowActions from "@/components/kakeibo/offramp/offramp-row-actions.svelte";
  import OfframpRecord from "./offramp-record.svelte";
  import { Badge } from "@/components/ui/badge";
  import { formatQty, formatRate } from "@/components/kakeibo/offramp/formatters";
  import SegmentedFilter from "@/components/ui/segmented-filter.svelte";
  import type { ComputedReconciliation } from "@/lib/types";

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

  function hasLongAmounts(rec: ComputedReconciliation) {
    return [rec.appTotalCashbackUsd, rec.redeemedUsdc, rec.unredeemedUsd, rec.diffUsd,
      rec.diffFromBaselineUsd, rec.redeemedTokenQty].some(value => formatQty(value, 2).length > 10);
  }

  const latestRecon = $derived(filteredReversed[0] ?? null);
  const olderRecons = $derived(filteredReversed.slice(1));
</script>

<div class="almanac-sheet overflow-hidden">
  <div class="almanac-rule-firm sheet-heading flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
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
      <SegmentedFilter
        label="核对渠道"
        value={activeFilter}
        onSelect={(id) => (channelFilter = id)}
        options={[
          { id: "all", label: "全部", count: reconciliations.length },
          ...distinctChannels.map((code) => ({ id: code, label: code }))
        ]}
      />
    {/if}
  </div>

  {#if !latestRecon}
    <EmptyState icon={ClipboardCheck} title="暂无核对记录" description="新增快照后，可对照累计返现与已兑金额。" />
  {:else}
    <!-- Latest Snapshot Summary -->
    <div class="space-y-3 p-4 [overflow-wrap:anywhere] sm:p-6">
      <div class="flex items-center justify-between gap-2">
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          <Badge variant="info" class="text-xs">最新快照</Badge>
          <span class="num font-mono text-sm font-semibold text-foreground">{latestRecon.reconcileDate}</span>
          <span class="font-mono text-xs text-muted-foreground">{latestRecon.channelCode}</span>
        </div>
        <div class="inline-flex shrink-0 items-center max-lg:-mr-2 lg:gap-1">
          <OfframpRowActions label="核对快照" onEdit={() => onEdit(latestRecon)} onDelete={() => onDelete(latestRecon)} />
        </div>
      </div>
      {#if latestRecon.note}
        <p class="font-body text-xs text-muted-foreground">{latestRecon.note}</p>
      {/if}

      <div class={["grid gap-px overflow-clip rounded-card border border-border bg-border lg:grid-cols-4",
        hasLongAmounts(latestRecon) ? "grid-cols-1 min-[460px]:grid-cols-2" : "grid-cols-2"]}>
        <div class="min-w-0 space-y-1 bg-card p-3 sm:p-3.5">
          <p class="font-body text-xs text-muted-foreground">累计返现 USD</p>
          <p class="num font-mono text-base font-medium text-foreground sm:text-lg">{formatQty(latestRecon.appTotalCashbackUsd, 2)}</p>
        </div>
        <div class="min-w-0 space-y-1 bg-card p-3 sm:p-3.5">
          <p class="font-body text-xs text-muted-foreground">已兑 USDC / 未兑</p>
          <p class="num font-mono text-base font-medium text-foreground sm:text-lg">{formatQty(latestRecon.redeemedUsdc, 2)}</p>
          <p class="num font-mono text-xs text-muted-foreground">未兑 {formatQty(latestRecon.unredeemedUsd, 2)} USD</p>
        </div>
        <div class="min-w-0 space-y-1 bg-card p-3 sm:p-3.5">
          <p class="font-body text-xs text-muted-foreground">差额 / 较基准</p>
          <p class="num font-mono text-base font-medium text-foreground sm:text-lg">{formatQty(latestRecon.diffUsd, 2)}</p>
          <p class="num font-mono text-xs text-muted-foreground">较基准 {formatQty(latestRecon.diffFromBaselineUsd, 2)}</p>
        </div>
        <div class="min-w-0 space-y-1 bg-card p-3 sm:p-3.5">
          <p class="font-body text-xs text-muted-foreground">已兑代币 / 均价</p>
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
            <OfframpRecord kind="reconciliation" longAmounts={hasLongAmounts(rec)}>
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
                  <p class="font-body text-xs text-muted-foreground">累计返现 USD</p>
                  <p class="num font-mono text-sm font-medium text-foreground">{formatQty(rec.appTotalCashbackUsd, 2)}</p>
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
                <OfframpRowActions label="核对快照" onEdit={() => onEdit(rec)} onDelete={() => onDelete(rec)} />
              {/snippet}
            </OfframpRecord>
          {/each}
        </div>
      </div>
    {/if}
  {/if}
</div>
