<script lang="ts">
  import { decimalToNumber, formatCNY } from "@/lib/format";
  import type { CategoryAggregate } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    title,
    totalCny,
    items,
    emptyText = "暂无分类数据",
    embedded = false,
    highlightedId = $bindable<number | null>(null),
    onSelect
  }: {
    title: string;
    totalCny: string;
    items: CategoryAggregate[];
    emptyText?: string;
    embedded?: boolean;
    highlightedId?: number | null;
    onSelect?: (item: CategoryAggregate) => void;
  } = $props();

  let hoveredId = $state<number | null>(null);

  const effectiveActiveId = $derived(hoveredId ?? highlightedId);

  const SIZE = 184;
  const CENTER = SIZE / 2;
  const RADIUS = 68;
  const STROKE = 20;
  const CIRCUMFERENCE = 2 * Math.PI * RADIUS;

  interface Slice {
    item: CategoryAggregate;
    value: number;
    ratio: number;
    dashLength: number;
    dashOffset: number;
  }

  const positiveItems = $derived(
    items
      .filter((item) => decimalToNumber(item.amountCny) > 0)
      .sort((a, b) => decimalToNumber(b.amountCny) - decimalToNumber(a.amountCny))
  );

  const totalValue = $derived(
    positiveItems.reduce((sum, item) => sum + decimalToNumber(item.amountCny), 0)
  );

  const slices = $derived.by<Slice[]>(() => {
    if (totalValue <= 0) return [];
    let offset = 0;
    return positiveItems.map((item) => {
      const value = decimalToNumber(item.amountCny);
      const ratio = value / totalValue;
      const dashLength = ratio * CIRCUMFERENCE;
      const slice: Slice = {
        item,
        value,
        ratio,
        dashLength,
        dashOffset: -offset
      };
      offset += dashLength;
      return slice;
    });
  });

  const activeItem = $derived(
    effectiveActiveId !== null
      ? positiveItems.find((item) => item.categoryId === effectiveActiveId) ?? null
      : null
  );

  function setActive(id: number | null) {
    hoveredId = id;
    highlightedId = id;
  }
</script>

<div class={cn(embedded ? "flex flex-col" : "almanac-sheet flex flex-col p-5")}>
  {#if !embedded}
    <div class="almanac-rule-firm mb-4 flex items-baseline justify-between gap-2 pb-3">
      <h3 class="font-display text-sm font-semibold text-foreground">{title}</h3>
      <span class="font-body text-sm text-muted-foreground">
        <span class="num font-mono">{positiveItems.length}</span> 类有发生
      </span>
    </div>
  {/if}

  {#if slices.length === 0}
    <div class="flex flex-1 flex-col items-center justify-center py-6 text-center">
      <svg
        viewBox={`0 0 ${SIZE} ${SIZE}`}
        class="h-32 w-32"
        aria-hidden="true"
      >
        <circle
          cx={CENTER}
          cy={CENTER}
          r={RADIUS}
          fill="none"
          stroke="var(--color-rule)"
          stroke-width={STROKE}
        />
      </svg>
      <p class="mt-3 font-body text-sm text-muted-foreground">{emptyText}</p>
    </div>
  {:else}
    <div class={cn("flex flex-col items-center gap-5", !embedded && "sm:flex-row sm:items-center")}>
      <!-- Crisp Almanac SVG Ring -->
      <div class="relative shrink-0">
        <svg
          viewBox={`0 0 ${SIZE} ${SIZE}`}
          class="h-44 w-44"
          role="img"
          aria-label={`${title}环形占比图`}
        >
          <circle
            cx={CENTER}
            cy={CENTER}
            r={RADIUS}
            fill="none"
            stroke="var(--color-paper-2)"
            stroke-width={STROKE}
          />
          <g transform={`rotate(-90 ${CENTER} ${CENTER})`}>
            {#each slices as slice (slice.item.categoryId)}
              <circle
                cx={CENTER}
                cy={CENTER}
                r={RADIUS}
                fill="none"
                stroke={slice.item.color || "var(--color-ink)"}
                stroke-width={effectiveActiveId === slice.item.categoryId ? STROKE + 4 : STROKE}
                stroke-dasharray={`${Math.max(slice.dashLength - (slices.length > 1 ? 1.5 : 0), 0.5)} ${CIRCUMFERENCE}`}
                stroke-dashoffset={slice.dashOffset}
                opacity={effectiveActiveId !== null && effectiveActiveId !== slice.item.categoryId ? 0.32 : 1}
                class="cursor-pointer transition-opacity duration-150"
                role="button"
                tabindex="0"
                aria-label={`${slice.item.name} ${formatCNY(slice.item.amountCny)} 占比 ${slice.item.percentage}%`}
                onmouseenter={() => setActive(slice.item.categoryId)}
                onmouseleave={() => setActive(null)}
                onfocus={() => (hoveredId = slice.item.categoryId)}
                onblur={() => (hoveredId = null)}
                onclick={() => onSelect?.(slice.item)}
                onkeydown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    onSelect?.(slice.item);
                  }
                }}
              />
            {/each}
          </g>
        </svg>

        <!-- Center readout -->
        <div class="pointer-events-none absolute inset-0 flex flex-col items-center justify-center px-5 text-center">
          {#if activeItem}
            <span class="max-w-[7.5rem] truncate font-body text-xs text-muted-foreground">
              {activeItem.emoji}{activeItem.name}
            </span>
            <span class="num mt-0.5 font-mono text-sm font-medium text-foreground">
              {formatCNY(activeItem.amountCny)}
            </span>
            <span class="num font-mono text-xs text-muted-foreground">
              {activeItem.percentage}%
            </span>
          {:else}
            <span class="font-body text-xs text-muted-foreground">合计</span>
            <span class="num mt-0.5 font-mono text-sm font-medium text-foreground">
              {formatCNY(totalCny)}
            </span>
            <span class="font-body text-xs text-muted-foreground">悬停查看</span>
          {/if}
        </div>
      </div>

      <!-- Standalone Legend (hidden when embedded above a unified category table) -->
      {#if !embedded}
        <div class="w-full min-w-0 flex-1 divide-y divide-border border-t border-b border-border">
          {#each slices as slice (slice.item.categoryId)}
            <button
              type="button"
              class={cn(
                "surface-transition focus-ring-inset flex w-full items-center justify-between gap-3 whitespace-nowrap px-2 py-2 text-left text-sm",
                effectiveActiveId === slice.item.categoryId
                  ? "bg-surface-subtle text-foreground"
                  : "hover:bg-surface-subtle/60"
              )}
              onmouseenter={() => setActive(slice.item.categoryId)}
              onmouseleave={() => setActive(null)}
              onfocus={() => setActive(slice.item.categoryId)}
              onblur={() => setActive(null)}
              onclick={() => onSelect?.(slice.item)}
            >
              <span class="flex min-w-0 items-center gap-2">
                <span
                  class="size-2 shrink-0"
                  style={`background-color: ${slice.item.color || "var(--color-ink)"}`}
                  aria-hidden="true"
                ></span>
                <span class="truncate font-body text-foreground">
                  <span aria-hidden="true">{slice.item.emoji}</span>{slice.item.name}
                </span>
              </span>
              <span class="flex shrink-0 items-baseline gap-3">
                <span class="num font-mono text-sm font-medium text-foreground">
                  {formatCNY(slice.item.amountCny)}
                </span>
                <span class="num w-12 text-right font-mono text-xs text-muted-foreground">
                  {slice.item.percentage}%
                </span>
              </span>
            </button>
          {/each}
        </div>
      {/if}
    </div>
  {/if}
</div>
