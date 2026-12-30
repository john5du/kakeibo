<script lang="ts">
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
  const scale = $derived.by(() => {
    const values = series.flatMap((row) => balance
      ? [decimalToNumber(row.balanceCny)]
      : [decimalToNumber(row.incomeCny), decimalToNumber(row.expenseCny)]);
    const min = Math.min(0, ...values);
    const max = Math.max(0, ...values);
    const range = Math.max(max - min, 0.04);
    const unit = 10 ** Math.floor(Math.log10(range / 4));
    const step = Math.ceil(range / (4 * unit)) * unit;
    const start = Math.floor(min / step);
    const end = max === min ? 4 : Math.ceil(max / step);
    return { start, step, count: end - start };
  });
  function y(value: number) {
    return bottom - (value / scale.step - scale.start) / scale.count * (bottom - top);
  }
  const ticks = $derived(Array.from({ length: scale.count + 1 }, (_, i) => {
    const value = (scale.start + i) * scale.step;
    return { y: y(value), label: formatCompactCNYAxis(value), zero: value === 0 };
  }));
  const left = $derived(10 + Math.max(...ticks.map((tick) => tick.label.length)) * 8);
  const interval = $derived(Math.max(1, (width - left - 6) / series.length));
  const points = $derived(series.map((item, i) => ({
    item, index: i + 1, x: left + interval * (i + 0.5),
    income: y(decimalToNumber(item.incomeCny)),
    expense: y(decimalToNumber(item.expenseCny)),
    balance: y(decimalToNumber(item.balanceCny))
  })));
  const zero = $derived(y(0));
  const title = $derived(balance ? "月度结余柱状图" : daily ? "每日累计收支折线图" : "月度收支趋势折线图");
</script>

<div class="flex flex-1 flex-col px-2 py-3 sm:px-4">
  <div class="h-44 flex-auto sm:h-60" bind:clientWidth={width} bind:clientHeight={height}>
    <svg viewBox={`0 0 ${width} ${height}`} class="size-full" role="group" aria-label={title}>
      {#each ticks as tick (tick.label)}
        <line x1={left} x2={width} y1={tick.y} y2={tick.y}
          stroke={tick.zero ? "var(--color-rule-2)" : "var(--color-rule)"} stroke-dasharray={tick.zero ? undefined : "3 3"} />
        <text x={left - 8} y={tick.y + 4} text-anchor="end">{tick.label}</text>
      {/each}
      {#if !balance}
        {#each ["income", "expense"] as key (key)}
          <polyline fill="none" stroke={key === "income" ? "var(--color-success)" : "var(--color-accent-signal)"}
            stroke-width="2.5" stroke-linejoin="round"
            points={points.slice(0, through).map((p) => `${p.x},${key === "income" ? p.income : p.expense}`).join(" ")} />
        {/each}
      {/if}
      {#each points as point (point.index)}
        {const current = $derived(point.index === period)}
        {#if balance}
          <rect x={point.x - interval * 0.31} y={Math.min(point.balance, zero)}
            width={interval * 0.62} height={Math.abs(zero - point.balance)}
            fill={point.balance > zero ? "var(--color-error)" : "var(--color-info)"}
            opacity={current ? 1 : 0.72} />
        {:else if point.index <= through}
          {#if current}
            <line x1={point.x} y1={top} x2={point.x} y2={bottom} stroke="var(--color-input-edge)" stroke-dasharray="3 3" />
          {/if}
          {#if !daily || current}
            <circle cx={point.x} cy={point.income} r={current ? 4.5 : 3} stroke="var(--color-success)" />
            <circle cx={point.x} cy={point.expense} r={current ? 4.5 : 3} stroke="var(--color-accent-signal)" />
          {/if}
        {/if}
        {#if !daily || point.index === 1 || point.index % 5 === 0}
          <text x={point.x} y={height - 6} text-anchor="middle" class={{ current }}>{point.index}</text>
        {/if}
        <rect
          x={point.x - interval / 2} y="0" width={interval} {height} fill="transparent"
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
  rect { -webkit-tap-highlight-color: transparent; }
  rect:focus-visible {
    outline: 2px solid var(--color-focus);
    outline-offset: -2px;
  }
</style>
