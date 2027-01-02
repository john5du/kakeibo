<script lang="ts">
  import { getAbortSignal, type Snippet } from "svelte";
  import { BookOpen, ChevronDown } from "@lucide/svelte";
  import ErrorPanel from "@/components/error-panel.svelte";
  import CategoryBreakdown from "@/components/kakeibo/charts/category-breakdown.svelte";
  import PeriodCharts from "@/components/kakeibo/charts/period-charts.svelte";
  import MonthlySummary from "@/components/kakeibo/monthly-summary.svelte";
  import LedgerTotals from "@/components/kakeibo/ledger-totals.svelte";
  import PeriodPicker from "@/components/kakeibo/period-picker.svelte";
  import { fetchMonthlyAnalytics, fetchYearlyAnalytics } from "@/lib/api";
  import {
    getStoredExpenseBreakdownDimension,
    getStoredExpenseChartMode,
    isFutureLedgerMonth,
    ledgerDate,
    setStoredExpenseBreakdownDimension,
    setStoredExpenseChartMode,
    type ExpenseBreakdownDimension,
    type ExpenseChartMode
  } from "@/lib/analytics";
  import { ledgerToday } from "@/lib/format";
  import { getCachedMonthly, getCachedYearly, setCachedMonthly, setCachedYearly } from "@/lib/view-cache";
  import type { AccountAggregate, CategoryAggregate, Direction, MonthlyAnalytics, TransactionDrilldown, YearlyAnalytics } from "@/lib/types";

  let {
    ledgerTabs, monthly, year = $bindable(), month = $bindable(), availableYears,
    refreshSignal, onDrilldownTransactions, onSelectMonth
  }: {
    ledgerTabs: Snippet;
    monthly: boolean;
    year: number;
    month: number;
    availableYears: number[];
    refreshSignal: number;
    onDrilldownTransactions: (filter: TransactionDrilldown) => void;
    onSelectMonth: (month: number) => void;
  } = $props();

  let expenseDimension = $state<ExpenseBreakdownDimension>(getStoredExpenseBreakdownDimension());
  let expenseChartMode = $state<ExpenseChartMode>(getStoredExpenseChartMode());
  let data = $state<YearlyAnalytics | MonthlyAnalytics | null>(null);
  let error = $state<string | null>(null);
  let retry = $state(0);
  const period = $derived(monthly ? `${year} 年 ${month} 月` : `${year} 年`);

  $effect(() => {
    setStoredExpenseBreakdownDimension(expenseDimension);
  });

  $effect(() => {
    setStoredExpenseChartMode(expenseChartMode);
  });

  $effect(() => {
    const y = year;
    const m = monthly ? month : null;
    void refreshSignal;
    void retry;
    const signal = getAbortSignal();
    error = null;
    data = m === null ? getCachedYearly(y) : getCachedMonthly(y, m);
    const request = m === null
      ? fetchYearlyAnalytics(y, signal)
      : fetchMonthlyAnalytics(y, m, signal);
    request.then((report) => {
      if (signal.aborted) return;
      if ("months" in report) setCachedYearly(y, report);
      else setCachedMonthly(y, report.month, report);
      data = report;
    }).catch((err) => {
      if (signal.aborted) return;
      error = err instanceof Error ? err.message : "加载收支统计失败";
    });
  });

  function drillToCategory(direction: Direction, cat?: CategoryAggregate) {
    onDrilldownTransactions({ year, month: monthly ? month : undefined, direction, categoryId: cat?.categoryId });
  }

  function drillToAccount(acc: AccountAggregate) {
    if (acc.accountId !== null) {
      onDrilldownTransactions({ year, month: monthly ? month : undefined, direction: "expense", accountId: acc.accountId });
    } else if (acc.isTripSettlement) {
      onDrilldownTransactions({ year, month: monthly ? month : undefined, direction: "expense", sourceType: "trip_settlement" });
    } else {
      onDrilldownTransactions({ year, month: monthly ? month : undefined, direction: "expense" });
    }
  }

  function selectPeriod(index: number) {
    if (monthly) onDrilldownTransactions({ date: ledgerDate(year, month, index) });
    else if (!isFutureLedgerMonth(year, index, ledgerToday())) onSelectMonth(index);
  }
</script>

<section class="space-y-4 sm:space-y-5">
  <h1 class="sr-only">{period}收支分析</h1>
  <div class="flex flex-wrap items-center justify-between gap-2 sm:gap-3">
    {@render ledgerTabs()}
    {#if data}
      <div class="order-last flex w-full flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground min-[360px]:gap-x-4 lg:order-none lg:ml-auto lg:mr-3 lg:w-auto lg:text-sm">
        {#if "months" in data}
          <span>记账起始 <span class="num text-foreground">{data.trackingStartDate ?? "—"}</span></span>
          <span>已记 <span class="num text-foreground">{data.trackedDays}</span> 天</span>
        {:else}
          <span>本月记账 <span class="num text-foreground">{data.days.filter((day) => day.count > 0).length}</span> 天</span>
        {/if}
        <span class="ml-auto"><span class="num text-foreground">{data.transactionCount}</span> 笔流水</span>
      </div>
    {/if}
    {#if monthly}
      <PeriodPicker bind:year bind:month {availableYears} />
    {:else}
      <PeriodPicker bind:year availableYears={data && "availableYears" in data ? data.availableYears : availableYears} />
    {/if}
  </div>

  {#if error}
    <ErrorPanel {error} title="加载收支统计失败" reset={() => retry++} />
  {:else if !data}
    <div role="status" aria-label="正在汇总收支" class="almanac-sheet grid gap-3 p-4 sm:grid-cols-3 sm:p-6">
      {#each [1, 2, 3] as col (col)}
        <div class="almanac-skeleton h-11 sm:h-20"></div>
      {/each}
    </div>
    <div class="almanac-sheet h-64 p-5"><div class="almanac-skeleton h-full"></div></div>
  {:else}
    <div class="almanac-sheet almanac-enter" style:--stagger={0}>
      <LedgerTotals {data} onSelect={drillToCategory} />
    </div>
    {#if data.transactionCount}
      <div class="almanac-enter" style:--stagger={1}>
        <PeriodCharts {data} onSelect={selectPeriod} />
      </div>
      <div class="almanac-enter space-y-4 sm:space-y-5" style:--stagger={2}>
        {@render breakdown(data)}
      </div>
    {:else}
      <div class="almanac-sheet empty-state px-4 py-8 text-center sm:px-6 sm:py-12 md:space-y-2">
        <BookOpen class="mb-1 size-7 text-muted-foreground md:hidden" aria-hidden="true" />
        <h2 class="text-base">{period}暂无流水</h2>
        <p class="text-sm text-muted-foreground">
          <span class="max-md:block">切换{monthly ? "月份" : "年份"}查看其他账单，</span>或点<span class="md:hidden">右上角「＋」</span><span class="hidden md:inline">「记一笔」</span>记录收支。
        </p>
      </div>
      {#if !monthly}
        <details class="group space-y-4 sm:space-y-5">
          <summary class="almanac-well focus-ring-inset flex cursor-pointer list-none items-center justify-between gap-2 px-4 py-3 text-sm font-medium sm:px-6 [&::-webkit-details-marker]:hidden">
            查看全年分类与月度汇总
            <ChevronDown class="size-4 group-open:rotate-180" aria-hidden="true" />
          </summary>
          {@render breakdown(data)}
        </details>
      {/if}
    {/if}
  {/if}
</section>

{#snippet breakdown(report: YearlyAnalytics | MonthlyAnalytics)}
  <CategoryBreakdown
    categories={report.expenseCategories}
    accounts={report.expenseAccounts ?? []}
    total={report.expenseCny}
    {monthly}
    bind:dimension={expenseDimension}
    bind:chartMode={expenseChartMode}
    onSelectCategory={(cat) => drillToCategory("expense", cat)}
    onSelectAccount={drillToAccount}
  />
  {#if "months" in report}
    <MonthlySummary data={report} onSelect={onSelectMonth} />
  {/if}
{/snippet}
