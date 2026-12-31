<script lang="ts">
  import { CalendarClock, ChevronRight, Compass, Pencil, Trash2 } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { formatCNY, formatForeign, formatImpliedRate, formatShortDateTime, splitTransactionFee } from "@/lib/format";
  import type { Transaction, TripExpense } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let { entry, onEdit, onDelete, onOpenTrip }: {
    entry: Transaction | TripExpense;
    onEdit: () => void;
    onDelete: () => void;
    onOpenTrip?: (id: number) => void;
  } = $props();

  const settlement = $derived("sourceType" in entry && entry.sourceType === "trip_settlement");
  const direction = $derived("direction" in entry ? entry.direction : null);
  const label = $derived(direction ? "流水" : "旅行明细");
  const amount = $derived(formatCNY(entry.amountCny, { signed: direction === "income" }));
  const feeSplit = $derived(splitTransactionFee(entry.amountCny, entry.feeCny));
  const foreignTooltip = $derived.by(() => {
    if (!entry.foreignAmount || !entry.foreignCurrency) return undefined;
    const totalRate = formatImpliedRate(entry.amountCny, entry.foreignAmount, entry.foreignCurrency);
    if (!totalRate) return undefined;
    if (!feeSplit?.hasFee) return totalRate;
    const actualRate = formatImpliedRate(feeSplit.actualCny, entry.foreignAmount, entry.foreignCurrency);
    return actualRate ? `${totalRate}（按实际交易价 ${actualRate}）` : totalRate;
  });
</script>

<div class="entry surface-transition relative grid items-center gap-x-3 px-4 py-2.5 text-sm hover:bg-surface-subtle/45 sm:gap-x-4 sm:px-6 sm:py-3">
  <time datetime={entry.occurredAt} class="num text-xs text-muted-foreground">
    {formatShortDateTime(entry.occurredAt)}
  </time>

  <div class="description min-w-0 space-y-1 [overflow-wrap:anywhere]">
    <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
      <span class="inline-flex items-center gap-1 font-display font-medium leading-snug">
        {#if entry.categoryEmoji}<span class="leading-none" aria-hidden="true">{entry.categoryEmoji}</span>{/if}
        <span>{entry.categoryName ?? "未分类"}</span>
      </span>
      {#if entry.accountName}
        <Badge variant="secondary" class="px-1.5">{entry.accountName}</Badge>
      {/if}
      {#if settlement}
        <Badge variant="info" class="gap-1 px-1.5">
          <Compass class="size-3" aria-hidden="true" />
          旅行结账
        </Badge>
      {:else if "sourceType" in entry && entry.sourceType === "recurring"}
        <Badge variant="outline" class="gap-1 px-1.5">
          <CalendarClock class="size-3" aria-hidden="true" />
          自动记账
        </Badge>
      {/if}
    </div>
    {#if entry.note}
      <p class="text-muted-foreground">{entry.note}</p>
    {/if}
  </div>

  <div class="amount num text-right font-medium">
    <span class={cn(direction === "income" && "text-success-muted")}>
      {direction === "expense" ? `-${amount}` : amount}
    </span>
    {#if feeSplit?.hasFee}
      <div class="text-[11px] font-normal leading-snug text-muted-foreground sm:whitespace-nowrap sm:text-xs">
        {formatCNY(feeSplit.actualCny)} + 手续费 {formatCNY(feeSplit.feeCny)}
      </div>
    {/if}
    {#if entry.foreignAmount && entry.foreignCurrency}
      <div class="text-xs font-normal text-info-muted" title={foreignTooltip}>
        {formatForeign(entry.foreignAmount, entry.foreignCurrency)}
      </div>
    {/if}
  </div>

  <div class="actions flex items-center justify-end gap-1.5">
    {#if settlement}
      <button
        type="button"
        class="row-link flex h-9 items-center gap-1 font-display text-xs text-info-muted"
        onclick={() => entry.tripId && onOpenTrip?.(entry.tripId)}
      >
        查看旅行<ChevronRight class="size-3.5" aria-hidden="true" />
      </button>
    {:else}
      <Button
        type="button" variant="ghost" size="icon-sm"
        aria-label={`编辑${label}`} title="编辑"
        class="text-muted-foreground hover:text-foreground"
        onclick={onEdit}
      >
        <Pencil class="size-3.5" aria-hidden="true" />
      </Button>
      <Button
        type="button" variant="ghost" size="icon-sm"
        aria-label={`删除${label}`} title="删除"
        class="text-muted-foreground hover:text-destructive-muted"
        onclick={onDelete}
      >
        <Trash2 class="size-3.5" aria-hidden="true" />
      </Button>
    {/if}
  </div>
</div>

<style>
  .entry {
    grid-template-areas: "description amount" "note note" "time actions";
    grid-template-columns: minmax(0, 1fr) auto;
  }
  time { grid-area: time; }
  .description { grid-area: description; }
  .amount { grid-area: amount; }
  .actions { grid-area: actions; }
  @media (width < 40rem) {
    .description { display: contents; }
    .description > div { grid-area: description; align-self: start; }
    .description > p { grid-area: note; }
    .amount { align-self: start; }
    .actions { margin-block: -2px -6px; margin-right: -8px; }
  }
  @media (width >= 40rem) {
    .entry {
      grid-template-areas: "time description amount actions";
      grid-template-columns: 6.5rem minmax(0, 1fr) auto 4.75rem;
    }
  }
  @media (width >= 40rem) and (pointer: coarse) {
    .entry { grid-template-columns: 6.5rem minmax(0, 1fr) auto 5.75rem; }
  }
</style>
