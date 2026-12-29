<script lang="ts">
  import { untrack } from "svelte";
  import { ChevronDown } from "@lucide/svelte";
  import ErrorPanel from "@/components/error-panel.svelte";
  import CategoryBreakdown from "@/components/kakeibo/charts/category-breakdown.svelte";
  import MonthlyTrendChart from "@/components/kakeibo/charts/monthly-trend-chart.svelte";
  import MonthlySummary from "@/components/kakeibo/monthly-summary.svelte";
  import LedgerTotals from "@/components/kakeibo/ledger-totals.svelte";
  import PeriodPicker from "@/components/kakeibo/period-picker.svelte";
  import { fetchYearlyAnalytics } from "@/lib/api";
  import { ledgerToday } from "@/lib/format";
  import { getCachedYearly, setCachedYearly } from "@/lib/view-cache";
  import type {
    CategoryAggregate,
    Direction,
    TransactionDrilldown,
    YearlyAnalytics
  } from "@/lib/types";

  let {
    selectedYear = $bindable(ledgerToday().year),
    refreshSignal = 0,
    onDrilldownTransactions,
    onSelectMonth
  }: {
    selectedYear?: number;
    refreshSignal?: number;
    onDrilldownTransactions: (filter: TransactionDrilldown) => void;
    onSelectMonth: (year: number, month: number) => void;
  } = $props();

  const initialData = untrack(() => getCachedYearly(selectedYear));

  let loading = $state(!initialData);
  let error = $state<string | null>(null);
  let data = $state<YearlyAnalytics | null>(initialData);
  let requestSeq = 0;

  async function loadData(year: number) {
    const seq = ++requestSeq;
    const cached = getCachedYearly(year);
    if (cached) {
      data = cached;
      loading = false;
    } else {
      data = null;
      loading = true;
    }
    error = null;
    try {
      const next = await fetchYearlyAnalytics(year);
      if (seq !== requestSeq) return;
      setCachedYearly(year, next);
      data = next;
    } catch (err) {
      if (seq !== requestSeq) return;
      error = err instanceof Error ? err.message : "加载年度看板失败";
    } finally {
      if (seq === requestSeq) {
        loading = false;
      }
    }
  }

  $effect(() => {
    const year = selectedYear;
    const _sig = refreshSignal;
    void _sig;
    void loadData(year);
  });

  function drillToCategory(direction: Direction, cat?: CategoryAggregate) {
    onDrilldownTransactions({
      year: selectedYear,
      direction,
      categoryId: cat?.categoryId
    });
  }
</script>

<section class="space-y-4 sm:space-y-6">
  <div class="almanac-sheet">
    <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6 sm:py-5">
      <div class="min-w-0 space-y-2">
        <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <h1 class="text-xl sm:text-2xl">{selectedYear} 年度记账本</h1>
          {#if data}
            <span class="text-sm text-muted-foreground">
              <span class="num text-foreground">{data.transactionCount}</span> 笔流水
            </span>
          {/if}
        </div>
        {#if data}
          <dl class="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground">
            <div class="inline-flex items-baseline gap-1.5">
              <dt>记账起始</dt>
              <dd class="num text-foreground">{data.trackingStartDate || "—"}</dd>
            </div>
            <div class="inline-flex items-baseline gap-1.5">
              <dt>已记</dt>
              <dd class="num text-foreground">{data.trackedDays} 天</dd>
            </div>
          </dl>
        {:else if loading}
          <div class="almanac-skeleton h-5 w-56"></div>
        {/if}
      </div>
      <PeriodPicker bind:year={selectedYear} availableYears={data?.availableYears ?? []} />
    </div>

    {#if loading && !data}
      <div role="status" aria-label="正在汇总年度账单" class="grid gap-3 p-4 sm:grid-cols-3 sm:gap-6 sm:p-6">
        {#each [1, 2, 3] as col (col)}
          <div class="almanac-skeleton h-11 sm:h-20"></div>
        {/each}
      </div>
    {:else if error}
      <ErrorPanel embedded {error} title="加载年度看板失败" reset={() => loadData(selectedYear)} />
    {:else if data}
      <LedgerTotals {data} onSelect={drillToCategory} />
    {/if}
  </div>

  {#if loading && !data}
    <div class="almanac-sheet h-64 p-5"><div class="almanac-skeleton h-full"></div></div>
  {:else if data && !error}
    {#if data.transactionCount}
      <MonthlyTrendChart
        year={selectedYear}
        months={data.months}
        onSelectMonth={(month) => onSelectMonth(selectedYear, month)}
      />
      {@render breakdown(data)}
    {:else}
      <section class="almanac-sheet">
        <div class="space-y-2 px-4 py-6 sm:px-6">
          <h2 class="text-base">{selectedYear} 年暂无流水</h2>
          <p class="text-sm text-muted-foreground">
            {#if data.trackingStartDate}
              可切换到有记录的年份，或用「记一笔」补记这一年的收支。
            {:else}
              点击上方「记一笔」记录第一笔收支，之后可在这里查看每月趋势和分类占比。
            {/if}
          </p>
        </div>
      </section>
      <details class="group space-y-4 sm:space-y-6">
        <summary class="almanac-well focus-ring-inset flex cursor-pointer list-none items-center justify-between gap-2 px-4 py-3 text-sm font-medium sm:px-6 [&::-webkit-details-marker]:hidden">
          查看全年分类与月度汇总
          <ChevronDown class="size-4 group-open:rotate-180" aria-hidden="true" />
        </summary>
        {@render breakdown(data)}
      </details>
    {/if}
  {/if}
</section>

{#snippet breakdown(report: YearlyAnalytics)}
  <div class="grid items-start gap-4 sm:gap-6 lg:grid-cols-2">
    <CategoryBreakdown
      direction="expense"
      items={report.expenseCategories}
      total={report.expenseCny}
      onSelect={(cat) => drillToCategory("expense", cat)}
    />
    <CategoryBreakdown
      direction="income"
      items={report.incomeCategories}
      total={report.incomeCny}
      onSelect={(cat) => drillToCategory("income", cat)}
    />
  </div>
  <MonthlySummary data={report} onSelect={(month) => onSelectMonth(selectedYear, month)} />
{/snippet}
