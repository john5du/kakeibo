<script lang="ts">
  import { ChevronLeft, ChevronRight, Plus, RotateCcw } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import CategoryBarChart from "@/components/kakeibo/charts/category-bar-chart.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import { fetchMonthlyAnalytics } from "@/lib/api";
  import { decimalToNumber, formatCNY, isNegativeDecimal } from "@/lib/format";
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
    onDrilldownTransactions,
    onQuickAdd
  }: {
    selectedYear?: number;
    selectedMonth?: number;
    availableYears?: number[];
    refreshSignal?: number;
    onDrilldownTransactions: (filter: TransactionDrilldown) => void;
    onQuickAdd: () => void;
  } = $props();

  let loading = $state(true);
  let error = $state<string | null>(null);
  let data = $state<MonthlyAnalytics | null>(null);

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

  async function loadData(year: number, month: number) {
    loading = true;
    error = null;
    try {
      data = await fetchMonthlyAnalytics(year, month);
    } catch (err) {
      error = err instanceof Error ? err.message : "加载月度看板失败";
    } finally {
      loading = false;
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
  <!-- Header & Month Switcher -->
  <div class="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
    <div class="space-y-1">
      <div class="flex flex-wrap items-center gap-2">
        <h1 class="font-display text-2xl font-semibold text-foreground">
          {selectedYear} 年 {String(selectedMonth).padStart(2, "0")} 月
        </h1>
        {#if data}
          <Badge variant="secondary" class="num font-mono">
            {data.transactionCount} 笔
          </Badge>
        {/if}
      </div>
      <p class="text-xs text-muted-foreground">
        按自然月统计收支分类占比，点击分类行可下钻当月明细
      </p>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <div class="inline-flex items-center gap-1">
        <Button
          type="button"
          variant="outline"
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
          variant="outline"
          size="icon-sm"
          aria-label="下一个月"
          title="下月"
          onclick={() => stepMonth(1)}
        >
          <ChevronRight class="size-4" aria-hidden="true" />
        </Button>
      </div>

      {#if !isCurrentMonth}
        <Button type="button" variant="outline" size="sm" onclick={resetToCurrentMonth}>
          <RotateCcw class="size-3.5" aria-hidden="true" />
          <span>本月</span>
        </Button>
      {/if}

      <Button type="button" size="sm" onclick={onQuickAdd}>
        <Plus class="size-4" aria-hidden="true" />
        <span>记一笔</span>
      </Button>
    </div>
  </div>

  {#if loading && !data}
    <div role="status" class="flex min-h-[36vh] items-center justify-center gap-2 text-sm text-muted-foreground">
      <Spinner class="size-4" />
      <span>正在汇总月度账单…</span>
    </div>
  {:else if error}
    <ErrorPanel {error} title="加载月度看板失败" reset={() => loadData(selectedYear, selectedMonth)} />
  {:else if data}
    <!-- Monthly KPI Cards -->
    <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
      <button
        type="button"
        onclick={() => drillToCategory("income")}
        class="surface-panel surface-transition focus-ring p-5 text-left hover:bg-surface-subtle/50"
      >
        <div class="text-xs text-muted-foreground">当月收入</div>
        <div class="num mt-1.5 font-mono text-2xl font-semibold text-success-muted">
          {formatCNY(data.incomeCny)}
        </div>
        <div class="mt-1 text-xs text-muted-foreground">点击查看当月收入明细</div>
      </button>

      <button
        type="button"
        onclick={() => drillToCategory("expense")}
        class="surface-panel surface-transition focus-ring p-5 text-left hover:bg-surface-subtle/50"
      >
        <div class="text-xs text-muted-foreground">当月支出</div>
        <div class="num mt-1.5 font-mono text-2xl font-semibold text-destructive-muted">
          {formatCNY(data.expenseCny)}
        </div>
        <div class="mt-1 text-xs text-muted-foreground">点击查看当月支出明细</div>
      </button>

      <div
        class={cn(
          "surface-panel p-5",
          balanceNegative && "surface-status-destructive border-destructive-border"
        )}
      >
        <div class="flex items-center justify-between gap-2">
          <span class={cn("text-xs", balanceNegative ? "text-destructive-muted" : "text-muted-foreground")}>
            当月结余
          </span>
          {#if balanceNegative}
            <Badge variant="destructive">超支</Badge>
          {/if}
        </div>
        <div
          class={cn(
            "num mt-1.5 font-mono text-2xl font-semibold",
            balanceNegative ? "text-destructive-muted" : "text-foreground"
          )}
        >
          {formatCNY(data.balanceCny)}
        </div>
        <div class={cn("mt-1 text-xs", balanceNegative ? "text-destructive-muted" : "text-muted-foreground")}>
          结余 = 收入 - 支出，负数表示超支
        </div>
      </div>
    </div>

    <!-- Expense & Income Bar Charts -->
    <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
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

    <!-- Expense & Income Detailed Tables -->
    <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <!-- Expense Table -->
      <div class="surface-panel overflow-hidden">
        <div class="flex items-center justify-between border-b border-border px-5 py-3.5">
          <h2 class="text-sm font-semibold text-foreground">当月支出分类汇总表</h2>
          <span class="num font-mono text-xs text-destructive-muted">
            {formatCNY(data.expenseCny)}
          </span>
        </div>
        <div class="overflow-x-auto">
          <table class="w-full border-collapse text-left text-sm">
            <thead>
              <tr class="border-b border-border bg-surface-subtle/50 text-xs font-medium text-muted-foreground">
                <th class="px-5 py-2.5">分类</th>
                <th class="px-3 py-2.5 text-right">笔数</th>
                <th class="px-3 py-2.5 text-right">占比</th>
                <th class="px-5 py-2.5 text-right">金额</th>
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
                  <td class="px-5 py-2.5 font-medium text-foreground">
                    <span class="inline-flex items-center gap-1.5">
                      <span aria-hidden="true">{cat.emoji}</span>
                      <span>{cat.name}</span>
                    </span>
                  </td>
                  <td class="num px-3 py-2.5 text-right font-mono text-xs text-muted-foreground">
                    {cat.count}
                  </td>
                  <td class="num px-3 py-2.5 text-right font-mono text-xs text-muted-foreground">
                    {cat.percentage}%
                  </td>
                  <td class="num px-5 py-2.5 text-right font-mono font-medium text-foreground">
                    {formatCNY(cat.amountCny)}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>

      <!-- Income Table -->
      <div class="surface-panel overflow-hidden">
        <div class="flex items-center justify-between border-b border-border px-5 py-3.5">
          <h2 class="text-sm font-semibold text-foreground">当月收入分类汇总表</h2>
          <span class="num font-mono text-xs text-success-muted">
            {formatCNY(data.incomeCny)}
          </span>
        </div>
        <div class="overflow-x-auto">
          <table class="w-full border-collapse text-left text-sm">
            <thead>
              <tr class="border-b border-border bg-surface-subtle/50 text-xs font-medium text-muted-foreground">
                <th class="px-5 py-2.5">分类</th>
                <th class="px-3 py-2.5 text-right">笔数</th>
                <th class="px-3 py-2.5 text-right">占比</th>
                <th class="px-5 py-2.5 text-right">金额</th>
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
                  <td class="px-5 py-2.5 font-medium text-foreground">
                    <span class="inline-flex items-center gap-1.5">
                      <span aria-hidden="true">{cat.emoji}</span>
                      <span>{cat.name}</span>
                    </span>
                  </td>
                  <td class="num px-3 py-2.5 text-right font-mono text-xs text-muted-foreground">
                    {cat.count}
                  </td>
                  <td class="num px-3 py-2.5 text-right font-mono text-xs text-muted-foreground">
                    {cat.percentage}%
                  </td>
                  <td class="num px-5 py-2.5 text-right font-mono font-medium text-foreground">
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
