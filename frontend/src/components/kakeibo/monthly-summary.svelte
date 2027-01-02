<script lang="ts">
  import { CalendarDays } from "@lucide/svelte";
  import { isFutureLedgerMonth } from "@/lib/analytics";
  import { formatCNY, isNegativeDecimal, ledgerToday, maxCNYLength } from "@/lib/format";
  import type { MonthAggregate, YearlyAnalytics } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let { data, onSelect }: { data: YearlyAnalytics; onSelect: (month: number) => void } = $props();
  const today = ledgerToday();
  const longAmounts = $derived([data, ...data.months].some((row) =>
    maxCNYLength(row.incomeCny, row.expenseCny, row.balanceCny) > 13
  ));
</script>

{#snippet amounts(row: MonthAggregate | YearlyAnalytics)}
  <td class="num text-success-muted">{formatCNY(row.incomeCny)}</td>
  <td class="num max-md:font-semibold max-md:text-primary-signal">{formatCNY(row.expenseCny)}</td>
  <td class={cn("num md:font-medium", isNegativeDecimal(row.balanceCny) && "text-destructive-muted")}>
    {formatCNY(row.balanceCny)}
  </td>
  <td class="num text-xs text-muted-foreground">{"count" in row ? row.count : row.transactionCount}</td>
{/snippet}

<section class="almanac-sheet">
  <div class="almanac-rule-firm sheet-heading flex items-center justify-between gap-2 px-4 py-3.5 sm:px-6">
    <h2 class="text-base">月度账单汇总</h2>
    <span class="flex items-center gap-1.5 text-sm text-muted-foreground max-md:text-xs">
      <CalendarDays class="size-4" aria-hidden="true" />选择月份查看明细
    </span>
  </div>
  <table class="w-full border-collapse text-right text-sm" aria-label="月度账单汇总" data-long={longAmounts}>
    <thead class="border-b border-rule-2 bg-surface-subtle/50 text-muted-foreground">
      <tr>
        <th scope="col">月份</th>
        <th scope="col">收入</th>
        <th scope="col">支出</th>
        <th scope="col">结余</th>
        <th scope="col">笔数</th>
      </tr>
    </thead>
    <tbody class="divide-y divide-border">
      {#each data.months as row (row.month)}
        {const future = $derived(isFutureLedgerMonth(data.year, row.month, today))}
        <tr class={cn("surface-transition relative", future ? "opacity-55 text-muted-foreground" : "hover:bg-surface-subtle/60")}>
          <th scope="row">
            <button
              type="button"
              disabled={future}
              onclick={() => onSelect(row.month)}
              class="row-link whitespace-nowrap font-display font-medium disabled:cursor-default"
            >
              {row.month} 月
            </button>
          </th>
          {@render amounts(row)}
        </tr>
      {/each}
    </tbody>
    <tfoot class="border-t border-border bg-surface-subtle/70 font-semibold md:border-t-2 md:border-rule-strong">
      <tr>
        <th scope="row" class="font-display font-semibold">全年合计</th>
        {@render amounts(data)}
      </tr>
    </tfoot>
  </table>
</section>

<style>
  th { font-weight: 500; }
  th:first-child { text-align: left; }
  @media (width >= 48rem) {
    :is(th, td) {
      padding: var(--space-sm) clamp(var(--space-xs), 1.5vw, var(--space-lg));
      white-space: nowrap;
    }
    th:first-child { padding-left: var(--space-lg); }
    :is(th, td):last-child { padding-right: var(--space-lg); }
  }
  @media (width < 48rem) {
    table, tbody, tfoot {
      display: block;
    }
    thead {
      position: absolute;
      clip-path: inset(50%);
    }
    tr {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr) auto;
      align-items: center;
      gap: var(--space-2xs) var(--space-xs);
      padding: var(--space-sm) var(--space-md);
    }
    td {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      justify-content: flex-end;
      column-gap: var(--space-2xs);
      font-size: var(--text-xs);
      white-space: normal;
      overflow-wrap: anywhere;
    }
    td::before {
      color: var(--color-muted);
      font-family: var(--font-body);
      font-weight: 400;
    }
    th:first-child { grid-area: 1 / 1; }
    td:nth-child(2) {
      grid-area: 2 / 1 / 3 / 3;
      justify-content: flex-start;
    }
    td:nth-child(2)::before { content: "收入"; }
    td:nth-child(3) {
      grid-area: 1 / 3;
      font-size: var(--text-sm);
    }
    td:nth-child(3)::before { content: "支出"; }
    td:nth-child(4) { grid-area: 2 / 3; }
    td:nth-child(4)::before { content: "结余"; }
    td:last-child {
      grid-area: 1 / 2;
      justify-self: start;
      margin-left: 0;
      pointer-events: none;
    }
    td:last-child::after { content: "笔"; }
  }
  @media (width < 28rem) {
    table[data-long="true"] td:nth-child(2),
    table[data-long="true"] td:nth-child(4) {
      grid-column: 1 / -1;
      justify-content: space-between;
    }
    table[data-long="true"] td:nth-child(4) { grid-row: 3; }
    table[data-long="true"] td:nth-child(3) { font-size: var(--text-xs); }
  }
  @media (width < 24rem) {
    tr { padding-inline: var(--space-sm); }
    td:nth-child(3) { font-size: var(--text-xs); }
  }
</style>
