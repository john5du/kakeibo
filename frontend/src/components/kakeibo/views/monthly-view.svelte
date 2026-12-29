<script lang="ts">
  import { untrack } from "svelte";
  import { ChevronLeft, ChevronRight, RotateCcw } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import CategoryBarChart from "@/components/kakeibo/charts/category-bar-chart.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import { fetchMonthlyAnalytics } from "@/lib/api";
  import { decimalToNumber, formatCNY, isNegativeDecimal } from "@/lib/format";
  import { getCachedMonthly, setCachedMonthly } from "@/lib/view-cache";
  import type {
    CategoryAggregate,
    Direction,
    MonthlyAnalytics,
    TransactionDrilldown
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const now = new Date();
  const CURRENT_YEAR = now.getFullYear();
  const CURRENT_MONTH = now.getMonth() + 1;
  const MONTHS = Array.from({ length: 12 }, (_, idx) => idx + 1);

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

  const yearOptions = $derived.by(() => {
    const set = new Set<number>([selectedYear, CURRENT_YEAR, ...availableYears]);
    return [...set].sort((a, b) => b - a);
  });

  const isCurrentMonth = $derived(selectedYear === CURRENT_YEAR && selectedMonth === CURRENT_MONTH);
  const balanceNegative = $derived(data ? isNegativeDecimal(data.balanceCny) : false);

  const orderedExpenseCategories = $derived(
    [...(data?.expenseCategories ?? [])].sort((a, b) => a.sortOrder - b.sortOrder)
  );
  const orderedIncomeCategories = $derived(
    [...(data?.incomeCategories ?? [])].sort((a, b) => a.sortOrder - b.sortOrder)
  );

  const formattedMonth = $derived(String(selectedMonth).padStart(2, "0"));

  async function loadData(year: number, month: number) {
    const seq = ++requestSeq;
    const cached = getCachedMonthly(year, month);
    if (cached) {
      data = cached;
      loading = false;
    } else {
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

  function stepMonth(delta: number) {
    const totalMonths = selectedYear * 12 + (selectedMonth - 1) + delta;
    selectedYear = Math.floor(totalMonths / 12);
    selectedMonth = (totalMonths % 12) + 1;
  }

  function resetToCurrentMonth() {
    selectedYear = CURRENT_YEAR;
    selectedMonth = CURRENT_MONTH;
  }

  function drillToCategory(direction: Direction, cat?: CategoryAggregate) {
    onDrilldownTransactions({
      year: selectedYear,
      month: selectedMonth,
      direction,
      categoryId: cat?.categoryId
    });
  }
</script>

<section class="space-y-6">
  <!-- Printed Monthly Almanac Sheet -->
  <div class="almanac-sheet">
    <!-- Folio Header & Month Switcher -->
    <div class="almanac-rule-firm flex flex-col gap-4 px-5 py-5 sm:flex-row sm:items-end sm:justify-between sm:px-6">
      <div class="min-w-0 space-y-1.5">
        <div class="flex flex-wrap items-baseline gap-3">
          <h1 class="min-w-0 break-words font-display text-2xl font-semibold text-foreground">
            {selectedYear} 年 {formattedMonth} 月
          </h1>
          {#if data}
            <span class="font-body text-sm text-muted-foreground">
              共 <span class="num font-mono text-foreground">{data.transactionCount}</span> 笔流水
            </span>
          {/if}
        </div>
        <p class="font-body text-sm text-muted-foreground">
          按自然月统计收支分类占比，点击任意分类或总计栏下钻当月明细
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <div class="inline-flex items-center gap-1">
          <Button
            type="button"
            variant="secondary"
            size="icon-sm"
            aria-label="上一个月"
            title="上月"
            onclick={() => stepMonth(-1)}
          >
            <ChevronLeft class="size-4" aria-hidden="true" />
          </Button>

          <div class="w-28">
            <Select
              value={String(selectedYear)}
              onValueChange={(v) => {
                const parsed = Number(v);
                if (Number.isFinite(parsed) && parsed >= 1970) selectedYear = parsed;
              }}
              items={yearOptions.map((y) => ({ value: String(y), label: `${y} 年` }))}
            >
              <SelectTrigger size="sm" aria-label="选择年份">
                <span class="num font-mono">{selectedYear} 年</span>
              </SelectTrigger>
              <SelectContent>
                {#each yearOptions as y (y)}
                  <SelectItem value={String(y)} label={`${y} 年`}>
                    <span class="num font-mono">{y} 年</span>
                  </SelectItem>
                {/each}
              </SelectContent>
            </Select>
          </div>

          <div class="w-24">
            <Select
              value={String(selectedMonth)}
              onValueChange={(v) => {
                const parsed = Number(v);
                if (Number.isFinite(parsed) && parsed >= 1 && parsed <= 12) selectedMonth = parsed;
              }}
              items={MONTHS.map((m) => ({ value: String(m), label: `${m} 月` }))}
            >
              <SelectTrigger size="sm" aria-label="选择月份">
                <span class="num font-mono">{selectedMonth} 月</span>
              </SelectTrigger>
              <SelectContent>
                {#each MONTHS as m (m)}
                  <SelectItem value={String(m)} label={`${m} 月`}>
                    <span class="num font-mono">{m} 月</span>
                  </SelectItem>
                {/each}
              </SelectContent>
            </Select>
          </div>

          <Button
            type="button"
            variant="secondary"
            size="icon-sm"
            aria-label="下一个月"
            title="下月"
            onclick={() => stepMonth(1)}
          >
            <ChevronRight class="size-4" aria-hidden="true" />
          </Button>
        </div>

        {#if !isCurrentMonth}
          <Button type="button" variant="secondary" size="sm" onclick={resetToCurrentMonth}>
            <RotateCcw class="size-3.5" aria-hidden="true" />
            <span>本月</span>
          </Button>
        {/if}
      </div>
    </div>

    <!-- Ruled Monthly KPI Strip -->
    {#if loading && !data}
      <div role="status" aria-label="正在汇总月度账单" class="grid grid-cols-1 divide-y divide-border sm:grid-cols-3 sm:divide-x sm:divide-y-0">
        {#each [1, 2, 3] as col (col)}
          <div class="p-5 sm:px-6">
            <div class="almanac-skeleton h-5 w-20"></div>
            <div class="almanac-skeleton mt-2 h-8 w-36"></div>
            <div class="almanac-skeleton mt-1.5 h-5 w-28"></div>
          </div>
        {/each}
      </div>
    {:else if error}
      <div class="p-5 sm:p-6">
        <ErrorPanel {error} title="加载月度看板失败" reset={() => loadData(selectedYear, selectedMonth)} />
      </div>
    {:else if data}
      <div class="grid grid-cols-1 divide-y divide-border sm:grid-cols-3 sm:divide-x sm:divide-y-0">
        <button
          type="button"
          onclick={() => drillToCategory("income")}
          class="surface-transition focus-ring-inset block w-full whitespace-nowrap p-5 text-left hover:bg-surface-subtle/60 sm:px-6"
        >
          <span class="block font-body text-sm font-medium text-muted-foreground">当月收入</span>
          <span class="num mt-2 block font-mono text-2xl font-medium text-success-muted">
            {formatCNY(data.incomeCny)}
          </span>
          <span class="mt-1.5 block font-body text-sm text-muted-foreground">查看当月收入明细</span>
        </button>

        <button
          type="button"
          onclick={() => drillToCategory("expense")}
          class="surface-transition focus-ring-inset block w-full whitespace-nowrap p-5 text-left hover:bg-surface-subtle/60 sm:px-6"
        >
          <span class="block font-body text-sm font-medium text-muted-foreground">当月支出</span>
          <span class="num mt-2 block font-mono text-2xl font-medium text-foreground">
            {formatCNY(data.expenseCny)}
          </span>
          <span class="mt-1.5 block font-body text-sm text-muted-foreground">查看当月支出明细</span>
        </button>

        <div
          class={cn(
            "p-5 sm:px-6",
            balanceNegative && "surface-status-destructive"
          )}
        >
          <div class="flex items-center justify-between gap-2">
            <span class={cn("font-body text-sm font-medium", balanceNegative ? "text-destructive-muted" : "text-muted-foreground")}>
              当月结余
            </span>
            {#if balanceNegative}
              <Badge variant="destructive">超支</Badge>
            {/if}
          </div>
          <div
            class={cn(
              "num mt-2 font-mono text-2xl font-medium",
              balanceNegative ? "text-destructive-muted" : "text-foreground"
            )}
          >
            {formatCNY(data.balanceCny)}
          </div>
          <div class={cn("mt-1.5 font-body text-sm", balanceNegative ? "text-destructive-muted" : "text-muted-foreground")}>
            结余 = 收入 - 支出，负数表示超支
          </div>
        </div>
      </div>
    {/if}
  </div>

  {#if loading && !data}
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <div class="almanac-sheet h-64 p-5"><div class="almanac-skeleton h-full w-full"></div></div>
      <div class="almanac-sheet h-64 p-5"><div class="almanac-skeleton h-full w-full"></div></div>
    </div>
  {:else if data}
    <!-- Expense & Income Bar Charts -->
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <CategoryBarChart
        title="当月支出分类柱状对比"
        items={data.expenseCategories}
        emptyText="当月暂无支出记录"
        onSelect={(item) => drillToCategory("expense", item)}
      />
      <CategoryBarChart
        title="当月收入分类柱状对比"
        items={data.incomeCategories}
        emptyText="当月暂无收入记录"
        onSelect={(item) => drillToCategory("income", item)}
      />
    </div>

    <!-- Expense & Income Ruled Tables (focusable button inside each category cell for Gate 26a) -->
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <!-- Expense Table -->
      <div class="almanac-sheet overflow-hidden">
        <div class="almanac-rule-firm flex items-baseline justify-between px-5 py-3.5 sm:px-6">
          <h2 class="font-display text-base font-semibold text-foreground">当月支出分类汇总表</h2>
          <span class="num font-mono text-sm font-medium text-foreground">
            {formatCNY(data.expenseCny)}
          </span>
        </div>
        <div class="overflow-x-auto">
          <table class="w-full border-collapse text-left text-sm">
            <thead>
              <tr class="border-b-2 border-rule-2 bg-surface-subtle/50 font-body text-sm font-medium text-muted-foreground">
                <th class="px-4 py-2.5 font-medium sm:px-6">分类</th>
                <th class="px-2.5 py-2.5 text-right font-medium sm:px-3">笔数</th>
                <th class="px-2.5 py-2.5 text-right font-medium sm:px-3">占比</th>
                <th class="px-4 py-2.5 text-right font-medium sm:px-6">金额</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              {#each orderedExpenseCategories as cat (cat.categoryId)}
                <tr
                  class={cn(
                    "surface-transition cursor-pointer hover:bg-surface-subtle/70",
                    decimalToNumber(cat.amountCny) === 0 && "opacity-60"
                  )}
                  onclick={() => drillToCategory("expense", cat)}
                >
                  <td class="px-4 py-2.5 sm:px-6">
                    <button
                      type="button"
                      onclick={(e) => {
                        e.stopPropagation();
                        drillToCategory("expense", cat);
                      }}
                      class="focus-ring inline-flex max-w-full items-center gap-1.5 whitespace-nowrap text-left font-body text-sm font-medium text-foreground hover:underline hover:decoration-primary-signal"
                    >
                      <span aria-hidden="true">{cat.emoji}</span>
                      <span class="truncate">{cat.name}</span>
                    </button>
                  </td>
                  <td class="num px-2.5 py-2.5 text-right font-mono text-xs text-muted-foreground sm:px-3">
                    {cat.count}
                  </td>
                  <td class="num px-2.5 py-2.5 text-right font-mono text-xs text-muted-foreground sm:px-3">
                    {cat.percentage}%
                  </td>
                  <td class="num px-4 py-2.5 text-right font-mono font-medium text-foreground sm:px-6">
                    {formatCNY(cat.amountCny)}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>

      <!-- Income Table -->
      <div class="almanac-sheet overflow-hidden">
        <div class="almanac-rule-firm flex items-baseline justify-between px-5 py-3.5 sm:px-6">
          <h2 class="font-display text-base font-semibold text-foreground">当月收入分类汇总表</h2>
          <span class="num font-mono text-sm font-medium text-success-muted">
            {formatCNY(data.incomeCny)}
          </span>
        </div>
        <div class="overflow-x-auto">
          <table class="w-full border-collapse text-left text-sm">
            <thead>
              <tr class="border-b-2 border-rule-2 bg-surface-subtle/50 font-body text-sm font-medium text-muted-foreground">
                <th class="px-4 py-2.5 font-medium sm:px-6">分类</th>
                <th class="px-2.5 py-2.5 text-right font-medium sm:px-3">笔数</th>
                <th class="px-2.5 py-2.5 text-right font-medium sm:px-3">占比</th>
                <th class="px-4 py-2.5 text-right font-medium sm:px-6">金额</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              {#each orderedIncomeCategories as cat (cat.categoryId)}
                <tr
                  class={cn(
                    "surface-transition cursor-pointer hover:bg-surface-subtle/70",
                    decimalToNumber(cat.amountCny) === 0 && "opacity-60"
                  )}
                  onclick={() => drillToCategory("income", cat)}
                >
                  <td class="px-4 py-2.5 sm:px-6">
                    <button
                      type="button"
                      onclick={(e) => {
                        e.stopPropagation();
                        drillToCategory("income", cat);
                      }}
                      class="focus-ring inline-flex max-w-full items-center gap-1.5 whitespace-nowrap text-left font-body text-sm font-medium text-foreground hover:underline hover:decoration-primary-signal"
                    >
                      <span aria-hidden="true">{cat.emoji}</span>
                      <span class="truncate">{cat.name}</span>
                    </button>
                  </td>
                  <td class="num px-2.5 py-2.5 text-right font-mono text-xs text-muted-foreground sm:px-3">
                    {cat.count}
                  </td>
                  <td class="num px-2.5 py-2.5 text-right font-mono text-xs text-muted-foreground sm:px-3">
                    {cat.percentage}%
                  </td>
                  <td class="num px-4 py-2.5 text-right font-mono font-medium text-foreground sm:px-6">
                    {formatCNY(cat.amountCny)}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  {/if}
</section>
