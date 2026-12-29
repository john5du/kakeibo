<script lang="ts">
  import { untrack } from "svelte";
  import { CalendarDays, ChevronLeft, ChevronRight } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import DonutChart from "@/components/kakeibo/charts/donut-chart.svelte";
  import MonthlyTrendChart from "@/components/kakeibo/charts/monthly-trend-chart.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import { fetchYearlyAnalytics } from "@/lib/api";
  import { decimalToNumber, formatCNY, isNegativeDecimal, ledgerToday } from "@/lib/format";
  import { getCachedYearly, setCachedYearly } from "@/lib/view-cache";
  import type {
    CategoryAggregate,
    Direction,
    TransactionDrilldown,
    YearlyAnalytics
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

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
  let hoveredExpenseCatId = $state<number | null>(null);
  let hoveredIncomeCatId = $state<number | null>(null);
  let requestSeq = 0;

  const yearOptions = $derived.by(() => {
    const set = new Set<number>([selectedYear, ledgerToday().year]);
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
    const seq = ++requestSeq;
    const cached = getCachedYearly(year);
    if (cached) {
      data = cached;
      loading = false;
    } else {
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

  function drillToCategory(direction: Direction, cat: CategoryAggregate) {
    onDrilldownTransactions({
      year: selectedYear,
      direction,
      categoryId: cat.categoryId
    });
  }
</script>

<section class="space-y-6">
  <!-- Signature Object: Printed Annual Almanac Sheet -->
  <div class="almanac-sheet">
    <!-- Folio Header & Year Switcher -->
    <div class="almanac-rule-firm flex flex-col gap-4 px-5 py-5 sm:flex-row sm:items-end sm:justify-between sm:px-6">
      <div class="min-w-0 space-y-2">
        <h1 class="min-w-0 break-words font-display text-2xl font-semibold text-foreground">
          {selectedYear} 年度记账本
        </h1>
        {#if data}
          <dl class="flex flex-wrap items-center gap-x-5 gap-y-1 font-body text-sm text-muted-foreground">
            <div class="inline-flex items-baseline gap-1.5">
              <dt>记账起始</dt>
              <dd class="num font-mono text-foreground">{data.trackingStartDate || "—"}</dd>
            </div>
            <div class="inline-flex items-baseline gap-1.5">
              <dt>已记天数</dt>
              <dd class="num font-mono text-foreground">{data.trackedDays} 天</dd>
            </div>
            <div class="inline-flex items-baseline gap-1.5">
              <dt>主账流水</dt>
              <dd class="num font-mono text-foreground">{data.transactionCount} 笔</dd>
            </div>
          </dl>
        {:else}
          <div class="flex flex-wrap items-center gap-x-5 gap-y-1" aria-hidden="true">
            <div class="almanac-skeleton h-5 w-32"></div>
            <div class="almanac-skeleton h-5 w-24"></div>
            <div class="almanac-skeleton h-5 w-24"></div>
          </div>
        {/if}
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <div class="inline-flex items-center gap-1">
          <Button
            type="button"
            variant="secondary"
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
            variant="secondary"
            size="icon-sm"
            aria-label="下一年"
            onclick={() => (selectedYear = selectedYear + 1)}
          >
            <ChevronRight class="size-4" aria-hidden="true" />
          </Button>
        </div>
      </div>
    </div>

    <!-- Annual Figures Strip (Hairline-ruled columns inside the sheet) -->
    {#if loading && !data}
      <div role="status" aria-label="正在汇总年度账单" class="grid grid-cols-1 divide-y divide-border sm:grid-cols-3 sm:divide-x sm:divide-y-0">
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
        <ErrorPanel {error} title="加载年度看板失败" reset={() => loadData(selectedYear)} />
      </div>
    {:else if data}
      <div class="grid grid-cols-1 divide-y divide-border sm:grid-cols-3 sm:divide-x sm:divide-y-0">
        <div class="p-5 sm:px-6">
          <div class="font-body text-sm font-medium text-muted-foreground">本年收入</div>
          <div class="num mt-2 font-mono text-2xl font-medium text-success-muted">
            {formatCNY(data.incomeCny)}
          </div>
          <div class="mt-1.5 font-body text-sm text-muted-foreground">
            <span class="num font-mono">{data.incomeCategories.filter((c) => decimalToNumber(c.amountCny) > 0).length}</span> 个分类有入账
          </div>
        </div>

        <div class="p-5 sm:px-6">
          <div class="font-body text-sm font-medium text-muted-foreground">本年支出</div>
          <div class="num mt-2 font-mono text-2xl font-medium text-foreground">
            {formatCNY(data.expenseCny)}
          </div>
          <div class="mt-1.5 font-body text-sm text-muted-foreground">
            <span class="num font-mono">{data.expenseCategories.filter((c) => decimalToNumber(c.amountCny) > 0).length}</span> 个分类有支出
          </div>
        </div>

        <div
          class={cn(
            "p-5 sm:px-6",
            balanceNegative && "surface-status-destructive"
          )}
        >
          <div class="flex items-center justify-between gap-2">
            <span class={cn("font-body text-sm font-medium", balanceNegative ? "text-destructive-muted" : "text-muted-foreground")}>
              年度结余
            </span>
            {#if data.savingsRate !== null && data.savingsRate !== undefined}
              <Badge variant={balanceNegative ? "destructive" : "success"}>
                结余率 <span class="num ml-1 font-mono">{data.savingsRate}%</span>
              </Badge>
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
            {balanceNegative ? "本年支出高于收入" : "结余 = 收入 - 支出"}
          </div>
        </div>
      </div>
    {/if}
  </div>

  {#if loading && !data}
    <div class="almanac-sheet h-72 p-6">
      <div class="almanac-skeleton h-full w-full"></div>
    </div>
  {:else if data}
    <!-- Almanac Range: One Chart, Set Large Across Full Width -->
    <MonthlyTrendChart
      year={selectedYear}
      months={data.months}
      onSelectMonth={(month) => onSelectMonth(selectedYear, month)}
    />

    <!-- Unified Category Breakdown Sheets (Ring Plate + Single Synced Ruled Table, Zero Duplication) -->
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <!-- Expense Sheet -->
      <div class="almanac-sheet flex flex-col">
        <div class="almanac-rule-firm flex items-baseline justify-between gap-2 px-5 py-3.5 sm:px-6">
          <h2 class="font-display text-base font-semibold text-foreground">支出分类汇总与占比</h2>
          <span class="font-body text-sm text-muted-foreground">点击分类下钻流水</span>
        </div>

        <div class="border-b border-border px-5 py-5 sm:px-6">
          <DonutChart
            title="支出分类占比"
            totalCny={data.expenseCny}
            items={data.expenseCategories}
            emptyText={`${selectedYear} 年暂无支出记录`}
            embedded
            bind:highlightedId={hoveredExpenseCatId}
            onSelect={(item) => drillToCategory("expense", item)}
          />
        </div>

        {#if orderedExpenseCategories.length === 0}
          <p class="py-6 text-center font-body text-sm text-muted-foreground">暂无支出分类</p>
        {:else}
          <div class="overflow-x-auto">
            <table class="w-full border-collapse text-left text-sm">
              <thead>
                <tr class="border-b-2 border-rule-2 bg-surface-subtle/50 font-body text-sm font-medium text-muted-foreground">
                  <th class="px-4 py-2.5 font-medium sm:px-6">分类</th>
                  <th class="px-2.5 py-2.5 text-right font-medium sm:px-3">笔数</th>
                  <th class="px-2.5 py-2.5 text-right font-medium sm:px-3">占比</th>
                  <th class="px-4 py-2.5 text-right font-medium sm:px-6">年度总额</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-border">
                {#each orderedExpenseCategories as cat (cat.categoryId)}
                  <tr
                    class={cn(
                      "surface-transition",
                      hoveredExpenseCatId === cat.categoryId ? "bg-surface-subtle" : "hover:bg-surface-subtle/60",
                      decimalToNumber(cat.amountCny) === 0 && "opacity-60"
                    )}
                    onmouseenter={() => (hoveredExpenseCatId = cat.categoryId)}
                    onmouseleave={() => (hoveredExpenseCatId = null)}
                  >
                    <td class="px-4 py-2.5 sm:px-6">
                      <button
                        type="button"
                        onclick={() => drillToCategory("expense", cat)}
                        onfocus={() => (hoveredExpenseCatId = cat.categoryId)}
                        onblur={() => (hoveredExpenseCatId = null)}
                        class="focus-ring inline-flex max-w-full items-center gap-2 whitespace-nowrap text-left font-body text-sm font-medium text-foreground hover:underline hover:decoration-primary-signal"
                      >
                        <span
                          class="size-2 shrink-0"
                          style={`background-color: ${cat.color || "var(--color-ink)"}`}
                          aria-hidden="true"
                        ></span>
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
                    <td class="num px-4 py-2.5 text-right font-mono text-sm font-medium text-foreground sm:px-6">
                      {formatCNY(cat.amountCny)}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>

      <!-- Income Sheet -->
      <div class="almanac-sheet flex flex-col">
        <div class="almanac-rule-firm flex items-baseline justify-between gap-2 px-5 py-3.5 sm:px-6">
          <h2 class="font-display text-base font-semibold text-foreground">收入分类汇总与占比</h2>
          <span class="font-body text-sm text-muted-foreground">点击分类下钻流水</span>
        </div>

        <div class="border-b border-border px-5 py-5 sm:px-6">
          <DonutChart
            title="收入分类占比"
            totalCny={data.incomeCny}
            items={data.incomeCategories}
            emptyText={`${selectedYear} 年暂无收入记录`}
            embedded
            bind:highlightedId={hoveredIncomeCatId}
            onSelect={(item) => drillToCategory("income", item)}
          />
        </div>

        {#if orderedIncomeCategories.length === 0}
          <p class="py-6 text-center font-body text-sm text-muted-foreground">暂无收入分类</p>
        {:else}
          <div class="overflow-x-auto">
            <table class="w-full border-collapse text-left text-sm">
              <thead>
                <tr class="border-b-2 border-rule-2 bg-surface-subtle/50 font-body text-sm font-medium text-muted-foreground">
                  <th class="px-4 py-2.5 font-medium sm:px-6">分类</th>
                  <th class="px-2.5 py-2.5 text-right font-medium sm:px-3">笔数</th>
                  <th class="px-2.5 py-2.5 text-right font-medium sm:px-3">占比</th>
                  <th class="px-4 py-2.5 text-right font-medium sm:px-6">年度总额</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-border">
                {#each orderedIncomeCategories as cat (cat.categoryId)}
                  <tr
                    class={cn(
                      "surface-transition",
                      hoveredIncomeCatId === cat.categoryId ? "bg-surface-subtle" : "hover:bg-surface-subtle/60",
                      decimalToNumber(cat.amountCny) === 0 && "opacity-60"
                    )}
                    onmouseenter={() => (hoveredIncomeCatId = cat.categoryId)}
                    onmouseleave={() => (hoveredIncomeCatId = null)}
                  >
                    <td class="px-4 py-2.5 sm:px-6">
                      <button
                        type="button"
                        onclick={() => drillToCategory("income", cat)}
                        onfocus={() => (hoveredIncomeCatId = cat.categoryId)}
                        onblur={() => (hoveredIncomeCatId = null)}
                        class="focus-ring inline-flex max-w-full items-center gap-2 whitespace-nowrap text-left font-body text-sm font-medium text-foreground hover:underline hover:decoration-primary-signal"
                      >
                        <span
                          class="size-2 shrink-0"
                          style={`background-color: ${cat.color || "var(--color-ink)"}`}
                          aria-hidden="true"
                        ></span>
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
                    <td class="num px-4 py-2.5 text-right font-mono text-sm font-medium text-foreground sm:px-6">
                      {formatCNY(cat.amountCny)}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
    </div>

    <!-- 1 至 12 月 Master Ledger Table (compact padding on 375px so all 4 columns stay in view) -->
    <div class="almanac-sheet overflow-hidden">
      <div class="almanac-rule-firm flex items-center justify-between px-4 py-4 sm:px-6">
        <div>
          <h2 class="font-display text-base font-semibold text-foreground">月度账单汇总（1 至 12 月）</h2>
          <p class="mt-0.5 font-body text-sm text-muted-foreground">点击任意月份行进入月度记账本</p>
        </div>
        <CalendarDays class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
      </div>

      <div class="overflow-x-auto">
        <table class="w-full border-collapse text-left text-xs sm:text-sm">
          <thead>
            <tr class="border-b-2 border-rule-2 bg-surface-subtle/50 font-body text-xs font-medium text-muted-foreground sm:text-sm">
              <th class="px-2.5 py-2.5 font-medium sm:px-6">月份</th>
              <th class="px-2 py-2.5 text-right font-medium sm:px-4">收入</th>
              <th class="px-2 py-2.5 text-right font-medium sm:px-4">支出</th>
              <th class="px-2.5 py-2.5 text-right font-medium sm:px-4">结余</th>
              <th class="hidden px-5 py-2.5 text-right font-medium sm:table-cell sm:px-6">笔数</th>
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
                <td class="px-2.5 py-2.5 font-body font-medium text-foreground sm:px-6 sm:py-3">
                  <button
                    type="button"
                    class="focus-ring whitespace-nowrap text-left font-display font-medium hover:underline hover:decoration-primary-signal"
                    onclick={(e) => {
                      e.stopPropagation();
                      onSelectMonth(selectedYear, row.month);
                    }}
                  >
                    {row.month} 月
                  </button>
                </td>
                <td class="num px-2 py-2.5 text-right font-mono text-success-muted sm:px-4 sm:py-3">
                  {formatCNY(row.incomeCny)}
                </td>
                <td class="num px-2 py-2.5 text-right font-mono text-foreground sm:px-4 sm:py-3">
                  {formatCNY(row.expenseCny)}
                </td>
                <td
                  class={cn(
                    "num px-2.5 py-2.5 text-right font-mono font-medium sm:px-4 sm:py-3",
                    isNegativeDecimal(row.balanceCny) ? "text-destructive-muted" : "text-foreground"
                  )}
                >
                  {formatCNY(row.balanceCny)}
                </td>
                <td class="num hidden px-5 py-3 text-right font-mono text-xs text-muted-foreground sm:table-cell sm:px-6">
                  {row.count}
                </td>
              </tr>
            {/each}
          </tbody>
          <tfoot>
            <tr class="border-t-2 border-rule-strong bg-surface-subtle/70 font-semibold">
              <td class="px-2.5 py-2.5 font-display text-foreground sm:px-6 sm:py-3">全年合计</td>
              <td class="num px-2 py-2.5 text-right font-mono text-success-muted sm:px-4 sm:py-3">
                {formatCNY(data.incomeCny)}
              </td>
              <td class="num px-2 py-2.5 text-right font-mono text-foreground sm:px-4 sm:py-3">
                {formatCNY(data.expenseCny)}
              </td>
              <td
                class={cn(
                  "num px-2.5 py-2.5 text-right font-mono sm:px-4 sm:py-3",
                  balanceNegative ? "text-destructive-muted" : "text-foreground"
                )}
              >
                {formatCNY(data.balanceCny)}
              </td>
              <td class="num hidden px-5 py-3 text-right font-mono text-xs text-muted-foreground sm:table-cell sm:px-6">
                {data.transactionCount}
              </td>
            </tr>
          </tfoot>
        </table>
      </div>
    </div>
  {/if}
</section>
