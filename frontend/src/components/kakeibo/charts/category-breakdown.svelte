<script lang="ts">
  import { ArrowDown, ArrowDownUp } from "@lucide/svelte";
  import { decimalToNumber, formatCNY } from "@/lib/format";
  import type { CategoryAggregate, Direction } from "@/lib/types";
  import { cn } from "@/lib/utils";
  import CategoryBarChart from "./category-bar-chart.svelte";
  import DonutChart from "./donut-chart.svelte";

  let { direction, items, total, monthly = false, onSelect }: {
    direction: Direction;
    items: CategoryAggregate[];
    total: string;
    monthly?: boolean;
    onSelect: (category: CategoryAggregate) => void;
  } = $props();

  let highlightedId = $state<number | null>(null);
  let byAmount = $state(false);
  const title = $derived(direction === "income" ? "收入分类" : "支出分类");
  const ordered = $derived([...items].sort((a, b) => {
    const diff = byAmount ? decimalToNumber(b.amountCny) - decimalToNumber(a.amountCny) : 0;
    return diff || a.sortOrder - b.sortOrder;
  }));
  const peak = $derived(items.reduce((max, item) => Math.max(max, decimalToNumber(item.amountCny)), 0));
</script>

<section class="almanac-sheet min-w-0">
  <div class="almanac-rule-firm flex flex-wrap items-baseline justify-between gap-2 px-4 py-3.5 sm:px-6">
    <h2 class="text-base">{title}</h2>
    <span class={cn("num text-sm font-medium", direction === "income" && "text-success-muted")}>
      {formatCNY(total)}
    </span>
  </div>

  {#if !items.length || peak === 0}
    <p class="px-4 py-6 text-center text-sm text-muted-foreground">
      {monthly ? "当月" : "本年"}暂无{direction === "income" ? "收入" : "支出"}记录
    </p>
  {:else if !monthly}
    <DonutChart {title} {items} bind:highlightedId {onSelect} />
  {/if}

  {#if items.length && (!monthly || peak > 0)}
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
      <tbody class="divide-y divide-border" data-bars={monthly && peak > 0}>
        {#each ordered as cat (cat.categoryId)}
          <tr
            class={cn(
              "surface-transition relative hover:bg-surface-subtle/60",
              highlightedId === cat.categoryId && "bg-surface-subtle",
              !cat.count && "text-muted-foreground"
            )}
            onmouseenter={() => (highlightedId = cat.categoryId)}
            onmouseleave={() => (highlightedId = null)}
          >
            <td>
              <button
                type="button"
                class="row-link flex items-center gap-1.5 text-left font-medium"
                onfocus={() => (highlightedId = cat.categoryId)}
                onblur={() => (highlightedId = null)}
                onclick={() => onSelect(cat)}
              >
                {#if !monthly}
                  <span class="size-2 shrink-0" style:background-color={cat.color || "var(--color-ink)"} aria-hidden="true"></span>
                {/if}
                {#if cat.emoji}<span aria-hidden="true">{cat.emoji}</span>{/if}
                <span class="[overflow-wrap:anywhere]">{cat.name}</span>
                <span class="mobile-count num shrink-0 text-xs font-normal text-muted-foreground">{cat.count} 笔</span>
              </button>
              {#if monthly && peak > 0}
                <div class="bar"><CategoryBarChart amount={cat.amountCny} {peak} color={cat.color} /></div>
              {/if}
            </td>
            <td class="count num text-xs text-muted-foreground">{cat.count}</td>
            <td class="num text-xs text-muted-foreground">{cat.percentage}%</td>
            <td class="num font-medium">{formatCNY(cat.amountCny)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</section>

<style>
  section {
    --inset: var(--space-md);
    container-type: inline-size;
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
  tbody[data-bars="true"] td {
    padding-block: var(--space-sm) var(--space-lg);
  }
  .bar {
    position: absolute;
    inset-inline: var(--inset);
    bottom: var(--space-sm);
    pointer-events: none;
  }
  @media (width >= 40rem) {
    section { --inset: var(--space-lg); }
  }
  @container (width < 26rem) {
    .count { display: none; }
    .mobile-count { display: block; }
    td:last-child { font-size: var(--text-xs); }
  }
</style>
