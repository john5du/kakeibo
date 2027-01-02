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
  const recurring = $derived("sourceType" in entry && entry.sourceType === "recurring");
  const direction = $derived("direction" in entry ? entry.direction : null);
  const label = $derived(direction ? "流水" : "旅行明细");
  const amount = $derived(formatCNY(entry.amountCny, { signed: direction === "income" }));
  const feeSplit = $derived(splitTransactionFee(entry.amountCny, entry.feeCny));
  const tripRate = $derived(
    direction === null ? formatImpliedRate(entry.amountCny, entry.foreignAmount, entry.foreignCurrency) : null
  );
  const foreignTooltip = $derived.by(() => {
    if (!tripRate) return undefined;
    if (!feeSplit?.hasFee) return tripRate;
    const actualRate = formatImpliedRate(feeSplit.actualCny, entry.foreignAmount, entry.foreignCurrency);
    return actualRate ? `${tripRate}（按实际交易价 ${actualRate}）` : tripRate;
  });
</script>

<div data-long={amount.length > 11 || (entry.categoryName?.length ?? 0) > 10}
  data-extra={recurring || (entry.accountName?.length ?? 0) > 6}
  class="entry surface-transition relative grid items-center gap-x-2 px-4 pt-2.5 pb-1 text-sm hover:bg-surface-subtle/45 md:gap-x-4 md:px-6 md:py-3">
  <time datetime={entry.occurredAt} class="num text-xs text-muted-foreground">
    {formatShortDateTime(entry.occurredAt)}
  </time>

  <div class="description min-w-0 space-y-1 [overflow-wrap:anywhere]">
    <div class="identity flex flex-wrap items-center gap-x-2 gap-y-1">
      <span class="category inline-flex min-w-0 items-baseline gap-1 font-display font-medium leading-snug">
        {#if entry.categoryEmoji}<span class="leading-none" aria-hidden="true">{entry.categoryEmoji}</span>{/if}
        <span class="text-balance">{entry.categoryName ?? "未分类"}</span>
      </span>
      <div class="tags contents">
        {#if entry.accountName}
          <Badge variant="secondary" class="px-1.5">{entry.accountName}</Badge>
        {/if}
        {#if settlement}
          <Badge variant="info" class="gap-1 px-1.5">
            <Compass class="size-3" aria-hidden="true" />
            旅行结账
          </Badge>
        {:else if recurring}
          <Badge variant="outline" class="gap-1 px-1.5">
            <CalendarClock class="size-3" aria-hidden="true" />
            自动记账
          </Badge>
        {/if}
      </div>
    </div>
    {#if entry.note}
      <p class="text-muted-foreground">{entry.note}</p>
    {/if}
  </div>

  <div class="amount num text-right font-medium">
    <span class={cn("max-md:text-[0.9375rem]", direction === "income" ? "text-success-muted" : "max-md:text-primary-signal")}>
      {direction === "expense" ? `-${amount}` : amount}
    </span>
    {#if feeSplit?.hasFee || (entry.foreignAmount && entry.foreignCurrency)}
      <div class="payment text-xs font-normal text-muted-foreground">
        {#if feeSplit?.hasFee}
          <div class="flex flex-wrap justify-end gap-x-1">
            <span>{formatCNY(feeSplit.actualCny)}</span>
            <span>+ 手续费 {formatCNY(feeSplit.feeCny)}</span>
          </div>
        {/if}
        {#if entry.foreignAmount && entry.foreignCurrency}
          <div class="flex flex-wrap items-baseline justify-end gap-x-2" title={foreignTooltip}>
            <span class="text-info-muted">{formatForeign(entry.foreignAmount, entry.foreignCurrency)}</span>
            {#if tripRate}
              <span>{feeSplit?.hasFee ? "含费 " : ""}{tripRate}</span>
            {/if}
          </div>
        {/if}
      </div>
    {/if}
  </div>

  <div class="actions flex items-center justify-end md:gap-1.5">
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
    grid-template-areas: "description amount" "payment payment" "tags tags" "note note" "time actions";
    grid-template-columns: minmax(0, 1fr) auto;
  }
  time { grid-area: time; }
  .description { grid-area: description; }
  .amount { grid-area: amount; min-width: 0; overflow-wrap: anywhere; }
  .payment { margin-top: var(--space-3xs); }
  .actions { grid-area: actions; }
  @media (width < 48rem) {
    .description, .amount { display: contents; }
    .identity, .category { grid-area: description; align-self: start; }
    .entry[data-extra="true"] .identity { display: contents; }
    .entry[data-extra="true"] .tags {
      grid-area: tags;
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-2xs) var(--space-xs);
      margin-top: var(--space-2xs);
    }
    .description > p { grid-area: note; margin-top: var(--space-2xs); }
    .amount > span { grid-area: amount; align-self: start; }
    .payment {
      grid-area: payment;
      margin-top: var(--space-2xs);
    }
    .actions { margin-right: -8px; }
  }
  @media (width < 26rem) {
    .entry[data-long="true"] {
      grid-template-areas: "description description" "amount amount" "payment payment" "tags tags" "note note" "time actions";
    }
    .entry[data-long="true"] .amount > span { margin-top: var(--space-2xs); }
  }
  @media (width >= 48rem) {
    .entry {
      grid-template-areas: "time description amount actions";
      grid-template-columns: 6.5rem minmax(0, 1fr) fit-content(44%) 4.75rem;
    }
  }
  @media (width >= 48rem) and (pointer: coarse) {
    .entry { grid-template-columns: 6.5rem minmax(0, 1fr) fit-content(44%) 5.875rem; }
  }
</style>
