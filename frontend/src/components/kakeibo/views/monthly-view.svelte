<script lang="ts">
  import { untrack } from "svelte";
  import ErrorPanel from "@/components/error-panel.svelte";
  import CategoryBreakdown from "@/components/kakeibo/charts/category-breakdown.svelte";
  import LedgerTotals from "@/components/kakeibo/ledger-totals.svelte";
  import PeriodPicker from "@/components/kakeibo/period-picker.svelte";
  import { fetchMonthlyAnalytics } from "@/lib/api";
  import { ledgerToday } from "@/lib/format";
  import { getCachedMonthly, setCachedMonthly } from "@/lib/view-cache";
  import type {
    CategoryAggregate,
    Direction,
    MonthlyAnalytics,
    TransactionDrilldown
  } from "@/lib/types";

  const now = ledgerToday();
  const CURRENT_YEAR = now.year;
  const CURRENT_MONTH = now.month;

  let {
    selectedYear = $bindable(CURRENT_YEAR),
    selectedMonth = $bindable(CURRENT_MONTH),
    availableYears = [],
    refreshSignal = 0,
    onDrilldownTransactions
  }: {
    selectedYear?: number;
    selectedMonth?: number;
    availableYears?: number[];
    refreshSignal?: number;
    onDrilldownTransactions: (filter: TransactionDrilldown) => void;
  } = $props();

  const initialData = untrack(() => getCachedMonthly(selectedYear, selectedMonth));

  let loading = $state(!initialData);
  let error = $state<string | null>(null);
  let data = $state<MonthlyAnalytics | null>(initialData);
  let requestSeq = 0;

  async function loadData(year: number, month: number) {
    const seq = ++requestSeq;
    const cached = getCachedMonthly(year, month);
    if (cached) {
      data = cached;
      loading = false;
    } else {
      data = null;
      loading = true;
    }
    error = null;
    try {
      const next = await fetchMonthlyAnalytics(year, month);
      if (seq !== requestSeq) return;
      setCachedMonthly(year, month, next);
      data = next;
    } catch (err) {
      if (seq !== requestSeq) return;
      error = err instanceof Error ? err.message : "加载月度看板失败";
    } finally {
      if (seq === requestSeq) {
        loading = false;
      }
    }
  }

  $effect(() => {
    const y = selectedYear;
    const m = selectedMonth;
    const _sig = refreshSignal;
    void _sig;
    void loadData(y, m);
  });

  function drillToCategory(direction: Direction, cat?: CategoryAggregate) {
    onDrilldownTransactions({
      year: selectedYear,
      month: selectedMonth,
      direction,
      categoryId: cat?.categoryId
    });
  }
</script>

<section class="space-y-4 sm:space-y-6">
  <div class="almanac-sheet">
    <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6 sm:py-5">
      <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <h1 class="text-xl sm:text-2xl">{selectedYear} 年 {String(selectedMonth).padStart(2, "0")} 月</h1>
        {#if data}
          <span class="text-sm text-muted-foreground">
            <span class="num text-foreground">{data.transactionCount}</span> 笔流水
          </span>
        {/if}
      </div>
      <PeriodPicker bind:year={selectedYear} bind:month={selectedMonth} {availableYears} />
    </div>

    {#if loading && !data}
      <div role="status" aria-label="正在汇总月度账单" class="grid gap-3 p-4 sm:grid-cols-3 sm:gap-6 sm:p-6">
        {#each [1, 2, 3] as col (col)}
          <div class="almanac-skeleton h-11 sm:h-20"></div>
        {/each}
      </div>
    {:else if error}
      <ErrorPanel embedded {error} title="加载月度看板失败" reset={() => loadData(selectedYear, selectedMonth)} />
    {:else if data}
      <LedgerTotals {data} onSelect={drillToCategory} />
    {/if}
  </div>

  {#if loading && !data}
    <div class="almanac-sheet h-64 p-5"><div class="almanac-skeleton h-full"></div></div>
  {:else if data && !error && !data.transactionCount}
    <div class="almanac-sheet space-y-2 px-4 py-6 sm:px-6">
      <h2 class="text-base">{selectedMonth} 月暂无流水</h2>
      <p class="text-sm text-muted-foreground">可切换月份查看其他账单，或用「记一笔」记录当月收支。</p>
    </div>
  {:else if data && !error}
    <div class="grid items-start gap-4 sm:gap-6 lg:grid-cols-2">
      <CategoryBreakdown
        direction="expense"
        items={data.expenseCategories}
        total={data.expenseCny}
        monthly
        onSelect={(cat) => drillToCategory("expense", cat)}
      />
      <CategoryBreakdown
        direction="income"
        items={data.incomeCategories}
        total={data.incomeCny}
        monthly
        onSelect={(cat) => drillToCategory("income", cat)}
      />
    </div>
  {/if}
</section>
