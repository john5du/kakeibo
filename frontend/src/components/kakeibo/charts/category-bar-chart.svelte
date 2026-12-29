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

<div class="surface-panel flex flex-col p-5">
  <div class="mb-4 flex items-baseline justify-between gap-2">
    <h3 class="text-sm font-semibold text-foreground">{title}</h3>
    <span class="num font-mono text-xs text-muted-foreground">
      {nonZeroItems.length} / {items.length} 类有发生
    </span>
  </div>

  {#if nonZeroItems.length === 0}
    <div class="flex flex-1 items-center justify-center py-10 text-xs text-muted-foreground">
      {emptyText}
    </div>
  {:else}
    <div class="space-y-3">
      {#each nonZeroItems as item (item.categoryId)}
        <button
          type="button"
          class="surface-transition focus-ring group block w-full rounded-lg px-2 py-1.5 text-left hover:bg-surface-subtle/70"
          onclick={() => onSelect?.(item)}
        >
          <div class="flex items-baseline justify-between gap-2 text-xs">
            <span class="flex min-w-0 items-center gap-1.5 font-medium text-foreground">
              <span aria-hidden="true">{item.emoji}</span>
              <span class="truncate">{item.name}</span>
              <span class="num font-mono text-[11px] font-normal text-muted-foreground">
                {item.count} 笔
              </span>
            </span>
            <span class="flex shrink-0 items-baseline gap-2.5">
              <span class="num font-mono font-semibold text-foreground">
                {formatCNY(item.amountCny)}
              </span>
              <span class="num w-11 text-right font-mono text-muted-foreground">
                {item.percentage}%
              </span>
            </span>
          </div>
          <div class="mt-1.5 h-2 w-full overflow-hidden rounded-full bg-surface-subtle">
            <svg viewBox="0 0 100 8" preserveAspectRatio="none" class="h-full w-full" aria-hidden="true">
              <rect
                x="0"
                y="0"
                width={((peakAmount > 0 ? Math.max(0.02, decimalToNumber(item.amountCny) / peakAmount) : 0) * 100).toFixed(2)}
                height="8"
                rx="4"
                fill={item.color || "var(--foreground)"}
              />
            </svg>
          </div>
        </button>
      {/each}
    </div>
  {/if}
</div>
