<script lang="ts">
  import { decimalToNumber, formatCNY } from "@/lib/format";
  import type { CategoryAggregate } from "@/lib/types";

  let {
    title,
    items,
    emptyText = "当月暂无发生记录",
    onSelect
  }: {
    title: string;
    items: CategoryAggregate[];
    emptyText?: string;
    onSelect?: (item: CategoryAggregate) => void;
  } = $props();

  const sortedItems = $derived(
    [...items].sort((a, b) => {
      const diff = decimalToNumber(b.amountCny) - decimalToNumber(a.amountCny);
      if (diff !== 0) return diff;
      return a.sortOrder - b.sortOrder;
    })
  );

  const nonZeroItems = $derived(
    sortedItems.filter((item) => decimalToNumber(item.amountCny) > 0)
  );

  const peakAmount = $derived(
    nonZeroItems.reduce((max, item) => Math.max(max, decimalToNumber(item.amountCny)), 0)
  );
</script>

<div class="almanac-sheet flex flex-col">
  <div class="almanac-rule-firm flex items-baseline justify-between gap-2 px-5 py-3.5 sm:px-6">
    <h2 class="font-display text-base font-semibold text-foreground">{title}</h2>
    <span class="font-body text-sm text-muted-foreground">
      <span class="num font-mono">{nonZeroItems.length}</span> / <span class="num font-mono">{items.length}</span> 类有发生
    </span>
  </div>

  {#if nonZeroItems.length === 0}
    <div class="flex flex-1 items-center justify-center px-5 py-10 font-body text-sm text-muted-foreground">
      {emptyText}
    </div>
  {:else}
    <div class="divide-y divide-border px-3 py-2 sm:px-4">
      {#each nonZeroItems as item (item.categoryId)}
        <button
          type="button"
          class="surface-transition focus-ring-inset group block w-full whitespace-nowrap px-2 py-2.5 text-left hover:bg-surface-subtle/60"
          onclick={() => onSelect?.(item)}
        >
          <div class="flex items-baseline justify-between gap-3 text-sm">
            <span class="flex min-w-0 items-center gap-1.5 font-body font-medium text-foreground">
              <span aria-hidden="true">{item.emoji}</span>
              <span class="truncate">{item.name}</span>
              <span class="num font-mono text-xs font-normal text-muted-foreground">
                {item.count} 笔
              </span>
            </span>
            <span class="flex shrink-0 items-baseline gap-3">
              <span class="num font-mono text-sm font-medium text-foreground">
                {formatCNY(item.amountCny)}
              </span>
              <span class="num w-12 text-right font-mono text-xs text-muted-foreground">
                {item.percentage}%
              </span>
            </span>
          </div>
          <div class="mt-2 h-1.5 w-full overflow-hidden bg-surface-subtle">
            <svg viewBox="0 0 100 6" preserveAspectRatio="none" class="h-full w-full" aria-hidden="true">
              <rect
                x="0"
                y="0"
                width={((peakAmount > 0 ? Math.max(0.02, decimalToNumber(item.amountCny) / peakAmount) : 0) * 100).toFixed(2)}
                height="6"
                rx="1"
                fill={item.color || "var(--color-accent-signal)"}
              />
            </svg>
          </div>
        </button>
      {/each}
    </div>
  {/if}
</div>
