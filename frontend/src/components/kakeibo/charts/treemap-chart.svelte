<script lang="ts">
  import { ChevronRight } from "@lucide/svelte";
  import { buildTreemapTiles, formatCompactPercent } from "@/lib/analytics";
  import { formatCNY } from "@/lib/format";
  import type { CategoryAggregate } from "@/lib/types";

  let { title, items, highlightedId = $bindable(null), onSelect }: {
    title: string;
    items: CategoryAggregate[];
    highlightedId?: number | null;
    onSelect: (item: CategoryAggregate) => void;
  } = $props();

  let width = $state(520);
  let height = $state(340);
  let ready = $state(false);
  let previewTouch = false;

  $effect(() => {
    let raf1 = 0;
    let raf2 = 0;
    raf1 = requestAnimationFrame(() => {
      raf2 = requestAnimationFrame(() => {
        ready = true;
      });
    });
    return () => {
      cancelAnimationFrame(raf1);
      cancelAnimationFrame(raf2);
    };
  });

  const tiles = $derived(buildTreemapTiles(items, { width, height }));
  const topTile = $derived(tiles[0] ?? null);
  const active = $derived(tiles.find((tile) => tile.item.categoryId === highlightedId) ?? null);

  function tileBox(tile: (typeof tiles)[number]) {
    const gx = Math.min(1, tile.width / 4);
    const gy = Math.min(1, tile.height / 4);
    const w = Math.max(2, tile.width - gx * 2);
    const h = Math.max(2, tile.height - gy * 2);
    const tier: "large" | "medium" | "compact" | "strip" | "micro" =
      w >= 112 && h >= 82
        ? "large"
        : w >= 76 && h >= 54
          ? "medium"
          : w >= 48 && h >= 36
            ? "compact"
            : w >= 62 && h >= 22
              ? "strip"
              : "micro";
    return {
      left: tile.x + gx,
      top: tile.y + gy,
      width: w,
      height: h,
      tier
    };
  }
</script>

{#if topTile}
  <div class="flex flex-1 flex-col">
    <!-- Interactive Readout Strip (aligned with RoseChart, ParetoBarChart & right table header) -->
    <div class="flex min-h-[2.75rem] flex-wrap items-center justify-between gap-x-4 gap-y-1 border-b border-border bg-surface-subtle/30 px-4 py-2 text-xs sm:px-6">
      {#if active}
        <div class="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-0.5">
          <span
            class="size-2.5 shrink-0"
            style:background-color={active.item.color || "var(--color-ink)"}
            aria-hidden="true"
          ></span>
          <span class="num text-muted-foreground">#{active.rank}</span>
          <span class="font-display text-sm font-semibold text-foreground">
            {#if active.item.emoji}<span aria-hidden="true">{active.item.emoji}</span> {/if}{active.item.name}
          </span>
          <span class="num font-medium text-foreground">{formatCNY(active.item.amountCny)}</span>
          <span class="num font-semibold text-primary-signal">{active.item.percentage}%</span>
        </div>
        <div class="ml-auto flex shrink-0 items-center gap-2">
          <span class="text-muted-foreground">
            <span class="num font-medium text-foreground">{active.item.count}</span> 笔
          </span>
          <button
            type="button"
            onclick={() => onSelect(active.item)}
            class="focus-ring inline-flex min-h-8 items-center gap-0.5 font-display text-xs font-medium text-primary-signal hover:underline pointer-coarse:min-h-10"
          >
            <span>查看流水</span>
            <ChevronRight class="size-3.5" aria-hidden="true" />
          </button>
        </div>
      {:else}
        <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
          <span class="text-muted-foreground">占比最高</span>
          <span
            class="size-2 shrink-0"
            style:background-color={topTile.item.color || "var(--color-ink)"}
            aria-hidden="true"
          ></span>
          <span class="font-display text-sm font-semibold text-foreground">
            {#if topTile.item.emoji}<span aria-hidden="true">{topTile.item.emoji}</span> {/if}{topTile.item.name}
          </span>
          <span class="num font-medium text-foreground">{formatCNY(topTile.item.amountCny)}</span>
          <span class="num text-muted-foreground">({topTile.item.percentage}%)</span>
        </div>
        <span class="ml-auto shrink-0 text-muted-foreground">
          <span class="num font-medium text-foreground">{tiles.length}</span> 类有支出
        </span>
      {/if}
    </div>

    <!-- Squarified Almanac Treemap Canvas -->
    <div class="flex flex-1 flex-col p-3 sm:p-4">
      <div
        class="relative h-[248px] w-full select-none sm:h-[296px] lg:min-h-[328px] lg:flex-1"
        role="group"
        aria-label={`${title}矩形树图`}
        bind:clientWidth={width}
        bind:clientHeight={height}
        onpointerleave={(event) => {
          if (event.pointerType === "mouse") highlightedId = null;
        }}
        onpointerdown={(event) => {
          if (event.target === event.currentTarget) highlightedId = null;
        }}
      >
        {#each tiles as tile (tile.item.categoryId)}
          {const box = $derived(tileBox(tile))}
          {const selected = $derived(active?.item.categoryId === tile.item.categoryId)}
          {const dimmed = $derived(active !== null && !selected)}
          <button
            type="button"
            class={["tile focus-ring-inset absolute flex flex-col overflow-hidden text-left", { selected, dimmed, morph: ready }]}
            style:left={`${box.left}px`}
            style:top={`${box.top}px`}
            style:width={`${box.width}px`}
            style:height={`${box.height}px`}
            style:--tile-color={tile.item.color || "var(--color-ink)"}
            style:--tile-rank={tile.rank - 1}
            aria-label={`第 ${tile.rank} 大支出 ${tile.item.name}，${formatCNY(tile.item.amountCny)}，占比 ${tile.item.percentage}%，${tile.item.count} 笔`}
            onpointerenter={(event) => {
              if (event.pointerType === "mouse") highlightedId = tile.item.categoryId;
            }}
            onpointerdown={(event) => {
              previewTouch = event.pointerType === "touch" && highlightedId !== tile.item.categoryId;
            }}
            onfocus={() => (highlightedId = tile.item.categoryId)}
            onblur={() => {
              if (highlightedId === tile.item.categoryId) highlightedId = null;
            }}
            onclick={() => {
              highlightedId = tile.item.categoryId;
              if (!previewTouch) onSelect(tile.item);
              previewTouch = false;
            }}
            onkeydown={(event) => {
              if (event.key === "Escape") {
                event.preventDefault();
                highlightedId = null;
              }
            }}
          >
            {#if box.tier === "large"}
              <div class="tile-inner flex h-full w-full flex-col justify-between p-2.5 sm:p-3">
                <div class="flex items-baseline justify-between gap-1.5">
                  <span class="truncate font-display text-[13px] font-semibold leading-tight text-foreground">
                    {tile.item.name}
                  </span>
                  <span class="num shrink-0 text-[11px] text-muted-foreground">#{tile.rank}</span>
                </div>
                <div class="min-w-0">
                  <div class="num truncate text-base font-semibold leading-tight text-foreground sm:text-lg">
                    {tile.item.percentage}%
                  </div>
                  <div class="num mt-0.5 truncate text-[11px] text-muted-foreground">
                    {formatCNY(tile.item.amountCny)}
                  </div>
                </div>
              </div>
            {:else if box.tier === "medium"}
              <div class="tile-inner flex h-full w-full flex-col justify-between p-2">
                <span class="truncate font-display text-xs font-semibold leading-tight text-foreground">
                  {tile.item.name}
                </span>
                <span class="num truncate text-[13px] font-semibold leading-tight text-foreground">
                  {tile.item.percentage}%
                </span>
              </div>
            {:else if box.tier === "compact"}
              <div class="tile-inner flex h-full w-full flex-col justify-start gap-0.5 px-1.5 py-1">
                <span class="truncate font-display text-[11px] font-semibold leading-tight text-foreground">
                  {tile.item.name}
                </span>
                <span class="num truncate text-[10px] leading-tight text-muted-foreground">
                  {box.width >= 60 ? `${tile.item.percentage}%` : formatCompactPercent(tile.item.percentage)}
                </span>
              </div>
            {:else if box.tier === "strip"}
              <div class="tile-inner flex h-full w-full items-center justify-between gap-1 px-1.5">
                <span class="truncate font-display text-[11px] font-medium leading-none text-foreground">
                  {tile.item.name}
                </span>
                <span class="num shrink-0 text-[10px] leading-none text-muted-foreground">
                  {formatCompactPercent(tile.item.percentage)}
                </span>
              </div>
            {/if}
          </button>
        {/each}
      </div>
    </div>
  </div>
{/if}

<style>
  .tile {
    --tile-wash: 19%;
    --tile-wash-active: 29%;
    --tile-border-mix: 36%;
    min-width: 0;
    min-height: 0;
    cursor: pointer;
    -webkit-tap-highlight-color: transparent;
    background-color: color-mix(in oklab, var(--tile-color) var(--tile-wash), var(--color-sheet));
    border-top: 3px solid var(--tile-color);
    border-right: 1px solid color-mix(in oklab, var(--tile-color) var(--tile-border-mix), var(--color-rule));
    border-bottom: 1px solid color-mix(in oklab, var(--tile-color) var(--tile-border-mix), var(--color-rule));
    border-left: 1px solid color-mix(in oklab, var(--tile-color) var(--tile-border-mix), var(--color-rule));
    transition:
      background-color var(--dur-micro) ease,
      border-color var(--dur-micro) ease,
      opacity var(--dur-micro) ease;
  }
  .tile.morph {
    transition:
      left 360ms var(--ease-expo-out),
      top 360ms var(--ease-expo-out),
      width 360ms var(--ease-expo-out),
      height 360ms var(--ease-expo-out),
      background-color var(--dur-micro) ease,
      border-color var(--dur-micro) ease,
      opacity var(--dur-micro) ease;
  }
  .tile-inner {
    animation: almanac-sheet-in 280ms var(--ease-expo-out) calc(var(--tile-rank, 0) * 18ms) both;
  }
  :global(:root.dark) .tile,
  :global([data-mode="dark"]) .tile {
    --tile-wash: 23%;
    --tile-wash-active: 35%;
    --tile-border-mix: 42%;
  }
  .tile.selected {
    background-color: color-mix(in oklab, var(--tile-color) var(--tile-wash-active), var(--color-sheet));
    border-right-color: var(--tile-color);
    border-bottom-color: var(--tile-color);
    border-left-color: var(--tile-color);
    box-shadow: inset 0 0 0 1px var(--tile-color);
    z-index: 2;
  }
  .tile.dimmed {
    opacity: 0.34;
  }
  .tile:active {
    transform: none;
  }
  @media (prefers-reduced-motion: reduce) {
    .tile,
    .tile.morph {
      transition: none;
    }
    .tile-inner {
      animation: none;
    }
  }
</style>
