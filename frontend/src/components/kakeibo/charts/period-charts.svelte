<script lang="ts">
  import { ChevronRight } from "@lucide/svelte";
  import { cumulativeDays, isFutureLedgerMonth } from "@/lib/analytics";
  import { formatCNY, isNegativeDecimal, ledgerToday, maxCNYLength } from "@/lib/format";
  import type { MonthlyAnalytics, YearlyAnalytics } from "@/lib/types";
  import TrendPlot from "./trend-plot.svelte";
  import ActivityCalendar from "./activity-calendar.svelte";

  let { data, onSelect }: {
    data: YearlyAnalytics | MonthlyAnalytics;
    onSelect: (period: number) => void;
  } = $props();

  const today = ledgerToday();
  const daily = $derived("days" in data);
  const series = $derived("days" in data ? cumulativeDays(data.days) : data.months);
  const latest = $derived(Math.max(1, series.findLastIndex((row) => row.count > 0) + 1));
  // Keep future dates on the axis without drawing an artificial downturn.
  const through = $derived.by(() => {
    if (data.year === today.year) {
      if ("months" in data) return Math.max(today.month, latest);
      if (data.month === today.month) return Math.max(today.day, latest);
      if (data.month > today.month) return latest;
    }
    return data.year > today.year ? latest : series.length;
  });
  let period = $derived(Math.min(series.length, latest));
  const active = $derived(series[period - 1]);
  const futurePeriod = $derived(!daily && isFutureLedgerMonth(data.year, period, today));
  const deficits = $derived(series.filter((row) => isNegativeDecimal(row.balanceCny)).length);
</script>

<div class="grid gap-4 sm:gap-5 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
  <section class="almanac-sheet flex min-w-0 flex-col">
    <div class="chart-heading">
      <h2 class="text-base">{daily ? "月内累计收支" : "月度收支趋势"}</h2>
      <div class="flex items-center gap-4 text-sm text-muted-foreground">
        <span class="inline-flex items-center gap-1.5">
          <span class="h-0.5 w-4 bg-success" aria-hidden="true"></span>收入
        </span>
        <span class="inline-flex items-center gap-1.5">
          <span class="h-0.5 w-4 bg-primary-signal" aria-hidden="true"></span>支出
        </span>
      </div>
    </div>
    <TrendPlot {series} {daily} {through} bind:period {onSelect} />
    <div class="chart-caption">
      <button
        type="button"
        disabled={futurePeriod}
        class="focus-ring-inset inline-flex min-h-9 items-center gap-1 font-display font-semibold hover:text-primary-signal disabled:cursor-default disabled:opacity-60 disabled:hover:text-current pointer-coarse:min-h-11"
        onclick={() => onSelect(period)}
      >
        {daily ? `${period} 日流水` : `${period} 月账单`}
        <span class="num ml-1 text-xs font-normal text-muted-foreground">{active.count} 笔</span>
        {#if !futurePeriod}
          <ChevronRight class="size-3.5" aria-hidden="true" />
        {/if}
      </button>
      <div class="chart-values text-muted-foreground" data-long={maxCNYLength(active.incomeCny, active.expenseCny) > 14}>
        <span>{daily ? "累计收入" : "收入"} <span class="num font-medium text-success-muted">{formatCNY(active.incomeCny)}</span></span>
        <span>{daily ? "累计支出" : "支出"} <span class="num font-medium text-primary-signal">{formatCNY(active.expenseCny)}</span></span>
      </div>
    </div>
  </section>

  {#if "months" in data}
    <section class="almanac-sheet flex min-w-0 flex-col">
      <div class="chart-heading">
        <h2 class="text-base">月度结余</h2>
        <div class="flex items-center gap-4 text-sm text-muted-foreground">
          <span class="inline-flex items-center gap-1.5"><span class="size-2.5 bg-info" aria-hidden="true"></span>结余</span>
          <span class="inline-flex items-center gap-1.5"><span class="size-2.5 bg-destructive" aria-hidden="true"></span>超支</span>
        </div>
      </div>
      <TrendPlot {series} {through} balance bind:period {onSelect} />
      <div class="chart-caption">
        <button
          type="button"
          disabled={futurePeriod}
          class="focus-ring-inset inline-flex min-h-9 items-center gap-1 font-display font-semibold hover:text-primary-signal disabled:cursor-default disabled:opacity-60 disabled:hover:text-current pointer-coarse:min-h-11"
          onclick={() => onSelect(period)}
        >
          <span>{period} 月结余</span>
          <span class="num ml-1 font-medium {isNegativeDecimal(active.balanceCny) ? 'text-destructive-muted' : 'text-foreground'}">
            {formatCNY(active.balanceCny)}
          </span>
          {#if !futurePeriod}
            <ChevronRight class="size-3.5" aria-hidden="true" />
          {/if}
        </button>
        <span class="text-muted-foreground">超支 <span class="num">{deficits}</span> 个月</span>
      </div>
    </section>
  {:else}
    <ActivityCalendar {data} bind:period {onSelect} />
  {/if}
</div>

<style>
  .chart-heading, .chart-caption {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-xs);
    min-height: 3.25rem;
    padding: var(--space-2xs) var(--space-lg);
    font-size: var(--text-sm);
    overflow-wrap: anywhere;
  }
  .chart-heading { border-bottom: 1px solid var(--color-rule); }
  .chart-values {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2xs) var(--space-md);
  }
  .chart-values > span { display: flex; flex-wrap: wrap; column-gap: var(--space-2xs); }
  .chart-caption {
    container-type: inline-size;
    border-top: 1px solid var(--color-rule);
    background-color: color-mix(in oklab, var(--surface-subtle) 32%, transparent);
  }
  @container (width < 28rem) {
    .chart-values {
      display: grid;
      width: 100%;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: var(--space-xs);
    }
    .chart-values > span:last-child { justify-content: end; }
  }
  @container (width < 21rem) {
    .chart-values > span { flex-direction: column; font-size: var(--text-xs); }
    .chart-values > span:last-child { text-align: right; }
    .chart-values .num { font-size: var(--text-sm); }
  }
  @container (width < 22rem) {
    .chart-values[data-long="true"] { grid-template-columns: 1fr; gap: var(--space-2xs); }
    .chart-values[data-long="true"] > span {
      flex-direction: row;
      align-items: baseline;
      justify-content: space-between;
    }
  }
  @media (width < 40rem) {
    .chart-heading, .chart-caption {
      padding-inline: var(--space-md);
      min-height: 3rem;
      row-gap: 0;
    }
    .chart-caption {
      row-gap: var(--space-3xs);
      padding-block: var(--space-xs);
    }
  }
</style>
