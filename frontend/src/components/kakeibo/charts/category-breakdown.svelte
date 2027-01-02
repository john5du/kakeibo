<script lang="ts">
  import { ArrowDown, ArrowDownUp, ChartColumnDecreasing, ChartPie, LayoutDashboard } from "@lucide/svelte";
  import RollingNumber from "@/components/ui/rolling-number.svelte";
  import {
    accountToBreakdownItems,
    categoryToBreakdownItems,
    type BreakdownItem,
    type ExpenseBreakdownDimension,
    type ExpenseChartMode
  } from "@/lib/analytics";
  import { decimalToNumber, formatCNY } from "@/lib/format";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import type { AccountAggregate, CategoryAggregate } from "@/lib/types";
  import { cn } from "@/lib/utils";
  import ParetoBarChart from "./pareto-bar-chart.svelte";
  import RoseChart from "./rose-chart.svelte";
  import TreemapChart from "./treemap-chart.svelte";

  let {
    categories,
    accounts = [],
    total,
    monthly = false,
    dimension = $bindable<ExpenseBreakdownDimension>("category"),
    chartMode = $bindable<ExpenseChartMode>("treemap"),
    onSelectCategory,
    onSelectAccount
  }: {
    categories: CategoryAggregate[];
    accounts?: AccountAggregate[];
    total: string;
    monthly?: boolean;
    dimension?: ExpenseBreakdownDimension;
    chartMode?: ExpenseChartMode;
    onSelectCategory: (category: CategoryAggregate) => void;
    onSelectAccount: (account: AccountAggregate) => void;
  } = $props();

  let highlightedId = $state<number | null>(null);
  let byAmount = $state(false);
  const isAccount = $derived(dimension === "account");
  const title = $derived(isAccount ? "支出账户" : "支出分类");
  const itemLabel = $derived(isAccount ? "账户" : "分类");
  const countUnit = $derived(isAccount ? "个账户" : "类");
  const items = $derived(
    isAccount ? accountToBreakdownItems(accounts) : categoryToBreakdownItems(categories)
  );
  const ordered = $derived([...items].sort((a, b) => {
    const diff = byAmount ? decimalToNumber(b.amountCny) - decimalToNumber(a.amountCny) : 0;
    return diff || a.sortOrder - b.sortOrder || a.id - b.id;
  }));
  const peak = $derived(items.reduce((max, item) => Math.max(max, decimalToNumber(item.amountCny)), 0));
  const longAmounts = $derived(formatCNY(peak).length > 11);
  const showChart = $derived(items.length > 0 && peak > 0);

  function setDimension(next: ExpenseBreakdownDimension) {
    if (dimension === next) return;
    highlightedId = null;
    dimension = next;
  }

  function setMode(next: ExpenseChartMode) {
    if (chartMode === next) return;
    highlightedId = null;
    chartMode = next;
  }

  function handleSelect(item: BreakdownItem) {
    if (isAccount) {
      const found = accounts.find((acc) => (acc.accountId ?? 0) === item.id);
      if (found) onSelectAccount(found);
      return;
    }
    const found = categories.find((cat) => cat.categoryId === item.id);
    if (found) onSelectCategory(found);
  }
</script>

{#snippet breakdownTable()}
  <table data-long={longAmounts} class="w-full border-collapse text-left text-sm" aria-label={`${title}汇总`}>
    <thead>
      <tr class="border-b border-border bg-surface-subtle/50 text-muted-foreground md:border-rule-2">
        <th scope="col">{itemLabel}</th>
        <th scope="col" class="count">笔数</th>
        <th scope="col">占比</th>
        <th scope="col" aria-sort={byAmount ? "descending" : "none"}>
          <button
            type="button"
            class="focus-ring-inset inline-flex h-10 items-center gap-1 hover:text-foreground"
            title={byAmount ? `恢复${itemLabel}顺序` : "按金额从高到低排列"}
            aria-label={byAmount ? `金额，恢复${itemLabel}顺序` : "金额，按金额从高到低排列"}
            onclick={() => (byAmount = !byAmount)}
          >
            金额
            {#if byAmount}
              <ArrowDown class="size-3.5 text-primary-signal" aria-hidden="true" />
            {:else}
              <ArrowDownUp class="size-3.5" aria-hidden="true" />
            {/if}
          </button>
        </th>
      </tr>
    </thead>
    <tbody class="divide-y divide-border">
      {#each ordered as item (`${dimension}:${item.id}`)}
        <tr
          class={cn(
            "surface-transition relative hover:bg-surface-subtle/60",
            showChart && highlightedId === item.id && "bg-surface-subtle",
            !item.count && "text-muted-foreground"
          )}
          onpointerenter={(event) => {
            if (showChart && event.pointerType === "mouse") highlightedId = item.id;
          }}
          onpointerleave={(event) => {
            if (showChart && event.pointerType === "mouse") highlightedId = null;
          }}
        >
          <td>
            <button
              type="button"
              class="row-link flex items-center gap-1.5 text-left font-medium"
              onfocus={(event) => {
                // Touch focus must not resize the chart and move the row before click.
                if (showChart && event.currentTarget.matches(":focus-visible")) highlightedId = item.id;
              }}
              onblur={() => {
                if (highlightedId === item.id) highlightedId = null;
              }}
              onclick={() => handleSelect(item)}
            >
              <span class="inline-flex min-w-0 items-start gap-1 [overflow-wrap:anywhere]">
                {#if showChart}
                  <span
                    class={cn("mt-1.5 mr-0.5 size-2 shrink-0", !item.count && "opacity-35")}
                    style:background-color={item.color || "var(--color-ink)"}
                    aria-hidden="true"
                  ></span>
                {/if}
                {#if item.emoji}<span aria-hidden="true">{item.emoji}</span>{/if}
                <span class="min-w-0 text-balance">{item.name}</span>
              </span>
              <span class="mobile-count shrink-0 text-xs font-normal text-muted-foreground"><span class="num">{item.count}</span> 笔</span>
            </button>
          </td>
          <td class="count num text-xs text-muted-foreground">{item.count}</td>
          <td class="num text-xs text-muted-foreground">{item.percentage}%</td>
          <td class="num font-medium">{formatCNY(item.amountCny)}</td>
        </tr>
      {/each}
    </tbody>
  </table>
{/snippet}

<section class="almanac-sheet min-w-0">
  <div class="almanac-rule-firm flex flex-col sm:min-h-[3.25rem] sm:flex-row sm:items-center sm:justify-between sm:px-6">
    <div class="flex min-h-11 min-w-0 flex-wrap items-center gap-x-2 gap-y-1.5 px-4 py-2 sm:min-h-0 sm:gap-x-3 sm:px-0 sm:py-0">
      <div class="flex min-w-0 items-center gap-2 sm:gap-2.5">
        <h2 class="shrink-0 text-base">{title}</h2>
        <span class="num text-sm font-medium"><RollingNumber value={formatCNY(total)} /></span>
      </div>
      <div
        {@attach slidingIndicator()}
        class="relative ml-auto inline-flex shrink-0 overflow-hidden rounded-pill border border-input bg-sheet text-xs font-medium sm:ml-1"
        role="group"
        aria-label="支出分析维度"
      >
        <span
          aria-hidden="true"
          class="almanac-indicator pointer-events-none absolute top-0 left-0 z-0 h-full bg-foreground"
        ></span>
        <button
          type="button"
          class={cn(
            "surface-transition focus-ring-inset relative z-10 inline-flex min-h-7 items-center justify-center px-2.5 font-display pointer-coarse:min-h-11 sm:min-h-8",
            !isAccount ? "text-background" : "text-muted-foreground hover:bg-surface-hover/60 hover:text-foreground"
          )}
          aria-pressed={!isAccount}
          onclick={() => setDimension("category")}
        >
          分类
        </button>
        <button
          type="button"
          class={cn(
            "surface-transition focus-ring-inset relative z-10 inline-flex min-h-7 items-center justify-center border-l border-border px-2.5 font-display pointer-coarse:min-h-11 sm:min-h-8",
            isAccount ? "text-background" : "text-muted-foreground hover:bg-surface-hover/60 hover:text-foreground"
          )}
          aria-pressed={isAccount}
          onclick={() => setDimension("account")}
        >
          账户
        </button>
      </div>
    </div>
    {#if showChart}
      <div
        {@attach slidingIndicator()}
        class="relative grid w-full grid-cols-3 border-t border-border text-sm font-medium sm:flex sm:w-auto sm:shrink-0 sm:items-stretch sm:border-t-0"
        role="group"
        aria-label="支出图表类型"
      >
        <span
          aria-hidden="true"
          class="almanac-indicator pointer-events-none absolute bottom-0 left-0 h-[2px] bg-primary-signal"
        ></span>
        <button
          type="button"
          class="chart-tab surface-transition focus-ring-inset inline-flex min-h-10 items-center justify-center gap-1 px-2 font-display text-muted-foreground hover:text-foreground pointer-coarse:min-h-11 sm:min-h-[3.25rem] sm:gap-1.5 sm:px-3"
          aria-pressed={chartMode === "treemap"}
          onclick={() => setMode("treemap")}
        >
          <LayoutDashboard class="size-3.5 shrink-0" aria-hidden="true" />
          <span>矩形树图</span>
        </button>
        <button
          type="button"
          class="chart-tab surface-transition focus-ring-inset inline-flex min-h-10 items-center justify-center gap-1 px-2 font-display text-muted-foreground hover:text-foreground pointer-coarse:min-h-11 sm:min-h-[3.25rem] sm:gap-1.5 sm:px-3"
          aria-pressed={chartMode === "pie"}
          onclick={() => setMode("pie")}
        >
          <ChartPie class="size-3.5 shrink-0" aria-hidden="true" />
          <span>玫瑰图</span>
        </button>
        <button
          type="button"
          class="chart-tab surface-transition focus-ring-inset inline-flex min-h-10 items-center justify-center gap-1 px-2 font-display text-muted-foreground hover:text-foreground pointer-coarse:min-h-11 sm:min-h-[3.25rem] sm:gap-1.5 sm:px-3"
          aria-pressed={chartMode === "bar"}
          onclick={() => setMode("bar")}
        >
          <ChartColumnDecreasing class="size-3.5 shrink-0" aria-hidden="true" />
          <span>柱状图</span>
        </button>
      </div>
    {/if}
  </div>

  {#if !showChart}
    <p class="px-4 py-6 text-center text-sm text-muted-foreground">
      {monthly ? "当月" : "本年"}暂无支出记录
    </p>
    {#if items.length && !monthly}
      <div class="table-pane border-t border-border">
        {@render breakdownTable()}
      </div>
    {/if}
  {:else}
    <div class="lg:grid lg:grid-cols-[minmax(0,11fr)_minmax(0,9fr)] lg:divide-x lg:divide-border">
      <div class="flex min-w-0 flex-col border-b border-border lg:border-b-0">
        {#key `${dimension}:${chartMode}`}
          <div class="almanac-enter flex flex-1 flex-col">
            {#if chartMode === "bar"}
              <ParetoBarChart {title} {items} {itemLabel} {countUnit} bind:highlightedId onSelect={handleSelect} />
            {:else if chartMode === "pie"}
              <RoseChart {title} {items} {countUnit} bind:highlightedId onSelect={handleSelect} />
            {:else}
              <TreemapChart {title} {items} {countUnit} bind:highlightedId onSelect={handleSelect} />
            {/if}
          </div>
        {/key}
      </div>
      <div class="table-pane min-w-0">
        {@render breakdownTable()}
      </div>
    </div>
  {/if}
</section>

<style>
  section {
    --inset: var(--space-md);
  }
  .table-pane {
    container-type: inline-size;
  }
  .chart-tab[aria-pressed="true"] {
    color: var(--color-accent-signal);
  }
  th {
    font-weight: 500;
    white-space: nowrap;
  }
  td {
    padding-block: var(--space-xs);
    height: 46px;
  }
  :is(th, td):first-child {
    padding-left: var(--inset);
  }
  :is(th, td):not(:first-child) {
    text-align: right;
    white-space: nowrap;
    padding-left: var(--space-xs);
  }
  :is(th, td):last-child {
    padding-right: var(--inset);
  }
  .row-link {
    flex-wrap: wrap;
    row-gap: var(--space-3xs);
  }
  .mobile-count {
    display: none;
  }
  @media (width >= 40rem) {
    section { --inset: var(--space-lg); }
  }
  @media (width >= 64rem) {
    .table-pane table {
      border-bottom: 1px solid var(--color-rule);
    }
  }
  @container (width < 26rem) {
    .row-link { width: 100%; }
    /* Only the name should wrap. A long account must not push the amounts
       out of their columns in every other row. */
    td:first-child { width: 100%; }
    :is(th, td):last-child { padding-left: var(--space-sm); }
    td:last-child { font-size: 0.8125rem; }
  }
  @container (width < 23rem) {
    /* Very wide amounts need the whole row. Keep the column headers and
       each pair of figures on the same tracks. */
    table[data-long="true"] {
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto auto;
    }
    table[data-long="true"] :is(thead, tbody, tr) {
      display: grid;
      grid-column: 1 / -1;
      grid-template-columns: subgrid;
    }
    table[data-long="true"] tr {
      align-items: center;
    }
    table[data-long="true"] td { height: auto; }
    table[data-long="true"] td:first-child {
      grid-column: 1 / -1;
      padding-right: var(--inset);
      padding-bottom: 0;
    }
    table[data-long="true"] td:nth-child(3) { grid-column: 2; }
    table[data-long="true"] .row-link {
      flex-wrap: nowrap;
    }
    table[data-long="true"] .count { display: none; }
    table[data-long="true"] .mobile-count {
      display: block;
      margin-left: auto;
      white-space: nowrap;
    }
  }
  @container (width < 21rem) {
    th { font-size: var(--text-xs); }
    .row-link { column-gap: var(--space-2xs); }
    td:last-child { font-size: var(--text-xs); }
    :is(th, td):first-child { padding-left: var(--space-sm); }
    :is(th, td):last-child { padding-right: var(--space-sm); }
  }
</style>
