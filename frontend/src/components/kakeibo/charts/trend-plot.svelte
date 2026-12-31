<script lang="ts">
  import { scaleBand, scaleLinear } from "d3-scale";
  import { line as d3Line } from "d3-shape";
  import { decimalToNumber, formatCNY, formatCompactCNYAxis } from "@/lib/format";
  import type { MonthAggregate } from "@/lib/types";

  let { series, period = $bindable(), through, daily = false, balance = false, onSelect }: {
    series: Omit<MonthAggregate, "month">[];
    period: number;
    through: number;
    daily?: boolean;
    balance?: boolean;
    onSelect: (period: number) => void;
  } = $props();

  let width = $state(680);
  let height = $state(240);
  let previewTouch = false;

  // Use CSS pixels to keep labels, strokes and hit areas stable on resize.
  const top = 14;
  const bottom = $derived(height - 28);
  const yScale = $derived.by(() => {
    const values = series.flatMap((row) => balance
      ? [decimalToNumber(row.balanceCny)]
      : [decimalToNumber(row.incomeCny), decimalToNumber(row.expenseCny)]);
    const min = Math.min(0, ...values);
    const max = Math.max(0, ...values);
    const domain: [number, number] =
      max - min < 0.04
        ? min < 0 && max === 0
          ? [-0.04, 0]
          : [min, Math.max(max, min + 0.04)]
        : [min, max];
    return scaleLinear().domain(domain).nice(4).range([bottom, top]);
  });
  const ticks = $derived(
    yScale.ticks(4).map((value) => ({
      value,
      y: yScale(value),
      label: formatCompactCNYAxis(value),
      zero: value === 0
    }))
  );
  const left = $derived(10 + Math.max(2, ...ticks.map((tick) => tick.label.length)) * 8);
  const xScale = $derived(
    scaleBand<number>()
      .domain(series.map((_, i) => i + 1))
      .range([left, Math.max(left + 1, width - 6)])
  );
  const interval = $derived(xScale.bandwidth() || 1);
  const points = $derived(series.map((item, i) => {
    const index = i + 1;
    const bandX = xScale(index) ?? left + interval * i;
    return {
      item,
      index,
      bandX,
      x: bandX + interval / 2,
      income: yScale(decimalToNumber(item.incomeCny)),
      expense: yScale(decimalToNumber(item.expenseCny)),
      balance: yScale(decimalToNumber(item.balanceCny))
    };
  }));
  const seriesLines = $derived.by(() => {
    const visible = points.slice(0, through);
    const makeLine = (accessor: (p: (typeof points)[number]) => number) =>
      d3Line<(typeof points)[number]>().x((p) => p.x).y(accessor).digits(2)(visible) ?? "";
    return [
      { key: "income", stroke: "var(--color-success)", d: makeLine((p) => p.income) },
      { key: "expense", stroke: "var(--color-accent-signal)", d: makeLine((p) => p.expense) }
    ];
  });
  const zero = $derived(yScale(0));
  const title = $derived(balance ? "月度结余柱状图" : daily ? "每日累计收支折线图" : "月度收支趋势折线图");
  const animKey = $derived(
    `${balance ? "b" : daily ? "d" : "m"}:${series.length}:${through}:${series.map((s) => `${s.incomeCny}/${s.expenseCny}`).join("|")}`
  );
</script>

<div class="flex flex-1 flex-col px-2 py-3 sm:px-4">
  <div class="h-44 flex-auto sm:h-60" bind:clientWidth={width} bind:clientHeight={height}>
    <svg viewBox={`0 0 ${width} ${height}`} class="size-full" role="group" aria-label={title}>
      {#each ticks as tick (tick.value)}
        <line x1={left} x2={Math.max(left + 1, width - 6)} y1={tick.y} y2={tick.y}
          stroke={tick.zero ? "var(--color-rule-2)" : "var(--color-rule)"} stroke-dasharray={tick.zero ? undefined : "3 3"} />
        <text x={left - 8} y={tick.y + 4} text-anchor="end">{tick.label}</text>
      {/each}
      {#if !balance}
        {#key animKey}
          {#each seriesLines as lineItem, lineIdx (lineItem.key)}
            {#if lineItem.d}
              <path
                fill="none"
                stroke={lineItem.stroke}
                stroke-width="2.5"
                stroke-linejoin="round"
                pathLength="1"
                d={lineItem.d}
                style:--line-delay={`${lineIdx * 70}ms`}
                class="trend-line"
              />
            {/if}
          {/each}
        {/key}
      {/if}
      {#key animKey}
        {#each points as point, pointIdx (point.index)}
          {const current = $derived(point.index === period)}
          {#if balance}
            {#if current}
              <rect x={point.bandX} y={top} width={interval} height={Math.max(0, bottom - top)}
                fill="var(--color-paper-2)" opacity="0.5" pointer-events="none" />
            {/if}
            <rect
              x={point.x - interval * 0.31}
              y={Math.min(point.balance, zero)}
              width={interval * 0.62}
              height={Math.abs(zero - point.balance)}
              fill={point.balance > zero ? "var(--color-error)" : "var(--color-info)"}
              opacity={current ? 1 : 0.72}
              style:--bar-index={pointIdx}
              class={["balance-bar", point.balance > zero ? "deficit" : "surplus"]}
            />
          {:else if point.index <= through}
            {#if current}
              <line x1={point.x} y1={top} x2={point.x} y2={bottom} stroke="var(--color-input-edge)" stroke-dasharray="3 3" class="guide-line" />
            {/if}
            {#if !daily || current}
              <circle cx={point.x} cy={point.income} r={current ? 4.5 : 3} stroke="var(--color-success)" class="plot-dot" />
              <circle cx={point.x} cy={point.expense} r={current ? 4.5 : 3} stroke="var(--color-accent-signal)" class="plot-dot" />
            {/if}
          {/if}
        {/each}
      {/key}
      {#each points as point (point.index)}
        {const current = $derived(point.index === period)}
        {#if !daily || point.index === 1 || point.index % 5 === 0}
          <text x={point.x} y={height - 6} text-anchor="middle" class={{ current }}>{point.index}</text>
        {/if}
        <rect
          x={point.bandX} y="0" width={interval} {height} fill="transparent"
          class="cursor-pointer"
          role="button" tabindex="0"
          aria-label={balance ? `${point.index} 月结余 ${formatCNY(point.item.balanceCny)}`
            : `${daily ? "截至" : ""}${point.index} ${daily ? "日" : "月"}，收入 ${formatCNY(point.item.incomeCny)}，支出 ${formatCNY(point.item.expenseCny)}，结余 ${formatCNY(point.item.balanceCny)}`}
          onpointerenter={(event) => {
            if (event.pointerType === "mouse") period = point.index;
          }}
          onpointerdown={(event) => {
            previewTouch = event.pointerType === "touch" && period !== point.index;
          }}
          onfocus={() => (period = point.index)}
          onclick={() => {
            period = point.index;
            if (!previewTouch) onSelect(point.index);
            previewTouch = false;
          }}
          onkeydown={(event) => {
            if (event.key === "Enter" || event.key === " ") {
              event.preventDefault();
              onSelect(point.index);
            }
          }}
        />
      {/each}
    </svg>
  </div>
</div>

<style>
  text {
    font-family: var(--font-outlier);
    font-size: var(--text-xs);
    fill: var(--color-muted);
  }
  text.current { font-weight: 600; fill: var(--color-ink); }
  circle { stroke-width: 2; fill: var(--color-sheet); }
  .plot-dot {
    transition: r var(--dur-micro) var(--ease-expo-out), opacity var(--dur-micro) ease;
  }
  .trend-line {
    stroke-dasharray: 1;
    animation: almanac-stroke-draw 520ms var(--ease-expo-out) var(--line-delay, 0ms) both;
  }
  .balance-bar {
    transform-box: fill-box;
    transition: opacity var(--dur-micro) ease;
    animation: almanac-bar-rise 360ms var(--ease-expo-out) calc(var(--bar-index, 0) * 18ms) both;
  }
  .balance-bar.surplus {
    transform-origin: 50% 100%;
  }
  .balance-bar.deficit {
    transform-origin: 50% 0%;
  }
  rect { -webkit-tap-highlight-color: transparent; }
  rect:focus-visible {
    outline: 2px solid var(--color-focus);
    outline-offset: -2px;
  }
  @media (prefers-reduced-motion: reduce) {
    .trend-line,
    .balance-bar {
      animation: none;
      stroke-dasharray: none;
    }
    .plot-dot,
    .balance-bar {
      transition: none;
    }
  }
</style>
