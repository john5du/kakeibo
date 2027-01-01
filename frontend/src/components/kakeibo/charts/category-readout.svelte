<script lang="ts">
  import { ChevronRight } from "@lucide/svelte";
  import { formatCNY } from "@/lib/format";
  import type { BreakdownItem } from "@/lib/analytics";

  let { item, rank, itemCount, countUnit = "类", cumulativePct, onSelect }: {
    item: BreakdownItem;
    rank?: number;
    itemCount: number;
    countUnit?: string;
    cumulativePct?: string;
    onSelect: (item: BreakdownItem) => void;
  } = $props();
</script>

<div class="@container border-b border-border bg-surface-subtle/30 text-xs text-muted-foreground">
  <div data-long={item.name.length > 8 || formatCNY(item.amountCny).length > 11} class="readout flex min-h-11 flex-wrap items-center gap-x-2 gap-y-1 px-4 py-2 sm:px-6">
    {#if rank}
      <span class="num">#{rank}</span>
    {:else}
      <span>占比最高</span>
    {/if}
    <span class="category inline-flex min-w-0 items-center gap-1.5 font-display text-sm font-semibold text-foreground">
      <span class="size-2 shrink-0" style:background-color={item.color || "var(--color-ink)"} aria-hidden="true"></span>
      <span class="[overflow-wrap:anywhere]">{#if item.emoji}<span aria-hidden="true">{item.emoji}</span> {/if}{item.name}</span>
    </span>
    <span class="figures num inline-flex flex-wrap gap-x-2">
      <span class="font-medium text-foreground">{formatCNY(item.amountCny)}</span>
      <span class={{ highlight: rank !== undefined }}>{item.percentage}%</span>
    </span>
    {#if rank}
      {#if cumulativePct}
        <span class="detail">前 {rank} {countUnit}累计 <span class="num font-medium text-foreground">{cumulativePct}%</span></span>
      {:else}
        <span class="detail"><span class="num">{item.count}</span> 笔</span>
      {/if}
      <button
        type="button"
        class="focus-ring-inset -my-2 ml-auto inline-flex min-h-11 items-center gap-0.5 font-display font-medium text-primary-signal hover:underline"
        onpointerdown={(event) => event.preventDefault()}
        onclick={() => onSelect(item)}
      >
        查看流水 <ChevronRight class="size-3.5" aria-hidden="true" />
      </button>
    {:else}
      <span class="ml-auto"><span class="num font-medium text-foreground">{itemCount}</span> {countUnit}有支出</span>
    {/if}
  </div>
</div>

<style>
  .highlight { color: var(--color-accent-signal); font-weight: 600; }
  @container (width < 29rem) {
    .readout {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr) fit-content(66%);
      grid-template-rows: minmax(1.75rem, auto) auto;
    }
    .readout > :last-child { grid-area: 1 / 3; }
    .detail { grid-area: 1 / 2; }
    .category { grid-area: 2 / 1 / 3 / 3; }
    .figures { grid-area: 2 / 3; justify-content: end; }
    .readout[data-long="true"] .category { grid-column: 1 / -1; }
    .readout[data-long="true"] .figures { grid-area: 3 / 1 / 4 / -1; }
  }
</style>
