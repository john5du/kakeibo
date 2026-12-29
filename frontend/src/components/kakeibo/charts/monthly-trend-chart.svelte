<script lang="ts">
  import { decimalToNumber, formatCNY, formatCompactCNYAxis, isNegativeDecimal } from "@/lib/format";
  import type { MonthAggregate } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    year,
    months,
    onSelectMonth
  }: {
    year: number;
    months: MonthAggregate[];
    onSelectMonth?: (month: number) => void;
  } = $props();

  let hoveredMonth = $state<number | null>(null);

  const VIEW_W = 680;
  const VIEW_H = 250;
  const PAD_L = 64;
  const PAD_R = 20;
  const PAD_T = 20;
  const PAD_B = 34;
  const PLOT_W = VIEW_W - PAD_L - PAD_R;
  const PLOT_H = VIEW_H - PAD_T - PAD_B;

  const normalizedMonths = $derived.by(() => {
    const map = new Map(months.map((m) => [m.month, m]));
    return Array.from({ length: 12 }, (_, i) => {
      const m = i + 1;
      return (
        map.get(m) ?? {
          month: m,
          incomeCny: "0.00",
          expenseCny: "0.00",
          balanceCny: "0.00",
          count: 0
        }
      );
    });
  });

  const maxValue = $derived.by(() => {
    let peak = 0;
    for (const m of normalizedMonths) {
      peak = Math.max(peak, decimalToNumber(m.incomeCny), decimalToNumber(m.expenseCny));
    }
    if (peak <= 0) return 1000;
    const magnitude = Math.pow(10, Math.floor(Math.log10(peak)));
    const scaled = peak / magnitude;
    const step = scaled <= 1.2 ? 1.2 : scaled <= 2 ? 2 : scaled <= 5 ? 5 : 10;
    return step * magnitude;
  });

  const yTicks = $derived([0, 0.25, 0.5, 0.75, 1].map((r) => maxValue * r));

  function xForIndex(idx: number): number {
    return PAD_L + (idx / 11) * PLOT_W;
  }

  function yForValue(val: number): number {
    const ratio = Math.min(1, Math.max(0, val / maxValue));
    return PAD_T + PLOT_H * (1 - ratio);
  }

  const points = $derived(
    normalizedMonths.map((item, idx) => ({
      item,
      x: xForIndex(idx),
      yIncome: yForValue(decimalToNumber(item.incomeCny)),
      yExpense: yForValue(decimalToNumber(item.expenseCny))
    }))
  );

  const incomeLinePath = $derived(
    points.map((p, idx) => `${idx === 0 ? "M" : "L"}${p.x.toFixed(1)},${p.yIncome.toFixed(1)}`).join(" ")
  );

  const expenseLinePath = $derived(
    points.map((p, idx) => `${idx === 0 ? "M" : "L"}${p.x.toFixed(1)},${p.yExpense.toFixed(1)}`).join(" ")
  );

  const activePoint = $derived(
    hoveredMonth !== null ? points.find((p) => p.item.month === hoveredMonth) ?? null : null
  );

  const hitBandWidth = PLOT_W / 11;

  function handleTouchStart(event: TouchEvent, month: number) {
    if (hoveredMonth !== month) {
      event.preventDefault();
      hoveredMonth = month;
    }
  }
</script>

<div class="almanac-sheet">
  <div class="almanac-rule-firm flex flex-wrap items-baseline justify-between gap-3 px-5 py-4 sm:px-6">
    <div>
      <h2 class="font-display text-base font-semibold text-foreground">{year} 年月度收支趋势</h2>
      <p class="mt-0.5 font-body text-sm text-muted-foreground">
        按月对照收入与支出走势（横轴为月份 1 至 12），选中月份可直达月度账本
      </p>
    </div>
    <div class="flex items-center gap-5 font-body text-sm text-muted-foreground">
      <span class="inline-flex items-center gap-1.5">
        <span class="h-0.5 w-4 bg-primary-signal" aria-hidden="true"></span>
        <span>支出</span>
      </span>
      <span class="inline-flex items-center gap-1.5">
        <span class="h-0.5 w-4 bg-success" aria-hidden="true"></span>
        <span>收入</span>
      </span>
    </div>
  </div>

  <!-- Integrated ruled readout strip (accessible on both mouse hover and touch tap) -->
  <div class="flex min-h-10 flex-wrap items-center justify-between gap-2 border-b border-border bg-surface-subtle/60 px-5 py-2 text-sm sm:px-6">
    {#if activePoint}
      <div class="flex flex-wrap items-baseline gap-3">
        <span class="font-display font-medium text-foreground">
          {year} 年 {activePoint.item.month} 月（<span class="num font-mono">{activePoint.item.count}</span> 笔）
        </span>
        <button
          type="button"
          onclick={() => onSelectMonth?.(activePoint.item.month)}
          class="focus-ring whitespace-nowrap font-display text-xs font-medium text-foreground underline decoration-primary-signal underline-offset-4 hover:decoration-2"
        >
          进入该月账单
        </button>
      </div>
      <div class="flex flex-wrap items-center gap-4">
        <span class="font-body text-muted-foreground">
          收入 <span class="num font-mono font-medium text-success-muted">{formatCNY(activePoint.item.incomeCny)}</span>
        </span>
        <span class="font-body text-muted-foreground">
          支出 <span class="num font-mono font-medium text-foreground">{formatCNY(activePoint.item.expenseCny)}</span>
        </span>
        <span class="font-body text-muted-foreground">
          结余
          <span
            class={cn(
              "num font-mono font-medium",
              isNegativeDecimal(activePoint.item.balanceCny) ? "text-destructive-muted" : "text-foreground"
            )}
          >
            {formatCNY(activePoint.item.balanceCny)}
          </span>
        </span>
      </div>
    {:else}
      <span class="font-body text-muted-foreground">悬停或点按任意月份节点读取精确收支，再点按进入月度账单</span>
    {/if}
  </div>

  <div class="w-full overflow-x-auto px-3 py-4 sm:px-6 sm:py-5">
    <svg
      viewBox={`0 0 ${VIEW_W} ${VIEW_H}`}
      class="h-auto min-w-[540px] w-full"
      role="img"
      aria-label={`${year} 年 1 至 12 月收支趋势折线图`}
      onmouseleave={() => (hoveredMonth = null)}
    >
      <!-- Solid 1px Almanac horizontal gridlines -->
      {#each yTicks as tick (tick)}
        <line
          x1={PAD_L}
          y1={yForValue(tick)}
          x2={VIEW_W - PAD_R}
          y2={yForValue(tick)}
          stroke={tick === 0 ? "var(--color-rule-2)" : "var(--color-rule)"}
          stroke-width={tick === 0 ? "1.5" : "1"}
        />
        <text
          x={PAD_L - 10}
          y={yForValue(tick) + 5}
          text-anchor="end"
          fill="var(--color-muted)"
          font-size="15"
          font-family="var(--font-outlier)"
        >
          {formatCompactCNYAxis(tick)}
        </text>
      {/each}

      <!-- Pure 2px Almanac series lines (zero translucent gradient fills) -->
      <path
        d={incomeLinePath}
        fill="none"
        stroke="var(--color-success)"
        stroke-width="2"
        stroke-linejoin="miter"
      />
      <path
        d={expenseLinePath}
        fill="none"
        stroke="var(--color-accent-signal)"
        stroke-width="2"
        stroke-linejoin="miter"
      />

      <!-- Active hairline cursor -->
      {#if activePoint}
        <line
          x1={activePoint.x}
          y1={PAD_T}
          x2={activePoint.x}
          y2={PAD_T + PLOT_H}
          stroke="var(--color-rule-2)"
          stroke-width="1"
        />
      {/if}

      <!-- Data markers, pure numeric X-axis labels, and hit bands -->
      {#each points as p (p.item.month)}
        <circle
          cx={p.x}
          cy={p.yIncome}
          r={hoveredMonth === p.item.month ? 4.5 : 2.5}
          fill="var(--color-sheet)"
          stroke="var(--color-success)"
          stroke-width={hoveredMonth === p.item.month ? 2 : 1.75}
        />
        <circle
          cx={p.x}
          cy={p.yExpense}
          r={hoveredMonth === p.item.month ? 4.5 : 2.5}
          fill="var(--color-sheet)"
          stroke="var(--color-accent-signal)"
          stroke-width={hoveredMonth === p.item.month ? 2 : 1.75}
        />
        <text
          x={p.x}
          y={VIEW_H - 8}
          text-anchor="middle"
          fill={hoveredMonth === p.item.month ? "var(--color-ink)" : "var(--color-muted)"}
          font-size="15"
          font-weight={hoveredMonth === p.item.month ? "600" : "400"}
          font-family="var(--font-outlier)"
        >
          {p.item.month}
        </text>

        <rect
          x={p.x - hitBandWidth / 2}
          y={PAD_T}
          width={hitBandWidth}
          height={PLOT_H + PAD_B}
          fill="transparent"
          class="cursor-pointer"
          role="button"
          tabindex="0"
          aria-label={`${year} 年 ${p.item.month} 月：收入 ${formatCNY(p.item.incomeCny)}，支出 ${formatCNY(p.item.expenseCny)}`}
          ontouchstart={(e) => handleTouchStart(e, p.item.month)}
          onmouseenter={() => (hoveredMonth = p.item.month)}
          onfocus={() => (hoveredMonth = p.item.month)}
          onblur={() => (hoveredMonth = null)}
          onclick={() => onSelectMonth?.(p.item.month)}
          onkeydown={(e) => {
            if (e.key === "Enter" || e.key === " ") {
              e.preventDefault();
              onSelectMonth?.(p.item.month);
            }
          }}
        />
      {/each}
    </svg>
  </div>
</div>
