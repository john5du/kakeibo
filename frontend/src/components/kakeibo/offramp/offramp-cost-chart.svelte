<script lang="ts">
  import { scaleBand, scaleLinear } from "d3-scale";
  import { line as d3Line } from "d3-shape";
  import { formatCostPeriodLabel, formatQty, formatRate } from "@/components/kakeibo/offramp/formatters";
  import { decimalToNumber, formatCNY } from "@/lib/format";
  import type { ComputedCostPeriod } from "@/lib/types";

  let { periods = [] }: { periods: ComputedCostPeriod[] } = $props();

  let width = $state(680);
  let height = $state(220);
  let hoveredIndex = $state<number | null>(null);

  function shortLabel(periodCode: string): string {
    const m = periodCode.match(/(\d{4})(\d{2})$/);
    if (m) return `${m[1].slice(2)}-${m[2]}`;
    return periodCode;
  }

  const items = $derived(
    [...periods]
      .sort((a, b) => a.periodCode.localeCompare(b.periodCode))
      .map((p) => {
        const endingAvg = p.endingAvgCost ? decimalToNumber(p.endingAvgCost) : null;
        const hasBuy = decimalToNumber(p.purchasedUsdt) > 0 && Boolean(p.monthBuyAvg);
        const monthBuyAvg = hasBuy ? decimalToNumber(p.monthBuyAvg!) : null;
        const endingUsdt = p.endingUsdt ? Math.max(0, decimalToNumber(p.endingUsdt)) : 0;
        return {
          period: p,
          label: shortLabel(p.periodCode),
          endingAvg: endingAvg !== null && Number.isFinite(endingAvg) && endingAvg > 0 ? endingAvg : null,
          monthBuyAvg: monthBuyAvg !== null && Number.isFinite(monthBuyAvg) && monthBuyAvg > 0 ? monthBuyAvg : null,
          endingUsdt
        };
      })
  );

  const validAvgCount = $derived(items.filter((it) => it.endingAvg !== null).length);
  const canRender = $derived(validAvgCount >= 2);
  const activeIndex = $derived(
    hoveredIndex !== null && hoveredIndex >= 0 && hoveredIndex < items.length
      ? hoveredIndex
      : Math.max(0, items.length - 1)
  );
  const activeItem = $derived(items[activeIndex] ?? null);

  const top = 16;
  const bottom = $derived(height - 28);
  const right = $derived(Math.max(56, width - 18));
  const plotHeight = $derived(Math.max(10, bottom - top));

  const yPriceScale = $derived.by(() => {
    const vals: number[] = [];
    for (const it of items) {
      if (it.endingAvg !== null) vals.push(it.endingAvg);
      if (it.monthBuyAvg !== null) vals.push(it.monthBuyAvg);
    }
    if (vals.length === 0) return scaleLinear().domain([6.5, 7.5]).range([bottom, top]);
    const rawMin = Math.min(...vals);
    const rawMax = Math.max(...vals);
    const span = Math.max(rawMax - rawMin, 0.04);
    const pad = span * 0.16;
    return scaleLinear()
      .domain([Math.max(0, rawMin - pad), rawMax + pad])
      .nice(4)
      .range([bottom, top]);
  });

  const maxUsdt = $derived(Math.max(1, ...items.map((it) => it.endingUsdt)));
  const holdingScale = $derived(scaleLinear().domain([0, maxUsdt]).range([0, plotHeight * 0.56]));

  const yTicks = $derived(
    yPriceScale.ticks(4).map((value) => ({
      value,
      y: yPriceScale(value),
      label: value.toFixed(3)
    }))
  );
  const left = $derived(Math.max(46, 12 + Math.max(4, ...yTicks.map((t) => t.label.length)) * 7.5));

  const xScale = $derived(
    scaleBand<number>()
      .domain(items.map((_, idx) => idx))
      .range([left, right])
  );
  const interval = $derived(xScale.bandwidth() || 1);

  const points = $derived(
    items.map((it, idx) => {
      const bandX = xScale(idx) ?? left + interval * idx;
      return {
        ...it,
        idx,
        bandX,
        x: bandX + interval / 2,
        avgY: it.endingAvg !== null ? yPriceScale(it.endingAvg) : null,
        buyY: it.monthBuyAvg !== null ? yPriceScale(it.monthBuyAvg) : null,
        barH: holdingScale(it.endingUsdt)
      };
    })
  );

  const avgLinePath = $derived(
    d3Line<(typeof points)[number]>()
      .defined((p) => p.avgY !== null)
      .x((p) => p.x)
      .y((p) => p.avgY as number)
      .digits(2)(points) ?? ""
  );

  const buyLinePath = $derived.by(() => {
    const buyPoints = points.filter((p) => p.buyY !== null);
    if (buyPoints.length < 2) return "";
    return (
      d3Line<(typeof points)[number]>()
        .x((p) => p.x)
        .y((p) => p.buyY as number)
        .digits(2)(buyPoints) ?? ""
    );
  });

  const maxLabels = $derived(Math.max(3, Math.floor(Math.max(120, right - left) / 56)));
  const labelStep = $derived(Math.max(1, Math.ceil(items.length / maxLabels)));
  const animKey = $derived(
    items.map((it) => `${it.period.id}:${it.endingAvg ?? ""}:${it.endingUsdt}`).join("|")
  );

  function shouldShowLabel(idx: number): boolean {
    if (items.length <= maxLabels) return true;
    if (idx === 0 || idx === items.length - 1) return true;
    if (idx % labelStep !== 0) return false;
    return (items.length - 1 - idx) * interval >= 48;
  }
</script>

{#if canRender}
  <div class="almanac-sheet overflow-hidden">
    <!-- Header & legend -->
    <div class="almanac-rule-firm sheet-heading flex flex-wrap items-center justify-between gap-2 px-4 py-3 sm:px-6">
      <h2 class="font-display text-base font-semibold">均价趋势</h2>
      <div class="flex flex-wrap items-center gap-3 font-body text-xs text-muted-foreground">
        <span class="inline-flex items-center gap-1.5">
          <span class="h-0.5 w-3.5 bg-primary-signal" aria-hidden="true"></span>
          期末均价
        </span>
        <span class="inline-flex items-center gap-1.5">
          <span class="h-0 w-3.5 border-t border-dashed border-info" aria-hidden="true"></span>
          当月买价
        </span>
        <span class="inline-flex items-center gap-1.5">
          <span class="h-2.5 w-2.5 bg-info/25" aria-hidden="true"></span>
          期末持仓
        </span>
      </div>
    </div>

    <!-- Active period readout strip -->
    <div class="flex min-h-[2.75rem] flex-wrap items-center gap-x-4 gap-y-1 border-b border-border bg-surface-subtle/35 px-4 py-2 text-xs sm:px-6">
      <span class="num font-mono text-sm font-semibold text-foreground">
        {formatCostPeriodLabel(activeItem?.period.periodCode)}
      </span>
      {#if activeItem}
        <span class="text-muted-foreground">
          期末均价
          <span class="num ml-1 font-mono font-medium text-primary-signal">
            {formatRate(activeItem.period.endingAvgCost, 6)}
          </span>
        </span>
        <span class="text-muted-foreground">
          当月买价
          <span class="num ml-1 font-mono font-medium text-info-muted">
            {activeItem.monthBuyAvg !== null ? formatRate(activeItem.period.monthBuyAvg, 4) : "无买入"}
          </span>
        </span>
        <span class="text-muted-foreground">
          期末持仓
          <span class="num ml-1 font-mono text-foreground">
            {formatQty(activeItem.period.endingUsdt, 3)} USDT
          </span>
        </span>
        <span class="text-muted-foreground">
          期末成本
          <span class="num ml-1 font-mono text-foreground">
            {activeItem.period.endingCostCny ? formatCNY(activeItem.period.endingCostCny) : "—"}
          </span>
        </span>
      {/if}
    </div>

    <!-- SVG Trend Chart -->
    <div class="px-2 py-3 sm:px-4">
      <div class="h-48 w-full sm:h-56" bind:clientWidth={width} bind:clientHeight={height}>
        <svg
          viewBox={`0 0 ${width} ${height}`}
          class="size-full"
          role="group"
          aria-label="原池持仓均价与当月买价趋势图"
          onpointerleave={(event) => {
            if (event.pointerType === "mouse") hoveredIndex = null;
          }}
        >
          <!-- Horizontal grid ticks -->
          {#each yTicks as tick (tick.value)}
            <line
              x1={left}
              x2={right}
              y1={tick.y}
              y2={tick.y}
              stroke="var(--color-rule)"
              stroke-dasharray="3 3"
            />
            <text x={left - 8} y={tick.y + 4} text-anchor="end">{tick.label}</text>
          {/each}

          <!-- Baseline -->
          <line x1={left} x2={right} y1={bottom} y2={bottom} stroke="var(--color-rule-2)" />

          <!-- Background ending USDT holding bars & lines -->
          {#key animKey}
            {#each points as p (p.period.id)}
              {#if p.barH > 0}
                <rect
                  x={p.x - Math.min(interval * 0.34, 18)}
                  y={bottom - p.barH}
                  width={Math.min(interval * 0.68, 36)}
                  height={p.barH}
                  fill="var(--color-info)"
                  opacity={p.idx === activeIndex ? 0.32 : 0.16}
                  style:--bar-index={p.idx}
                  class="holding-bar"
                />
              {/if}
            {/each}

            <!-- Dashed line connecting month buy avg points -->
            {#if buyLinePath}
              <path
                fill="none"
                stroke="var(--color-info)"
                stroke-width="1.5"
                stroke-dasharray="4 3"
                opacity="0.85"
                d={buyLinePath}
                class="buy-line"
              />
            {/if}

            <!-- Solid ending average cost line (gaps skipped via d3 line().defined()) -->
            {#if avgLinePath}
              <path
                fill="none"
                stroke="var(--color-accent-signal)"
                stroke-width="2.25"
                stroke-linejoin="round"
                pathLength="1"
                d={avgLinePath}
                class="cost-line"
              />
            {/if}
          {/key}

          <!-- Active hairline, data points, X labels, and hit rects -->
          {#each points as p (p.period.id)}
            {#if p.idx === activeIndex}
              <line
                x1={p.x}
                x2={p.x}
                y1={top}
                y2={bottom}
                stroke="var(--color-input-edge)"
                stroke-dasharray="3 3"
              />
            {/if}

            {#if p.buyY !== null}
              <circle
                cx={p.x}
                cy={p.buyY}
                r={p.idx === activeIndex ? 4 : 2.75}
                fill="var(--color-sheet)"
                stroke="var(--color-info)"
                stroke-width="1.75"
                class="plot-dot"
              />
            {/if}

            {#if p.avgY !== null}
              <circle
                cx={p.x}
                cy={p.avgY}
                r={p.idx === activeIndex ? 4.5 : 3}
                fill="var(--color-sheet)"
                stroke="var(--color-accent-signal)"
                stroke-width="2"
                class="plot-dot"
              />
            {/if}

            {#if shouldShowLabel(p.idx)}
              <text
                x={p.x}
                y={height - 8}
                text-anchor="middle"
                class={{ current: p.idx === activeIndex }}
              >
                {p.label}
              </text>
            {/if}

            <rect
              x={p.bandX}
              y="0"
              width={interval}
              {height}
              fill="transparent"
              class="cursor-pointer"
              role="button"
              tabindex="0"
              aria-label={`${formatCostPeriodLabel(p.period.periodCode)}，期末均价 ${formatRate(p.period.endingAvgCost, 6)}，当月买价 ${p.monthBuyAvg !== null ? formatRate(p.period.monthBuyAvg, 4) : "无买入"}，期末持仓 ${formatQty(p.period.endingUsdt, 3)} USDT`}
              onpointerenter={(event) => {
                if (event.pointerType === "mouse") hoveredIndex = p.idx;
              }}
              onfocus={() => (hoveredIndex = p.idx)}
              onclick={() => (hoveredIndex = p.idx)}
              onkeydown={(event) => {
                if (event.key === "Enter" || event.key === " ") {
                  event.preventDefault();
                  hoveredIndex = p.idx;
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
  text {
    font-family: var(--font-outlier);
    font-size: var(--text-xs);
    fill: var(--color-muted);
  }
  text.current {
    font-weight: 600;
    fill: var(--color-ink);
  }
  .holding-bar {
    transform-box: fill-box;
    transform-origin: 50% 100%;
    transition: opacity var(--dur-micro) ease;
    animation: almanac-bar-rise 360ms var(--ease-expo-out) calc(var(--bar-index, 0) * 18ms) both;
  }
  .cost-line {
    stroke-dasharray: 1;
    animation: almanac-stroke-draw 520ms var(--ease-expo-out) both;
  }
  .buy-line {
    animation: fade-in-soft 380ms var(--ease-expo-out) 140ms both;
  }
  .plot-dot {
    transition: r var(--dur-micro) var(--ease-expo-out), opacity var(--dur-micro) ease;
  }
  rect {
    -webkit-tap-highlight-color: transparent;
  }
  rect:focus-visible {
    outline: 2px solid var(--color-focus);
    outline-offset: -2px;
  }
  @media (prefers-reduced-motion: reduce) {
    .holding-bar,
    .cost-line,
    .buy-line {
      animation: none;
    }
    .cost-line {
      stroke-dasharray: none;
    }
    .holding-bar,
    .plot-dot {
      transition: none;
    }
  }
</style>
