<script lang="ts">
  import { ChevronRight } from "@lucide/svelte";
  import { formatCNY, isNegativeDecimal, maxCNYLength } from "@/lib/format";
  import type { Direction, MonthlyAnalytics, YearlyAnalytics } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let { data, onSelect }: {
    data: MonthlyAnalytics | YearlyAnalytics;
    onSelect: (direction: Direction) => void;
  } = $props();

  const monthly = $derived("month" in data);
  const negative = $derived(isNegativeDecimal(data.balanceCny));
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
      class="ledger-metric surface-transition focus-ring-inset text-left hover:bg-surface-subtle/60"
      onclick={() => onSelect(figure.direction)}
    >
      <span class="flex items-center gap-1 font-body text-sm font-medium text-muted-foreground">
        {monthly ? "当月" : "本年"}{figure.label}
        <ChevronRight class="size-3.5" aria-hidden="true" />
      </span>
      <span class={cn("ledger-total num", figure.direction === "income" ? "text-success-muted" : "text-primary-signal")}>
        {formatCNY(figure.total)}
      </span>
      <span class="caption">
        <span class="num">{figure.categories.reduce((count, cat) => count + cat.count, 0)}</span> 笔，
        <span class="num">{figure.categories.filter((cat) => cat.count > 0).length}</span> 个分类
      </span>
    </button>
  {/each}

  <div class={cn("ledger-metric", negative && "surface-status-destructive")}>
    <span class={cn("font-body text-sm font-medium", !negative && "text-muted-foreground")}>
      {monthly ? "当月" : "年度"}结余
    </span>
    <span class="ledger-total num">{formatCNY(data.balanceCny)}</span>
    <span class="caption">
      {#if data.savingsRate != null}
        <span class={negative ? "text-destructive-muted" : "text-success-muted"}>
          结余率 <span class="num inline-block">{data.savingsRate}%</span>
        </span>
        {#if monthly}
          <span class="hidden lg:inline">{negative ? "，已超支" : "，结余 = 收入 − 支出"}</span>
        {/if}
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
  .caption {
    color: var(--color-muted);
    font-size: var(--text-xs);
    overflow-wrap: anywhere;
  }

  @media (width >= 40rem) {
    .caption {
      font-size: var(--text-sm);
    }
  }
</style>
