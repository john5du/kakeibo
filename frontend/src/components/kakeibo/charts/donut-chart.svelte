<script lang="ts">
  import { decimalToNumber, formatCNY } from "@/lib/format";
  import type { CategoryAggregate } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    title,
    totalCny,
    items,
    emptyText = "暂无分类数据",
    onSelect
  }: {
    title: string;
    totalCny: string;
    items: CategoryAggregate[];
    emptyText?: string;
    onSelect?: (item: CategoryAggregate) => void;
  } = $props();

  let hoveredId = $state<number | null>(null);

  const SIZE = 192;
  const CENTER = SIZE / 2;
  const RADIUS = 70;
  const STROKE = 24;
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
    hoveredId !== null
      ? positiveItems.find((item) => item.categoryId === hoveredId) ?? null
      : null
  );
</script>

<div class="surface-panel flex flex-col p-5">
  <div class="mb-4 flex items-baseline justify-between gap-2">
    <h3 class="text-sm font-semibold text-foreground">{title}</h3>
    <span class="num font-mono text-xs text-muted-foreground">
      {positiveItems.length} 类有发生
    </span>
  </div>

  {#if slices.length === 0}
    <div class="flex flex-1 flex-col items-center justify-center py-8 text-center">
      <svg
        viewBox={`0 0 ${SIZE} ${SIZE}`}
        class="h-36 w-36"
        aria-hidden="true"
      >
        <circle
          cx={CENTER}
          cy={CENTER}
          r={RADIUS}
          fill="none"
          stroke="var(--border)"
          stroke-width={STROKE}
          stroke-dasharray="4 4"
        />
      </svg>
      <p class="mt-3 text-xs text-muted-foreground">{emptyText}</p>
    </div>
  {:else}
    <div class="flex flex-col items-center gap-5 sm:flex-row sm:items-center">
      <!-- SVG Ring -->
      <div class="relative shrink-0">
        <svg
          viewBox={`0 0 ${SIZE} ${SIZE}`}
          class="h-44 w-44 sm:h-48 sm:w-48"
          role="img"
          aria-label={`${title}环形占比图`}
        >
          <circle
            cx={CENTER}
            cy={CENTER}
            r={RADIUS}
            fill="none"
            stroke="var(--surface-subtle)"
            stroke-width={STROKE}
          />
          <g transform={`rotate(-90 ${CENTER} ${CENTER})`}>
            {#each slices as slice (slice.item.categoryId)}
              <circle
                cx={CENTER}
                cy={CENTER}
                r={RADIUS}
                fill="none"
                stroke={slice.item.color || "var(--foreground)"}
                stroke-width={hoveredId === slice.item.categoryId ? STROKE + 5 : STROKE}
                stroke-dasharray={`${Math.max(slice.dashLength - (slices.length > 1 ? 1.5 : 0), 0.5)} ${CIRCUMFERENCE}`}
                stroke-dashoffset={slice.dashOffset}
                opacity={hoveredId !== null && hoveredId !== slice.item.categoryId ? 0.35 : 1}
                class="cursor-pointer transition-opacity duration-150"
                role="button"
                tabindex="0"
                aria-label={`${slice.item.name} ${formatCNY(slice.item.amountCny)} 占比 ${slice.item.percentage}%`}
                onmouseenter={() => (hoveredId = slice.item.categoryId)}
                onmouseleave={() => (hoveredId = null)}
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

        <!-- Center readout (updates live on hover) -->
        <div class="pointer-events-none absolute inset-0 flex flex-col items-center justify-center px-6 text-center">
          {#if activeItem}
            <span class="max-w-[7.5rem] truncate text-xs text-muted-foreground">
              {activeItem.emoji}{activeItem.name}
            </span>
            <span class="num mt-0.5 font-mono text-sm font-semibold text-foreground">
              {formatCNY(activeItem.amountCny)}
            </span>
            <span class="num font-mono text-xs text-muted-foreground">
              {activeItem.percentage}%
            </span>
          {:else}
            <span class="text-xs text-muted-foreground">合计</span>
            <span class="num mt-0.5 font-mono text-sm font-semibold text-foreground">
              {formatCNY(totalCny)}
            </span>
            <span class="text-[11px] text-foreground-subtle">悬停查看明细</span>
          {/if}
        </div>
      </div>

      <!-- Interactive Legend -->
      <div class="w-full min-w-0 flex-1 space-y-1">
        {#each slices as slice (slice.item.categoryId)}
          <button
            type="button"
            class={cn(
              "surface-transition focus-ring flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs",
              hoveredId === slice.item.categoryId ? "bg-surface-subtle text-foreground" : "hover:bg-surface-subtle/70"
            )}
            onmouseenter={() => (hoveredId = slice.item.categoryId)}
            onmouseleave={() => (hoveredId = null)}
            onfocus={() => (hoveredId = slice.item.categoryId)}
            onblur={() => (hoveredId = null)}
            onclick={() => onSelect?.(slice.item)}
          >
            <span class="flex min-w-0 items-center gap-2">
              <span
                class="size-2.5 shrink-0 rounded-full"
                style={`background-color: ${slice.item.color || "var(--foreground)"}`}
                aria-hidden="true"
              ></span>
              <span class="truncate text-foreground">
                <span aria-hidden="true">{slice.item.emoji}</span>{slice.item.name}
              </span>
            </span>
            <span class="flex shrink-0 items-baseline gap-2">
              <span class="num font-mono font-medium text-foreground">
                {formatCNY(slice.item.amountCny)}
              </span>
              <span class="num w-11 text-right font-mono text-muted-foreground">
                {slice.item.percentage}%
              </span>
            </span>
          </button>
        {/each}
      </div>
    </div>
  {/if}
</div>
