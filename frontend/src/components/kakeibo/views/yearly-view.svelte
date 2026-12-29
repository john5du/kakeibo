<script lang="ts">
  import { CalendarDays, ChevronLeft, ChevronRight, Plus } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import DonutChart from "@/components/kakeibo/charts/donut-chart.svelte";
  import MonthlyTrendChart from "@/components/kakeibo/charts/monthly-trend-chart.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import { fetchYearlyAnalytics } from "@/lib/api";
  import { decimalToNumber, formatCNY, isNegativeDecimal } from "@/lib/format";
  import type {
    CategoryAggregate,
    Direction,
    TransactionDrilldown,
    YearlyAnalytics
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    selectedYear = $bindable(new Date().getFullYear()),
    refreshSignal = 0,
    onDrilldownTransactions,
    onSelectMonth,
    onQuickAdd
  }: {
    selectedYear?: number;
    refreshSignal?: number;
    onDrilldownTransactions: (filter: TransactionDrilldown) => void;
    onSelectMonth: (year: number, month: number) => void;
    onQuickAdd: () => void;
  } = $props();

  let loading = $state(true);
  let error = $state<string | null>(null);
  let data = $state<YearlyAnalytics | null>(null);

  const yearOptions = $derived.by(() => {
    const set = new Set<number>([selectedYear, new Date().getFullYear()]);
    for (const y of data?.availableYears ?? []) {
      set.add(y);
    }
    return [...set].sort((a, b) => b - a);
  });

  const balanceNegative = $derived(data ? isNegativeDecimal(data.balanceCny) : false);

  const orderedExpenseCategories = $derived(
    [...(data?.expenseCategories ?? [])].sort((a, b) => a.sortOrder - b.sortOrder)
  );
  const orderedIncomeCategories = $derived(
    [...(data?.incomeCategories ?? [])].sort((a, b) => a.sortOrder - b.sortOrder)
  );

  async function loadData(year: number) {
    loading = true;
    error = null;
    try {
      data = await fetchYearlyAnalytics(year);
    } catch (err) {
      error = err instanceof Error ? err.message : "加载年度看板失败";
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    const year = selectedYear;
    const _sig = refreshSignal;
    void _sig;
    void loadData(year);
  });

  function drillToCategory(direction: Direction, cat: CategoryAggregate) {
    onDrilldownTransactions({
      year: selectedYear,
      direction,
      categoryId: cat.categoryId
    });
  }
</script>

<section class="space-y-6">
  <!-- Header & Year Switcher -->
  <div class="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
    <div class="space-y-1">
      <div class="flex flex-wrap items-center gap-2">
        <h1 class="font-display text-2xl font-semibold text-foreground">
          {selectedYear} 年度记账本
        </h1>
        {#if data}
          <Badge variant="secondary" class="num font-mono">
            已记账 {data.trackedDays} 天
          </Badge>
        {/if}
      </div>
      {#if data}
        <p class="text-xs text-muted-foreground">
          记账起始日 {data.trackingStartDate}，全年共 {data.transactionCount} 笔主账流水
        </p>
      {/if}
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <div class="inline-flex items-center gap-1">
        <Button
          type="button"
          variant="outline"
          size="icon-sm"
          aria-label="上一年"
          onclick={() => (selectedYear = selectedYear - 1)}
        >
          <ChevronLeft class="size-4" aria-hidden="true" />
        </Button>

        <div class="w-28">
          <Select
            value={String(selectedYear)}
            onValueChange={(v) => {
              const parsed = Number(v);
              if (Number.isFinite(parsed) && parsed >= 1970) {
                selectedYear = parsed;
              }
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

        <Button
          type="button"
          variant="outline"
          size="icon-sm"
          aria-label="下一年"
          onclick={() => (selectedYear = selectedYear + 1)}
        >
          <ChevronRight class="size-4" aria-hidden="true" />
        </Button>
      </div>

      <Button type="button" size="sm" onclick={onQuickAdd}>
        <Plus class="size-4" aria-hidden="true" />
        <span>记一笔</span>
      </Button>
    </div>
  </div>

  {#if loading && !data}
    <div role="status" class="flex min-h-[36vh] items-center justify-center gap-2 text-sm text-muted-foreground">
      <Spinner class="size-4" />
      <span>正在汇总年度账单…</span>
    </div>
  {:else if error}
    <ErrorPanel {error} title="加载年度看板失败" reset={() => loadData(selectedYear)} />
  {:else if data}
    <!-- Annual KPI Strip -->
    <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
      <div class="surface-panel p-5">
        <div class="text-xs text-muted-foreground">本年收入</div>
        <div class="num mt-1.5 font-mono text-2xl font-semibold text-success-muted">
          {formatCNY(data.incomeCny)}
        </div>
        <div class="mt-1 text-xs text-muted-foreground">
          {data.incomeCategories.filter((c) => decimalToNumber(c.amountCny) > 0).length} 个分类有入账
        </div>
      </div>

      <div class="surface-panel p-5">
        <div class="text-xs text-muted-foreground">本年支出</div>
        <div class="num mt-1.5 font-mono text-2xl font-semibold text-destructive-muted">
          {formatCNY(data.expenseCny)}
        </div>
        <div class="mt-1 text-xs text-muted-foreground">
          {data.expenseCategories.filter((c) => decimalToNumber(c.amountCny) > 0).length} 个分类有支出
        </div>
      </div>

      <div
        class={cn(
          "surface-panel p-5",
          balanceNegative && "surface-status-destructive border-destructive-border"
        )}
      >
        <div class="flex items-center justify-between gap-2">
          <span class={cn("text-xs", balanceNegative ? "text-destructive-muted" : "text-muted-foreground")}>
            年度结余
          </span>
          {#if data.savingsRate !== null && data.savingsRate !== undefined}
            <Badge variant={balanceNegative ? "destructive" : "success"} class="num font-mono">
              结余率 {data.savingsRate}%
            </Badge>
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
          {balanceNegative ? "本年支出高于收入" : "结余 = 收入 - 支出"}
        </div>
      </div>
    </div>

    <!-- Category Summary Grids (Click to drill down) -->
    <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <!-- Expense Categories -->
      <div class="surface-panel p-5">
        <div class="mb-3 flex items-baseline justify-between gap-2">
          <h2 class="text-sm font-semibold text-foreground">支出分类汇总</h2>
          <span class="text-xs text-muted-foreground">点击分类查看流水</span>
        </div>
        {#if orderedExpenseCategories.length === 0}
          <p class="py-6 text-center text-xs text-muted-foreground">暂无支出分类</p>
        {:else}
          <div class="grid grid-cols-2 gap-2 sm:grid-cols-3">
            {#each orderedExpenseCategories as cat (cat.categoryId)}
              <button
                type="button"
                onclick={() => drillToCategory("expense", cat)}
                class={cn(
                  "surface-transition focus-ring flex flex-col justify-between rounded-lg border border-border p-3 text-left hover:bg-surface-subtle",
                  decimalToNumber(cat.amountCny) > 0 ? "bg-background" : "bg-background/50 opacity-70"
                )}
              >
                <div class="flex items-center justify-between gap-1">
                  <span class="truncate text-xs font-medium text-foreground">
                    <span aria-hidden="true">{cat.emoji}</span>{cat.name}
                  </span>
                  <span
                    class="size-2 shrink-0 rounded-full"
                    style={`background-color: ${cat.color || "var(--foreground)"}`}
                    aria-hidden="true"
                  ></span>
                </div>
                <div class="mt-2">
                  <div class="num font-mono text-sm font-semibold text-foreground">
                    {formatCNY(cat.amountCny)}
                  </div>
                  <div class="num mt-0.5 flex items-center justify-between font-mono text-[11px] text-muted-foreground">
                    <span>{cat.count} 笔</span>
                    <span>{cat.percentage}%</span>
                  </div>
                </div>
              </button>
            {/each}
          </div>
        {/if}
      </div>

      <!-- Income Categories -->
      <div class="surface-panel p-5">
        <div class="mb-3 flex items-baseline justify-between gap-2">
          <h2 class="text-sm font-semibold text-foreground">收入分类汇总</h2>
          <span class="text-xs text-muted-foreground">点击分类查看流水</span>
        </div>
        {#if orderedIncomeCategories.length === 0}
          <p class="py-6 text-center text-xs text-muted-foreground">暂无收入分类</p>
        {:else}
          <div class="grid grid-cols-2 gap-2 sm:grid-cols-3">
            {#each orderedIncomeCategories as cat (cat.categoryId)}
              <button
                type="button"
                onclick={() => drillToCategory("income", cat)}
                class={cn(
                  "surface-transition focus-ring flex flex-col justify-between rounded-lg border border-border p-3 text-left hover:bg-surface-subtle",
                  decimalToNumber(cat.amountCny) > 0 ? "bg-background" : "bg-background/50 opacity-70"
                )}
              >
                <div class="flex items-center justify-between gap-1">
                  <span class="truncate text-xs font-medium text-foreground">
                    <span aria-hidden="true">{cat.emoji}</span>{cat.name}
                  </span>
                  <span
                    class="size-2 shrink-0 rounded-full"
                    style={`background-color: ${cat.color || "var(--foreground)"}`}
                    aria-hidden="true"
                  ></span>
                </div>
                <div class="mt-2">
                  <div class="num font-mono text-sm font-semibold text-foreground">
                    {formatCNY(cat.amountCny)}
                  </div>
                  <div class="num mt-0.5 flex items-center justify-between font-mono text-[11px] text-muted-foreground">
                    <span>{cat.count} 笔</span>
                    <span>{cat.percentage}%</span>
                  </div>
                </div>
              </button>
            {/each}
          </div>
        {/if}
      </div>
    </div>

    <!-- Dual Donut Charts -->
    <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <DonutChart
        title="支出分类占比"
        totalCny={data.expenseCny}
        items={data.expenseCategories}
        emptyText={`${selectedYear} 年暂无支出记录`}
        onSelect={(item) => drillToCategory("expense", item)}
      />
      <DonutChart
        title="收入分类占比"
        totalCny={data.incomeCny}
        items={data.incomeCategories}
        emptyText={`${selectedYear} 年暂无收入记录`}
        onSelect={(item) => drillToCategory("income", item)}
      />
    </div>

    <!-- Monthly Trend Line Chart -->
    <MonthlyTrendChart
      year={selectedYear}
      months={data.months}
      onSelectMonth={(month) => onSelectMonth(selectedYear, month)}
    />

    <!-- 1–12 Monthly Breakdown Table -->
    <div class="surface-panel overflow-hidden">
      <div class="flex items-center justify-between border-b border-border px-5 py-4">
        <div>
          <h2 class="text-sm font-semibold text-foreground">月度账单汇总（1–12 月）</h2>
          <p class="mt-0.5 text-xs text-muted-foreground">点击任意月份行进入月度记账本</p>
        </div>
        <CalendarDays class="size-4 text-muted-foreground" aria-hidden="true" />
      </div>

      <div class="overflow-x-auto">
        <table class="w-full border-collapse text-left text-sm">
          <thead>
            <tr class="border-b border-border bg-surface-subtle/50 text-xs font-medium text-muted-foreground">
              <th class="px-5 py-2.5">月份</th>
              <th class="px-4 py-2.5 text-right">收入</th>
              <th class="px-4 py-2.5 text-right">支出</th>
              <th class="px-4 py-2.5 text-right">结余</th>
              <th class="hidden px-5 py-2.5 text-right sm:table-cell">笔数</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            {#each data.months as row (row.month)}
              <tr
                class={cn(
                  "surface-transition cursor-pointer hover:bg-surface-subtle/70",
                  row.count === 0 && "text-muted-foreground"
                )}
                onclick={() => onSelectMonth(selectedYear, row.month)}
              >
                <td class="px-5 py-3 font-medium text-foreground">
                  <button
                    type="button"
                    class="focus-ring rounded text-left font-medium hover:underline"
                    onclick={(e) => {
                      e.stopPropagation();
                      onSelectMonth(selectedYear, row.month);
                    }}
                  >
                    {row.month} 月
                  </button>
                </td>
                <td class="num px-4 py-3 text-right font-mono text-success-muted">
                  {formatCNY(row.incomeCny)}
                </td>
                <td class="num px-4 py-3 text-right font-mono text-destructive-muted">
                  {formatCNY(row.expenseCny)}
                </td>
                <td
                  class={cn(
                    "num px-4 py-3 text-right font-mono font-medium",
                    isNegativeDecimal(row.balanceCny) ? "text-destructive-muted" : "text-foreground"
                  )}
                >
                  {formatCNY(row.balanceCny)}
                </td>
                <td class="num hidden px-5 py-3 text-right font-mono text-xs text-muted-foreground sm:table-cell">
                  {row.count}
                </td>
              </tr>
            {/each}
          </tbody>
          <tfoot>
            <tr class="border-t-2 border-border bg-surface-subtle/60 font-semibold">
              <td class="px-5 py-3 text-foreground">全年合计</td>
              <td class="num px-4 py-3 text-right font-mono text-success-muted">
                {formatCNY(data.incomeCny)}
              </td>
              <td class="num px-4 py-3 text-right font-mono text-destructive-muted">
                {formatCNY(data.expenseCny)}
              </td>
              <td
                class={cn(
                  "num px-4 py-3 text-right font-mono",
                  balanceNegative ? "text-destructive-muted" : "text-foreground"
                )}
              >
                {formatCNY(data.balanceCny)}
              </td>
              <td class="num hidden px-5 py-3 text-right font-mono text-xs text-muted-foreground sm:table-cell">
                {data.transactionCount}
              </td>
            </tr>
          </tfoot>
        </table>
      </div>
    </div>
  {/if}
</section>
