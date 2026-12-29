<script lang="ts">
  import { ChevronRight } from "@lucide/svelte";
  import { decimalToNumber, formatCNY, isNegativeDecimal, maxCNYLength } from "@/lib/format";
  import type { Direction, MonthlyAnalytics, YearlyAnalytics } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let { data, onSelect }: {
    data: MonthlyAnalytics | YearlyAnalytics;
    onSelect: (direction: Direction) => void;
  } = $props();

  const monthly = $derived("month" in data);
  const negative = $derived(isNegativeDecimal(data.balanceCny));
  const savingsRate = $derived("savingsRate" in data ? data.savingsRate : null);
  const figures = $derived([
    { direction: "income", label: "收入", total: data.incomeCny, categories: data.incomeCategories },
    { direction: "expense", label: "支出", total: data.expenseCny, categories: data.expenseCategories }
  ] as const);
</script>

<div
  class="grid divide-y divide-border sm:grid-cols-3 sm:divide-x sm:divide-y-0"
  style:--amount-chars={maxCNYLength(data.incomeCny, data.expenseCny, data.balanceCny)}
>
  {#each figures as figure (figure.direction)}
    <button
      type="button"
      class="metric surface-transition focus-ring-inset text-left hover:bg-surface-subtle/60"
      onclick={() => onSelect(figure.direction)}
    >
      <span class="flex items-center gap-1 font-body text-sm font-medium text-muted-foreground">
        {monthly ? "当月" : "本年"}{figure.label}
        <ChevronRight class="size-3.5" aria-hidden="true" />
      </span>
      <span class={cn("ledger-total num", figure.direction === "income" && "text-success-muted")}>
        {formatCNY(figure.total)}
      </span>
      <span class="caption">
        <span class="num">{figure.categories.filter((cat) => decimalToNumber(cat.amountCny) > 0).length}</span> 个分类
      </span>
    </button>
  {/each}

  <div class={cn("metric", negative && "surface-status-destructive")}>
    <span class={cn("font-body text-sm font-medium", !negative && "text-muted-foreground")}>
      {monthly ? "当月" : "年度"}结余
    </span>
    <span class="ledger-total num">{formatCNY(data.balanceCny)}</span>
    <span class="caption">
      {#if savingsRate != null}
        <span class={negative ? "text-destructive-muted" : "text-success-muted"}>
          结余率 <span class="num inline-block">{savingsRate}%</span>
        </span>
      {:else}
        {#if negative}
          <span class="hidden sm:inline">收入 − 支出，</span>已超支
        {:else}
          收入 − 支出<span class="hidden sm:inline">，负数表示超支</span>
        {/if}
      {/if}
    </span>
  </div>
</div>

<style>
  .metric {
    container-type: inline-size;
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--space-3xs) var(--space-xs);
    min-width: 0;
    padding: 0.625rem var(--space-md);
  }

  .ledger-total {
    grid-area: 1 / 2 / 3 / 3;
    align-self: center;
  }

  .caption {
    color: var(--color-muted);
    font-size: var(--text-xs);
    overflow-wrap: anywhere;
  }

  @media (width >= 40rem) {
    .metric {
      grid-template-columns: minmax(0, 1fr);
      align-content: start;
      gap: var(--space-xs);
      padding: var(--space-lg) clamp(var(--space-sm), 2vw, var(--space-lg));
    }

    .ledger-total {
      grid-area: auto;
    }

    .caption {
      font-size: var(--text-sm);
    }
  }
</style>
