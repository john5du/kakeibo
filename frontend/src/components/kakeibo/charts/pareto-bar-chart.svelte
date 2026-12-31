<script lang="ts">
  import { ChevronRight } from "@lucide/svelte";
  import { scaleBand, scaleLinear } from "d3-scale";
  import { line as d3Line } from "d3-shape";
  import { buildParetoSeries, niceAmountScale, paretoAxisLabel } from "@/lib/analytics";
  import { formatCNY, formatCompactCNYAxis } from "@/lib/format";
  import type { CategoryAggregate } from "@/lib/types";

  let { title, items, highlightedId = $bindable(null), onSelect }: {
    title: string;
    items: CategoryAggregate[];
    highlightedId?: number | null;
    onSelect: (item: CategoryAggregate) => void;
  } = $props();

  let viewportWidth = $state(480);
  let height = $state(192);
  let previewTouch = false;

  const pareto = $derived(buildParetoSeries(items));
  const entries = $derived(pareto.entries);
  const topEntry = $derived(entries[0] ?? null);
  const active = $derived(entries.find((entry) => entry.item.categoryId === highlightedId) ?? null);
  const showConcentration = $derived(
    pareto.pareto80Count !== null && pareto.pareto80Count < entries.length && pareto.pareto80PctText !== null
  );

  const top = 14;
  const bottom = $derived(Math.max(top + 40, height - 28));
  const scale = $derived(niceAmountScale(pareto.maxAmount, 4));
  const amountScale = $derived(scaleLinear().domain([0, scale.max]).range([bottom, top]));
  const pctScale = $derived(scaleLinear().domain([0, 100]).range([bottom, top]).clamp(true));
  const yTicks = $derived(
    scale.ticks.map((value) => ({
      value,
      y: amountScale(value),
      label: formatCompactCNYAxis(value),
      zero: value === 0
    }))
  );
  const left = $derived(Math.max(36, 10 + Math.max(...yTicks.map((tick) => tick.label.length)) * 7.5));
  const rightMargin = 40;
  const svgWidth = $derived(Math.max(viewportWidth, left + rightMargin + entries.length * 24));
  const right = $derived(Math.max(left + 40, svgWidth - rightMargin));
  const xScale = $derived(
    scaleBand<number>()
      .domain(entries.map((entry) => entry.item.categoryId))
      .range([left, right])
  );
  const interval = $derived(xScale.bandwidth() || 1);
  const barWidth = $derived(Math.max(8, Math.min(interval * 0.56, 36)));

  const pctTicks = [0, 50, 80, 100] as const;
  const y80 = $derived(pctScale(80));

  const bars = $derived(
    entries.map((entry, idx) => {
      const bandX = xScale(entry.item.categoryId) ?? left + interval * idx;
      const x = bandX + interval / 2;
      const amountY = amountScale(entry.amount);
      const barH = Math.max(2, bottom - amountY);
      const cumY = pctScale(entry.cumulativePct);
      return {
        ...entry,
        bandX,
        x,
        barX: x - barWidth / 2,
        barY: bottom - barH,
        barH,
        cumY,
        axisLabel: paretoAxisLabel(entry.item, interval)
      };
    })
  );

  const curveLine = d3Line<(typeof bars)[number]>()
    .x((bar) => bar.x)
    .y((bar) => bar.cumY)
    .digits(2);
  const fullCurvePath = $derived(curveLine(bars) ?? "");
  const activePrefixPath = $derived(
    active && active.rank >= 2 ? (curveLine(bars.slice(0, active.rank)) ?? "") : ""
  );
  const activeBar = $derived(active ? bars[active.rank - 1] ?? null : null);
  const chartKey = $derived(entries.map((entry) => `${entry.item.categoryId}:${entry.amount}`).join(","));
</script>

{#if topEntry}
  <div class="flex flex-1 flex-col">
    <!-- Interactive Pareto Readout Strip -->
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
          <span class="num text-muted-foreground">{active.item.percentage}%</span>
        </div>
        <div class="ml-auto flex shrink-0 items-center gap-2">
          <span class="text-muted-foreground">
            前 <span class="num font-medium text-foreground">{active.rank}</span> 类累计
            <span class="num font-semibold text-primary-signal">{active.cumulativePctText}%</span>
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
        <div class="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-0.5">
          {#if showConcentration}
            <span class="text-muted-foreground">
              前 <span class="num font-semibold text-primary-signal">{pareto.pareto80Count}</span> 类占
              <span class="num font-semibold text-foreground">{pareto.pareto80PctText}%</span>
            </span>
            <span class="hidden text-muted-foreground sm:inline">
              最高
              <span class="ml-1 font-medium text-foreground">
                {#if topEntry.item.emoji}<span aria-hidden="true">{topEntry.item.emoji}</span> {/if}{topEntry.item.name}
              </span>
              <span class="num ml-1">{formatCNY(topEntry.item.amountCny)}</span>
            </span>
          {:else}
            <span class="text-muted-foreground">
              占比最高
              <span class="ml-1 font-medium text-foreground">
                {#if topEntry.item.emoji}<span aria-hidden="true">{topEntry.item.emoji}</span> {/if}{topEntry.item.name}
              </span>
              <span class="num ml-1 font-medium text-foreground">{formatCNY(topEntry.item.amountCny)}</span>
              <span class="num ml-1">({topEntry.item.percentage}%)</span>
            </span>
          {/if}
        </div>
        <div class="ml-auto flex shrink-0 items-center gap-3 text-muted-foreground">
          <span class="inline-flex items-center gap-1">
            <span class="h-0.5 w-3 bg-foreground" aria-hidden="true"></span>累计占比
          </span>
          {#if entries.length >= 2}
            <span class="inline-flex items-center gap-1">
              <span class="h-0 w-3 border-t border-dashed border-primary-signal" aria-hidden="true"></span>80%
            </span>
          {/if}
        </div>
      {/if}
    </div>

    <!-- Responsive SVG Pareto Canvas -->
    <div class="flex flex-1 flex-col overflow-x-auto px-2 py-2.5 sm:px-4 sm:py-3 lg:py-4">
      <div class="h-44 w-full sm:h-52 lg:min-h-[260px] lg:flex-1" bind:clientWidth={viewportWidth} bind:clientHeight={height}>
        <svg
          width={svgWidth}
          {height}
          viewBox={`0 0 ${svgWidth} ${height}`}
          class="block select-none"
          role="group"
          aria-label={`${title}帕累托柱状图`}
          onpointerleave={(event) => {
            if (event.pointerType === "mouse") highlightedId = null;
          }}
          onpointerdown={(event) => {
            if (event.target === event.currentTarget) highlightedId = null;
          }}
        >
          <!-- Left Y-axis gridlines & amount ticks -->
          {#each yTicks as tick (tick.value)}
            <line
              x1={left}
              x2={right}
              y1={tick.y}
              y2={tick.y}
              stroke={tick.zero ? "var(--color-rule-2)" : "var(--color-rule)"}
              stroke-dasharray={tick.zero ? undefined : "3 3"}
            />
            <text x={left - 8} y={tick.y + 4} text-anchor="end" class="axis-tick">{tick.label}</text>
          {/each}

          <!-- Right Y-axis percentage ticks & 80% Pareto threshold rule -->
          {#if entries.length >= 2}
            <line
              x1={left}
              x2={right}
              y1={y80}
              y2={y80}
              stroke="var(--color-accent-signal)"
              stroke-dasharray="4 3"
              stroke-opacity="0.55"
            />
          {/if}
          {#each pctTicks as pct (pct)}
            <text
              x={right + 6}
              y={pctScale(pct) + 4}
              text-anchor="start"
              class={["axis-tick", { "pareto-tick": pct === 80 && entries.length >= 2 }]}
            >
              {pct}%
            </text>
          {/each}

          <!-- Active vertical hairline guide -->
          {#if activeBar}
            <line
              x1={activeBar.x}
              x2={activeBar.x}
              y1={top}
              y2={bottom}
              stroke="var(--color-input-edge)"
              stroke-dasharray="2 2"
              stroke-opacity="0.65"
            />
          {/if}

          <!-- Descending category expense bars & cumulative curve (re-keyed on data change, never hover) -->
          {#key chartKey}
            {#each bars as bar, barIdx (bar.item.categoryId)}
              {const selected = $derived(active?.item.categoryId === bar.item.categoryId)}
              {const inPrefix = $derived(active !== null && bar.rank < active.rank)}
              <rect
                x={bar.barX}
                y={bar.barY}
                width={barWidth}
                height={bar.barH}
                fill={bar.item.color || "var(--color-ink)"}
                stroke={selected ? "var(--color-ink)" : "none"}
                stroke-width={selected ? 1.5 : 0}
                opacity={active ? (selected ? 1 : inPrefix ? 0.52 : 0.22) : 0.88}
                style:--bar-index={barIdx}
                class="bar-rect bar-enter"
              />
            {/each}

            <!-- Cumulative percentage curve (with subtle sheet halo for contrast over bars) -->
            {#if bars.length >= 2 && fullCurvePath}
              <path
                fill="none"
                stroke="var(--color-sheet)"
                stroke-width="4"
                stroke-linejoin="round"
                stroke-linecap="square"
                opacity="0.78"
                pathLength="1"
                d={fullCurvePath}
                class="pareto-curve"
                pointer-events="none"
              />
              <path
                fill="none"
                stroke="var(--color-ink)"
                stroke-width="1.75"
                stroke-linejoin="round"
                stroke-linecap="square"
                opacity={active ? 0.32 : 0.9}
                pathLength="1"
                d={fullCurvePath}
                class="pareto-curve"
                pointer-events="none"
              />
            {/if}
          {/key}
          {#if activePrefixPath}
            <path
              fill="none"
              stroke="var(--color-ink)"
              stroke-width="2.25"
              stroke-linejoin="round"
              stroke-linecap="square"
              d={activePrefixPath}
              pointer-events="none"
            />
          {/if}

          <!-- Cumulative curve nodes -->
          {#each bars as bar (bar.item.categoryId)}
            {const selected = $derived(active?.item.categoryId === bar.item.categoryId)}
            {const inPrefix = $derived(active !== null && bar.rank < active.rank)}
            <circle
              cx={bar.x}
              cy={bar.cumY}
              r={selected ? 4.5 : inPrefix ? 3.25 : 3}
              fill={selected ? "var(--color-accent-signal)" : inPrefix ? "var(--color-ink)" : "var(--color-sheet)"}
              stroke={selected ? "var(--color-sheet)" : inPrefix ? "var(--color-sheet)" : "var(--color-ink)"}
              stroke-width={selected ? 2 : 1.75}
              opacity={active && !selected && !inPrefix ? 0.35 : 1}
              class="curve-dot"
              pointer-events="none"
            />
          {/each}

          <!-- X-axis category labels -->
          {#each bars as bar (bar.item.categoryId)}
            {const selected = $derived(active?.item.categoryId === bar.item.categoryId)}
            <text
              x={bar.x}
              y={height - 7}
              text-anchor="middle"
              class={["x-label", { current: selected }]}
              pointer-events="none"
            >
              {bar.axisLabel}
            </text>
          {/each}

          <!-- Full-height interactive column hit targets -->
          {#each bars as bar (bar.item.categoryId)}
            <rect
              x={bar.bandX}
              y="0"
              width={interval}
              {height}
              fill="transparent"
              class="hit-target cursor-pointer"
              role="button"
              tabindex="0"
              aria-label={`第 ${bar.rank} 大支出 ${bar.item.name}，${formatCNY(bar.item.amountCny)}，占比 ${bar.item.percentage}%，前 ${bar.rank} 类累计 ${bar.cumulativePctText}%`}
              onpointerenter={(event) => {
                if (event.pointerType === "mouse") highlightedId = bar.item.categoryId;
              }}
              onpointerdown={(event) => {
                previewTouch = event.pointerType === "touch" && highlightedId !== bar.item.categoryId;
              }}
              onfocus={() => (highlightedId = bar.item.categoryId)}
              onblur={() => {
                if (highlightedId === bar.item.categoryId) highlightedId = null;
              }}
              onclick={() => {
                highlightedId = bar.item.categoryId;
                if (!previewTouch) onSelect(bar.item);
                previewTouch = false;
              }}
              onkeydown={(event) => {
                if (event.key === "Enter" || event.key === " ") {
                  event.preventDefault();
                  onSelect(bar.item);
                } else if (event.key === "Escape") {
                  event.preventDefault();
                  highlightedId = null;
                }
              }}
            />
          {/each}
        </svg>
      </div>
    </div>
  </div>
{/if}

<style>
  .axis-tick {
    font-family: var(--font-outlier);
    font-size: 11px;
    fill: var(--color-muted);
  }
  .pareto-tick {
    fill: var(--color-accent-signal);
    font-weight: 600;
  }
  .x-label {
    font-family: var(--font-display);
    font-size: 11px;
    fill: var(--color-muted);
  }
  .x-label.current {
    fill: var(--color-ink);
    font-weight: 600;
  }
  .bar-rect {
    transition: opacity var(--dur-micro) ease;
  }
  .bar-enter {
    transform-box: fill-box;
    transform-origin: 50% 100%;
    animation: almanac-bar-rise 380ms var(--ease-expo-out) calc(var(--bar-index, 0) * 24ms) both;
  }
  .pareto-curve {
    stroke-dasharray: 1;
    animation: almanac-stroke-draw 540ms var(--ease-expo-out) 120ms both;
  }
  .curve-dot {
    transition: r 150ms var(--ease-expo-out), opacity 150ms ease;
  }
  .hit-target {
    -webkit-tap-highlight-color: transparent;
  }
  .hit-target:focus-visible {
    outline: 2px solid var(--color-focus);
    outline-offset: -2px;
  }
  @media (prefers-reduced-motion: reduce) {
    .bar-rect,
    .curve-dot {
      transition: none;
    }
    .bar-enter,
    .pareto-curve {
      animation: none;
      stroke-dasharray: none;
    }
  }
</style>
