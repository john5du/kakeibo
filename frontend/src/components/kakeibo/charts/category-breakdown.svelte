<script lang="ts">
  import { ArrowDown, ArrowDownUp, ChartColumnDecreasing, ChartPie, LayoutDashboard } from "@lucide/svelte";
  import RollingNumber from "@/components/ui/rolling-number.svelte";
  import type { ExpenseChartMode } from "@/lib/analytics";
  import { decimalToNumber, formatCNY } from "@/lib/format";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import type { CategoryAggregate } from "@/lib/types";
  import { cn } from "@/lib/utils";
  import ParetoBarChart from "./pareto-bar-chart.svelte";
  import RoseChart from "./rose-chart.svelte";
  import TreemapChart from "./treemap-chart.svelte";

  let { items, total, monthly = false, chartMode = $bindable<ExpenseChartMode>("treemap"), onSelect }: {
    items: CategoryAggregate[];
    total: string;
    monthly?: boolean;
    chartMode?: ExpenseChartMode;
    onSelect: (category: CategoryAggregate) => void;
  } = $props();

  let highlightedId = $state<number | null>(null);
  let byAmount = $state(false);
  const title = "支出分类";
  const ordered = $derived([...items].sort((a, b) => {
    const diff = byAmount ? decimalToNumber(b.amountCny) - decimalToNumber(a.amountCny) : 0;
    return diff || a.sortOrder - b.sortOrder;
  }));
  const peak = $derived(items.reduce((max, item) => Math.max(max, decimalToNumber(item.amountCny)), 0));
  const showChart = $derived(items.length > 0 && peak > 0);

  function setMode(next: ExpenseChartMode) {
    if (chartMode === next) return;
    highlightedId = null;
    chartMode = next;
  }
</script>

{#snippet categoryTable()}
  <table class="w-full border-collapse text-left text-sm" aria-label={`${title}汇总`}>
    <thead>
      <tr class="border-b border-rule-2 bg-surface-subtle/50 text-muted-foreground">
        <th scope="col">分类</th>
        <th scope="col" class="count">笔数</th>
        <th scope="col">占比</th>
        <th scope="col" aria-sort={byAmount ? "descending" : "none"}>
          <button
            type="button"
            class="focus-ring-inset inline-flex h-10 items-center gap-1 hover:text-foreground"
            title={byAmount ? "恢复分类顺序" : "按金额从高到低排列"}
            aria-label={byAmount ? "金额，恢复分类顺序" : "金额，按金额从高到低排列"}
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
      {#each ordered as cat (cat.categoryId)}
        <tr
          class={cn(
            "surface-transition relative hover:bg-surface-subtle/60",
            showChart && highlightedId === cat.categoryId && "bg-surface-subtle",
            !cat.count && "text-muted-foreground"
          )}
          onmouseenter={() => {
            if (showChart) highlightedId = cat.categoryId;
          }}
          onmouseleave={() => {
            if (showChart) highlightedId = null;
          }}
        >
          <td>
            <button
              type="button"
              class="row-link flex items-center gap-1.5 text-left font-medium"
              onfocus={() => {
                if (showChart) highlightedId = cat.categoryId;
              }}
              onblur={() => {
                if (showChart) highlightedId = null;
              }}
              onclick={() => onSelect(cat)}
            >
              {#if showChart}
                <span
                  class={cn("size-2 shrink-0", !cat.count && "opacity-35")}
                  style:background-color={cat.color || "var(--color-ink)"}
                  aria-hidden="true"
                ></span>
              {/if}
              <span class="min-w-0 [overflow-wrap:anywhere]">
                {#if cat.emoji}<span aria-hidden="true">{cat.emoji}</span> {/if}{cat.name}
              </span>
              <span class="mobile-count num shrink-0 text-xs font-normal text-muted-foreground">{cat.count} 笔</span>
            </button>
          </td>
          <td class="count num text-xs text-muted-foreground">{cat.count}</td>
          <td class="num text-xs text-muted-foreground">{cat.percentage}%</td>
          <td class="num font-medium">{formatCNY(cat.amountCny)}</td>
        </tr>
      {/each}
    </tbody>
  </table>
{/snippet}

<section class="almanac-sheet min-w-0">
  <div class="almanac-rule-firm flex flex-col sm:min-h-[3.25rem] sm:flex-row sm:items-center sm:justify-between sm:px-6">
    <div class="flex min-h-11 min-w-0 items-center gap-2 px-4 py-2 sm:min-h-0 sm:gap-2.5 sm:px-0 sm:py-0">
      <h2 class="text-base">{title}</h2>
      <span class="num text-sm font-medium"><RollingNumber value={formatCNY(total)} /></span>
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
        {@render categoryTable()}
      </div>
    {/if}
  {:else}
    <div class="lg:grid lg:grid-cols-[minmax(0,11fr)_minmax(0,9fr)] lg:divide-x lg:divide-border">
      <div class="flex min-w-0 flex-col border-b border-border lg:border-b-0">
        {#key chartMode}
          <div class="almanac-enter flex flex-1 flex-col">
            {#if chartMode === "bar"}
              <ParetoBarChart {title} {items} bind:highlightedId {onSelect} />
            {:else if chartMode === "pie"}
              <RoseChart {title} {items} bind:highlightedId {onSelect} />
            {:else}
              <TreemapChart {title} {items} bind:highlightedId {onSelect} />
            {/if}
          </div>
        {/key}
      </div>
      <div class="table-pane min-w-0">
        {@render categoryTable()}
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
    .count { display: none; }
    .mobile-count { display: block; }
    td:last-child { font-size: 0.8125rem; }
  }
  @container (width < 21rem) {
    .row-link { column-gap: var(--space-2xs); }
    td:last-child { font-size: var(--text-xs); }
    :is(th, td):first-child { padding-left: var(--space-sm); }
    :is(th, td):last-child { padding-right: var(--space-sm); }
  }
</style>
