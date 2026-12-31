<script lang="ts">
  import { ChevronRight } from "@lucide/svelte";
  import { buildRoseCallouts, buildRoseSlices, describeRingSectorPath } from "@/lib/analytics";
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
  let previewTouch = false;

  // Choose editorial callout density based on real CSS pixel width, falling back cleanly on narrow phones.
  const layout = $derived.by(() => {
    const w = Math.max(240, width);
    const h = Math.max(220, height);
    const cx = w / 2;
    const cy = h / 2;

    let labelMode: "full" | "compact" | "none" = w >= 500 ? "full" : w >= 360 ? "compact" : "none";
    let haloOffset = labelMode === "full" ? 10 : 8;
    let railOffset = labelMode === "full" ? 20 : 13;
    let maxRadius = 0;

    if (labelMode === "full") {
      const labelReserve = 122;
      maxRadius = Math.min(138, Math.floor((w - labelReserve * 2) / 2 - (railOffset + 5)), Math.floor(h / 2 - (haloOffset + 16)));
      if (maxRadius < 76) {
        labelMode = "compact";
        haloOffset = 8;
        railOffset = 13;
      }
    }

    if (labelMode === "compact") {
      const labelReserve = 86;
      maxRadius = Math.min(118, Math.floor((w - labelReserve * 2) / 2 - (railOffset + 5)), Math.floor(h / 2 - (haloOffset + 15)));
      if (maxRadius < 68) {
        labelMode = "none";
      }
    }

    if (labelMode === "none") {
      haloOffset = 0;
      railOffset = 0;
      maxRadius = Math.max(60, Math.min(126, Math.floor(w / 2 - 16), Math.floor(h / 2 - 16)));
    }

    const innerRadius = Math.max(14, Math.min(20, Math.round(maxRadius * 0.15)));
    const minOuterRadius = innerRadius + Math.max(9, Math.round((maxRadius - innerRadius) * 0.085));

    return { w, h, cx, cy, labelMode, haloOffset, railOffset, maxRadius, innerRadius, minOuterRadius };
  });

  const slices = $derived(
    buildRoseSlices(items, {
      innerRadius: layout.innerRadius,
      maxRadius: layout.maxRadius,
      minOuterRadius: layout.minOuterRadius,
      innerTuck: 1.5
    })
  );

  const topSlice = $derived(slices[0] ?? null);
  const active = $derived(slices.find((slice) => slice.item.categoryId === highlightedId) ?? null);
  const chartKey = $derived(slices.map((s) => `${s.item.categoryId}:${s.item.amountCny}`).join(","));

  const guideRings = $derived.by(() => {
    const span = layout.maxRadius - layout.innerRadius;
    return [
      { r: layout.innerRadius + span / 3, outer: false },
      { r: layout.innerRadius + (span * 2) / 3, outer: false },
      { r: layout.maxRadius, outer: true }
    ];
  });

  const spokes = $derived(
    slices.length >= 2
      ? slices.map((slice) => {
          const a = slice.startAngle - Math.PI / 2;
          const cos = Math.cos(a);
          const sin = Math.sin(a);
          return {
            id: slice.item.categoryId,
            x1: layout.innerRadius * cos,
            y1: layout.innerRadius * sin,
            x2: layout.maxRadius * cos,
            y2: layout.maxRadius * sin
          };
        })
      : []
  );

  const callouts = $derived(
    layout.labelMode === "none"
      ? []
      : buildRoseCallouts(slices, {
          cx: layout.cx,
          cy: layout.cy,
          maxRadius: layout.maxRadius,
          height: layout.h,
          railOffset: layout.railOffset,
          haloOffset: layout.haloOffset,
          minGap: layout.labelMode === "compact" ? 18 : 20,
          topPadding: 15,
          bottomPadding: 15,
          compact: layout.labelMode === "compact",
          maxNameChars: layout.labelMode === "compact" ? 4 : 5,
          activeCategoryId: highlightedId
        })
  );
</script>

{#if topSlice}
  <div class="flex flex-1 flex-col">
    <!-- Interactive Readout Strip (aligned with ParetoBarChart & right table header) -->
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
            style:background-color={topSlice.item.color || "var(--color-ink)"}
            aria-hidden="true"
          ></span>
          <span class="font-display text-sm font-semibold text-foreground">
            {#if topSlice.item.emoji}<span aria-hidden="true">{topSlice.item.emoji}</span> {/if}{topSlice.item.name}
          </span>
          <span class="num font-medium text-foreground">{formatCNY(topSlice.item.amountCny)}</span>
          <span class="num text-muted-foreground">({topSlice.item.percentage}%)</span>
        </div>
        <span class="ml-auto shrink-0 text-muted-foreground">
          <span class="num font-medium text-foreground">{slices.length}</span> 类有支出
        </span>
      {/if}
    </div>

    <!-- 1:1 CSS-Pixel Editorial Polar Rose Canvas -->
    <div class="flex flex-1 flex-col px-2 py-2 sm:px-4 sm:py-3">
      <div
        class="h-[260px] w-full sm:h-[310px] lg:min-h-[340px] lg:flex-1"
        bind:clientWidth={width}
        bind:clientHeight={height}
      >
        <svg
          width={layout.w}
          height={layout.h}
          viewBox={`0 0 ${layout.w} ${layout.h}`}
          class="block size-full select-none"
          role="group"
          aria-label={`${title}南丁格尔玫瑰图`}
          onpointerleave={(event) => {
            if (event.pointerType === "mouse") highlightedId = null;
          }}
          onpointerdown={(event) => {
            if (event.target === event.currentTarget) highlightedId = null;
          }}
        >
          <!-- Origin-centered polar canvas (d3-shape arcs centered at 0,0) -->
          <g transform={`translate(${layout.cx}, ${layout.cy})`}>
            <!-- Evenly spaced concentric guides & slice-aligned radial tracks -->
            <g pointer-events="none">
              {#each guideRings as ring (ring.r)}
                <circle
                  cx="0"
                  cy="0"
                  r={ring.r}
                  fill="none"
                  stroke="var(--color-rule)"
                  stroke-width="0.75"
                  stroke-dasharray={ring.outer ? undefined : "2 3"}
                  opacity={ring.outer ? 0.65 : 0.48}
                />
              {/each}
              {#each spokes as spoke (spoke.id)}
                <line
                  x1={spoke.x1}
                  y1={spoke.y1}
                  x2={spoke.x2}
                  y2={spoke.y2}
                  stroke="var(--color-rule)"
                  stroke-width="0.75"
                  opacity="0.38"
                />
              {/each}
              {#if slices.length >= 2}
                <!-- 12 o'clock clockwise origin index tick -->
                <line
                  x1="0"
                  y1={-layout.maxRadius}
                  x2="0"
                  y2={-layout.maxRadius - 4}
                  stroke="var(--color-rule-2)"
                  stroke-width="1"
                  opacity="0.72"
                />
              {/if}
            </g>

            <!-- Nightingale Rose petals with crisp outer arc caps and smooth radial hover bloom -->
            {#key chartKey}
              {#each slices as slice (slice.item.categoryId)}
                {const selected = $derived(active?.item.categoryId === slice.item.categoryId)}
                {const color = $derived(slice.item.color || "var(--color-ink)")}
                <g class={["petal-group", { selected }]} pointer-events="none">
                  <g class="petal-bloom" style:--petal-index={slice.rank - 1}>
                    <path
                      d={slice.path}
                      fill={color}
                      fill-opacity={active ? (selected ? 0.94 : 0.2) : 0.8}
                      fill-rule="evenodd"
                      stroke="var(--color-sheet)"
                      stroke-width="1"
                      stroke-linejoin="round"
                      class="petal-fill"
                    />
                    <path
                      d={slice.capPath}
                      fill="none"
                      stroke={color}
                      stroke-width={selected ? 2.5 : 2}
                      stroke-linecap="butt"
                      opacity={active ? (selected ? 1 : 0.26) : 1}
                      class="petal-cap"
                    />
                  </g>
                </g>
              {/each}
            {/key}

            <!-- Minimal precision center hub (masks tucked petal origins cleanly on hover) -->
            <g pointer-events="none">
              <circle
                cx="0"
                cy="0"
                r={layout.innerRadius}
                fill="var(--color-sheet)"
                stroke={active ? active.item.color || "var(--color-accent-signal)" : "var(--color-rule)"}
                stroke-width={active ? 1.5 : 1}
                class="hub-ring"
              />
              {#if active}
                <text
                  x="0"
                  y="0"
                  text-anchor="middle"
                  dominant-baseline="central"
                  class="hub-rank"
                >
                  #{active.rank}
                </text>
              {:else}
                <circle
                  cx="0"
                  cy="0"
                  r="2"
                  fill="var(--color-rule-2)"
                  opacity="0.7"
                />
              {/if}
            </g>

            <!-- Full-wedge hit targets (placed beneath callout labels so both wedges and labels are interactive) -->
            {#each slices as slice (slice.item.categoryId)}
              {const hitPath = $derived(
                describeRingSectorPath(
                  layout.innerRadius,
                  layout.maxRadius + Math.max(layout.haloOffset, 10),
                  slice.startAngle,
                  slice.endAngle
                )
              )}
              <path
                d={hitPath}
                fill="transparent"
                fill-rule="evenodd"
                class="hit-sector cursor-pointer"
                role="button"
                tabindex="0"
                aria-label={`第 ${slice.rank} 大支出 ${slice.item.name}，${formatCNY(slice.item.amountCny)}，占比 ${slice.item.percentage}%，${slice.item.count} 笔`}
                onpointerenter={(event) => {
                  if (event.pointerType === "mouse") highlightedId = slice.item.categoryId;
                }}
                onpointerdown={(event) => {
                  previewTouch = event.pointerType === "touch" && highlightedId !== slice.item.categoryId;
                }}
                onfocus={() => (highlightedId = slice.item.categoryId)}
                onblur={() => {
                  if (highlightedId === slice.item.categoryId) highlightedId = null;
                }}
                onclick={() => {
                  highlightedId = slice.item.categoryId;
                  if (!previewTouch) onSelect(slice.item);
                  previewTouch = false;
                }}
                onkeydown={(event) => {
                  if (event.key === "Enter" || event.key === " ") {
                    event.preventDefault();
                    onSelect(slice.item);
                  } else if (event.key === "Escape") {
                    event.preventDefault();
                    highlightedId = null;
                  }
                }}
              />
            {/each}
          </g>

          <!-- Editorial left/right leader-line callout labels -->
          {#each callouts as callout (callout.slice.item.categoryId)}
            {const selected = $derived(active?.item.categoryId === callout.slice.item.categoryId)}
            {const dimmed = $derived(active !== null && !selected)}
            {const color = $derived(callout.slice.item.color || "var(--color-ink)")}
            <g class="callout-group" opacity={dimmed ? 0.24 : 1}>
              <polyline
                points={callout.points}
                fill="none"
                stroke={selected ? color : "var(--color-rule)"}
                stroke-width={selected ? 1.25 : 0.85}
                stroke-linejoin="round"
                pointer-events="none"
              />
              <circle
                cx={callout.anchorX}
                cy={callout.anchorY}
                r={selected ? 2.6 : 1.9}
                fill={color}
                pointer-events="none"
              />
              <text
                x={callout.labelX}
                y={callout.labelY}
                text-anchor={callout.side === 1 ? "start" : "end"}
                dominant-baseline="central"
                aria-hidden="true"
                class={["callout-label cursor-pointer", { compact: layout.labelMode === "compact", selected }]}
                onpointerenter={(event) => {
                  if (event.pointerType === "mouse") highlightedId = callout.slice.item.categoryId;
                }}
                onpointerdown={(event) => {
                  previewTouch = event.pointerType === "touch" && highlightedId !== callout.slice.item.categoryId;
                }}
                onclick={() => {
                  highlightedId = callout.slice.item.categoryId;
                  if (!previewTouch) onSelect(callout.slice.item);
                  previewTouch = false;
                }}
              >
                <tspan class={["callout-name", { selected }]}>{callout.nameText}</tspan>
                <tspan dx={layout.labelMode === "compact" ? 3 : 5} class={["callout-pct", { selected }]}>{callout.pctText}</tspan>
              </text>
            </g>
          {/each}
        </svg>
      </div>
    </div>
  </div>
{/if}

<style>
  @keyframes rose-petal-bloom {
    from {
      opacity: 0;
      transform: scale(0.72);
    }
    to {
      opacity: 1;
      transform: scale(1);
    }
  }
  .petal-group {
    transform-box: view-box;
    transform-origin: 0px 0px;
    transform: scale(1);
    transition: transform var(--dur-short) var(--ease-out);
  }
  .petal-bloom {
    transform-box: view-box;
    transform-origin: 0px 0px;
    animation: rose-petal-bloom 420ms var(--ease-expo-out) calc(var(--petal-index, 0) * 22ms) both;
  }
  .petal-group.selected {
    transform: scale(1.028);
  }
  .petal-fill,
  .petal-cap,
  .callout-group {
    transition: opacity 160ms ease, fill-opacity 160ms ease, stroke 160ms ease;
  }
  .hub-ring {
    transition: stroke var(--dur-micro) ease;
  }
  .hub-rank {
    font-family: var(--font-outlier);
    font-size: 10px;
    font-weight: 600;
    fill: var(--color-ink);
  }
  .callout-label {
    -webkit-tap-highlight-color: transparent;
  }
  .callout-name {
    font-family: var(--font-display);
    font-size: 12px;
    font-weight: 500;
    fill: var(--color-ink-2);
  }
  .callout-label.compact .callout-name {
    font-size: 11px;
  }
  .callout-name.selected {
    font-weight: 600;
    fill: var(--color-ink);
  }
  .callout-pct {
    font-family: var(--font-outlier);
    font-size: 11px;
    fill: var(--color-muted);
  }
  .callout-label.compact .callout-pct {
    font-size: 10px;
  }
  .callout-pct.selected {
    font-weight: 600;
    fill: var(--color-accent-signal);
  }
  .hit-sector {
    -webkit-tap-highlight-color: transparent;
  }
  .hit-sector:focus-visible {
    outline: 2px solid var(--color-focus);
    outline-offset: -2px;
  }
  @media (prefers-reduced-motion: reduce) {
    .petal-group,
    .petal-fill,
    .petal-cap,
    .callout-group,
    .hub-ring {
      transition: none;
    }
    .petal-bloom {
      animation: none;
    }
  }
</style>
