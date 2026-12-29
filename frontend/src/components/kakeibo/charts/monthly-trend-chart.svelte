<script lang="ts">
  import { ChevronRight } from "@lucide/svelte";
  import { decimalToNumber, formatCNY, formatCompactCNYAxis, isNegativeDecimal } from "@/lib/format";
  import type { MonthAggregate } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let { year, months, onSelectMonth }: {
    year: number;
    months: MonthAggregate[];
    onSelectMonth: (month: number) => void;
  } = $props();

  let width = $state(680);
  let height = $state(256);
  let selectedMonth = $state<number | null>(null);
  let previewTouch = false;

  const series = $derived.by(() => {
    const map = new Map(months.map((m) => [m.month, m]));
    return Array.from({ length: 12 }, (_, i) => map.get(i + 1) ?? {
      month: i + 1, incomeCny: "0", expenseCny: "0", balanceCny: "0", count: 0
    });
  });
  const latest = $derived(series.findLast((m) => m.count > 0));
  const active = $derived(selectedMonth ? series[selectedMonth - 1] : latest);

  // Keep all twelve months in view. Compute geometry in CSS pixels so the
  // labels, strokes and hit areas are independent of the chart's aspect ratio.
  const top = 14;
  const bottom = $derived(height - 30);
  const ceiling = $derived.by(() => {
    const peak = Math.max(0.04, ...series.flatMap((m) => [
      decimalToNumber(m.incomeCny), decimalToNumber(m.expenseCny)
    ]));
    const step = 10 ** Math.floor(Math.log10(peak / 4));
    return Math.ceil(peak / (4 * step)) * step * 4;
  });
  const ticks = $derived([0, 1, 2, 3, 4].map((i) => ({
    y: bottom - (bottom - top) * i / 4,
    label: formatCompactCNYAxis(ceiling * i / 4)
  })));
  const left = $derived(12 + Math.max(...ticks.map((tick) => tick.label.length)) * 8);
  const interval = $derived(Math.max(1, (width - left) / 12));
  const points = $derived(series.map((item, i) => ({
    item, x: left + interval * (i + 0.5),
    income: bottom - decimalToNumber(item.incomeCny) / ceiling * (bottom - top),
    expense: bottom - decimalToNumber(item.expenseCny) / ceiling * (bottom - top)
  })));
</script>

<section class="almanac-sheet">
  <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-2 px-4 py-3 sm:px-6 sm:py-3.5">
    <h2 class="text-base">月度收支趋势</h2>
    <div class="flex items-center gap-4 text-sm text-muted-foreground">
      <span class="inline-flex items-center gap-1.5">
        <span class="h-0.5 w-4 bg-success" aria-hidden="true"></span>收入
      </span>
      <span class="inline-flex items-center gap-1.5">
        <span class="h-0.5 w-4 bg-primary-signal" aria-hidden="true"></span>支出
      </span>
    </div>
  </div>

  {#if active}
    <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 border-b border-border bg-surface-subtle/50 px-4 pb-3 text-sm sm:px-6 sm:py-1">
      <button
        type="button"
        class="focus-ring-inset inline-flex min-h-9 w-full pointer-coarse:min-h-11 items-center gap-2 font-display hover:text-primary-signal sm:w-auto"
        onclick={() => onSelectMonth(active.month)}
      >
        <span class="font-semibold">{active.month} 月</span>
        <span class="num text-xs text-muted-foreground">{active.count} 笔</span>
        <span class="ml-auto text-xs sm:ml-2">查看月账单</span>
        <ChevronRight class="size-3.5" aria-hidden="true" />
      </button>
      <div class="readout flex w-full flex-wrap justify-between gap-x-2 gap-y-1 sm:w-auto sm:gap-x-5">
        <span class="text-muted-foreground">
          收入 <span class="num font-medium text-success-muted">{formatCNY(active.incomeCny)}</span>
        </span>
        <span class="text-muted-foreground">
          支出 <span class="num font-medium text-foreground">{formatCNY(active.expenseCny)}</span>
        </span>
        <span class="text-muted-foreground">
          结余
          <span class={cn("num font-medium", isNegativeDecimal(active.balanceCny) ? "text-destructive-muted" : "text-foreground")}>
            {formatCNY(active.balanceCny)}
          </span>
        </span>
      </div>
    </div>
    <div class="px-2 py-2 sm:px-5 sm:py-4">
      <div class="h-[clamp(9.5rem,20svh,11.75rem)] sm:h-64" bind:clientWidth={width} bind:clientHeight={height}>
        <svg
          viewBox={`0 0 ${width} ${height}`}
          class="size-full"
          role="group"
          aria-label={`${year} 年 1 至 12 月收支趋势折线图`}
        >
          {#each ticks as tick, index (index)}
            <line x1={left} x2={width} y1={tick.y} y2={tick.y} stroke={index ? "var(--color-rule)" : "var(--color-rule-2)"} />
            <text x={left - 8} y={tick.y + 4} text-anchor="end" fill="var(--color-muted)">{tick.label}</text>
          {/each}
          {#each ["income", "expense"] as key (key)}
            <polyline
              fill="none"
              stroke={key === "income" ? "var(--color-success)" : "var(--color-accent-signal)"}
              stroke-width="2"
              stroke-linejoin="round"
              points={points.map((p) => `${p.x},${key === "income" ? p.income : p.expense}`).join(" ")}
            />
          {/each}
          {#each points as point (point.item.month)}
            {const selected = $derived(active.month === point.item.month)}
            {#if selected}
              <line x1={point.x} y1={top} x2={point.x} y2={bottom} stroke="var(--color-input-edge)" stroke-dasharray="3 3" />
            {/if}
            <circle cx={point.x} cy={point.income} r={selected ? 4 : 2.5} stroke="var(--color-success)" stroke-width="2" fill="var(--color-sheet)" />
            <circle cx={point.x} cy={point.expense} r={selected ? 4 : 2.5} stroke="var(--color-accent-signal)" stroke-width="2" fill="var(--color-sheet)" />
            <text x={point.x} y={height - 7} text-anchor="middle" fill={selected ? "var(--color-ink)" : "var(--color-muted)"} font-weight={selected ? 600 : 400}>
              {point.item.month}
            </text>
            <rect
              x={point.x - interval / 2}
              y="0"
              width={interval}
              {height}
              fill="transparent"
              role="button"
              tabindex="0"
              aria-label={`${year} 年 ${point.item.month} 月，收入 ${formatCNY(point.item.incomeCny)}，支出 ${formatCNY(point.item.expenseCny)}，结余 ${formatCNY(point.item.balanceCny)}`}
              onpointerenter={(event) => {
                if (event.pointerType === "mouse") selectedMonth = point.item.month;
              }}
              onpointerdown={(event) => {
                previewTouch = event.pointerType === "touch" && selectedMonth !== point.item.month;
              }}
              onfocus={() => (selectedMonth = point.item.month)}
              onclick={() => {
                selectedMonth = point.item.month;
                if (!previewTouch) onSelectMonth(point.item.month);
                previewTouch = false;
              }}
              onkeydown={(event) => {
                if (event.key === "Enter" || event.key === " ") {
                  event.preventDefault();
                  onSelectMonth(point.item.month);
                }
              }}
            />
          {/each}
        </svg>
      </div>
    </div>
  {:else}
    <p class="px-4 py-8 text-center text-sm text-muted-foreground">{year} 年暂无流水，记账后可查看收支趋势。</p>
  {/if}
</section>

<style>
  text {
    font-family: var(--font-outlier);
    font-size: 12px;
  }
  rect { -webkit-tap-highlight-color: transparent; }
  rect:focus-visible {
    outline: 2px solid var(--color-focus);
    outline-offset: -2px;
  }
  @media (width < 40rem) {
    .readout { font-size: var(--text-xs); }
    .readout .num { display: block; }
  }
</style>
