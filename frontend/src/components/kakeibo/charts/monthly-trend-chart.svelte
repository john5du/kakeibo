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

  const VIEW_W = 760;
  const VIEW_H = 260;
  const PAD_L = 58;
  const PAD_R = 20;
  const PAD_T = 22;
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
    // Nice rounded ceiling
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

  const incomeAreaPath = $derived(
    `${incomeLinePath} L${xForIndex(11).toFixed(1)},${(PAD_T + PLOT_H).toFixed(1)} L${xForIndex(0).toFixed(1)},${(PAD_T + PLOT_H).toFixed(1)} Z`
  );

  const expenseAreaPath = $derived(
    `${expenseLinePath} L${xForIndex(11).toFixed(1)},${(PAD_T + PLOT_H).toFixed(1)} L${xForIndex(0).toFixed(1)},${(PAD_T + PLOT_H).toFixed(1)} Z`
  );

  const activePoint = $derived(
    hoveredMonth !== null ? points.find((p) => p.item.month === hoveredMonth) ?? null : null
  );

  const hitBandWidth = PLOT_W / 11;
</script>

<div class="surface-panel p-5">
  <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
    <div>
      <h3 class="text-sm font-semibold text-foreground">{year} 年月度收支趋势</h3>
      <p class="mt-0.5 text-xs text-muted-foreground">悬停查看各月精确收支，点击月份直达月度看板</p>
    </div>
    <div class="flex items-center gap-4 text-xs text-muted-foreground">
      <span class="inline-flex items-center gap-1.5">
        <span class="h-2.5 w-2.5 rounded-full bg-success" aria-hidden="true"></span>
        <span>收入</span>
      </span>
      <span class="inline-flex items-center gap-1.5">
        <span class="h-2.5 w-2.5 rounded-full bg-destructive" aria-hidden="true"></span>
        <span>支出</span>
      </span>
    </div>
  </div>

  <!-- Live readout strip (always accessible on mobile & desktop without overflow) -->
  <div class="mb-3 flex min-h-8 flex-wrap items-center justify-between gap-2 rounded-lg border border-border bg-surface-subtle/60 px-3 py-1.5 text-xs">
    {#if activePoint}
      <span class="font-medium text-foreground">
        {year} 年 {activePoint.item.month} 月（{activePoint.item.count} 笔）
      </span>
      <div class="flex flex-wrap items-center gap-3 sm:gap-4">
        <span class="num font-mono text-success-muted">
          收入 {formatCNY(activePoint.item.incomeCny)}
        </span>
        <span class="num font-mono text-destructive-muted">
          支出 {formatCNY(activePoint.item.expenseCny)}
        </span>
        <span
          class={cn(
            "num font-mono font-medium",
            isNegativeDecimal(activePoint.item.balanceCny) ? "text-destructive-muted" : "text-foreground"
          )}
        >
          结余 {formatCNY(activePoint.item.balanceCny)}
        </span>
      </div>
    {:else}
      <span class="text-muted-foreground">将指针移至任意月份节点，或点击直接进入月度账单</span>
    {/if}
  </div>

  <div class="w-full overflow-x-auto">
    <svg
      viewBox={`0 0 ${VIEW_W} ${VIEW_H}`}
      class="h-auto min-w-[540px] w-full"
      role="img"
      aria-label={`${year} 年 1 至 12 月收支趋势折线图`}
      onmouseleave={() => (hoveredMonth = null)}
    >
      <defs>
        <linearGradient id="kakeibo-income-fill" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="var(--success)" stop-opacity="0.16" />
          <stop offset="100%" stop-color="var(--success)" stop-opacity="0" />
        </linearGradient>
        <linearGradient id="kakeibo-expense-fill" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="var(--destructive)" stop-opacity="0.16" />
          <stop offset="100%" stop-color="var(--destructive)" stop-opacity="0" />
        </linearGradient>
      </defs>

      <!-- Horizontal grid & Y-axis labels -->
      {#each yTicks as tick (tick)}
        <line
          x1={PAD_L}
          y1={yForValue(tick)}
          x2={VIEW_W - PAD_R}
          y2={yForValue(tick)}
          stroke="var(--border)"
          stroke-dasharray={tick === 0 ? undefined : "3 3"}
          stroke-width="1"
        />
        <text
          x={PAD_L - 8}
          y={yForValue(tick) + 4}
          text-anchor="end"
          fill="var(--muted-foreground)"
          font-size="11"
          font-family="var(--font-mono)"
        >
          {formatCompactCNYAxis(tick)}
        </text>
      {/each}

      <!-- Area fills -->
      <path d={incomeAreaPath} fill="url(#kakeibo-income-fill)" />
      <path d={expenseAreaPath} fill="url(#kakeibo-expense-fill)" />

      <!-- Trend lines -->
      <path
        d={incomeLinePath}
        fill="none"
        stroke="var(--success)"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
      <path
        d={expenseLinePath}
        fill="none"
        stroke="var(--destructive)"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
      />

      <!-- Active guide line -->
      {#if activePoint}
        <line
          x1={activePoint.x}
          y1={PAD_T}
          x2={activePoint.x}
          y2={PAD_T + PLOT_H}
          stroke="var(--muted-foreground)"
          stroke-dasharray="3 3"
          stroke-width="1"
          opacity="0.6"
        />
      {/if}

      <!-- Data dots & X-axis labels & interactive hit bands -->
      {#each points as p (p.item.month)}
        <circle
          cx={p.x}
          cy={p.yIncome}
          r={hoveredMonth === p.item.month ? 5 : 3}
          fill="var(--card)"
          stroke="var(--success)"
          stroke-width={hoveredMonth === p.item.month ? 2.5 : 2}
        />
        <circle
          cx={p.x}
          cy={p.yExpense}
          r={hoveredMonth === p.item.month ? 5 : 3}
          fill="var(--card)"
          stroke="var(--destructive)"
          stroke-width={hoveredMonth === p.item.month ? 2.5 : 2}
        />
        <text
          x={p.x}
          y={VIEW_H - 10}
          text-anchor="middle"
          fill={hoveredMonth === p.item.month ? "var(--foreground)" : "var(--muted-foreground)"}
          font-size="11"
          font-weight={hoveredMonth === p.item.month ? "600" : "400"}
          font-family="var(--font-mono)"
        >
          {p.item.month}月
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
