<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { Plus } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import TransactionDialog from "@/components/kakeibo/dialogs/transaction-dialog.svelte";
  import LedgerEntry from "@/components/kakeibo/ledger-entry.svelte";
  import Pagination from "@/components/kakeibo/pagination.svelte";
  import TransactionsFilterBar from "@/components/kakeibo/transactions/transactions-filter-bar.svelte";
  import { Button } from "@/components/ui/button";
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
  import {
    deleteTransaction,
    downloadTransactionsCSV,
    fetchTransactions,
    isAbortError
  } from "@/lib/api";
  import { foreignCurrencies } from "@/lib/entry";
  import {
    formatCNY,
    formatForeign,
    formatShortDateTime,
    isNegativeDecimal,
    ledgerToday,
    maxCNYLength
  } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import {
    buildTransactionFilterParams,
    defaultTransactionFilterState,
    groupTransactionsByMonth,
    readTransactionFiltersFromSearch,
    serializeTransactionFiltersToSearch,
    type SourceFilter,
    type TimeMode
  } from "@/lib/transactions-filter";
  import { getCachedTransactions, setCachedTransactions } from "@/lib/view-cache";
  import type {
    Account,
    Category,
    CurrencySummary,
    Transaction,
    TransactionDrilldown,
    TransactionFilterParams,
    TransactionListResult
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    categories,
    accounts,
    availableYears = [],
    drilldown = null,
    refreshSignal = 0,
    onDataChanged,
    onOpenTrip
  }: {
    categories: Category[];
    accounts: Account[];
    availableYears?: number[];
    drilldown?: TransactionDrilldown | null;
    refreshSignal?: number;
    onDataChanged: () => void;
    onOpenTrip: (tripId: number) => void;
  } = $props();

  const defaultYear = String(ledgerToday().year);
  const initialFilters =
    typeof window === "undefined"
      ? defaultTransactionFilterState(defaultYear)
      : readTransactionFiltersFromSearch(window.location.search, defaultYear);
  const initialResult = untrack(() =>
    drilldown ? null : getCachedTransactions(buildTransactionFilterParams(initialFilters))
  );

  let timeMode = $state<TimeMode>(initialFilters.timeMode);
  let filterYear = $state<string>(initialFilters.filterYear);
  let filterMonth = $state<string>(initialFilters.filterMonth);
  let startDate = $state<string>(initialFilters.startDate);
  let endDate = $state<string>(initialFilters.endDate);
  let filterDirection = $state<string>(initialFilters.filterDirection);
  let filterCategoryId = $state<string>(initialFilters.filterCategoryId);
  let filterAccountId = $state<string>(initialFilters.filterAccountId);
  let filterCurrency = $state<string>(initialFilters.filterCurrency);
  let filterSource = $state<SourceFilter>(initialFilters.filterSource);
  let searchInput = $state<string>(initialFilters.q);
  let appliedQuery = $state<string>(initialFilters.q);
  let page = $state<number>(initialFilters.page);

  let loading = $state(!initialResult);
  let error = $state<string | null>(null);
  let result = $state<TransactionListResult | null>(initialResult);
  let resultCurrency = $state<string>(initialResult ? initialFilters.filterCurrency : "all");
  let seenForeignCurrencies = $state<string[]>(
    (initialResult?.summary.foreignSummaries ?? [])
      .map((fs) => fs.currency.trim().toUpperCase())
      .filter((c) => c && c !== "CNY")
  );
  let exporting = $state(false);
  let filtersOpen = $state(false);
  let requestSeq = 0;
  let activeController: AbortController | null = null;

  // Dialog states
  let dialogOpen = $state(false);
  let editingTx = $state<Transaction | null>(null);
  let deletingTx = $state<Transaction | null>(null);
  let deleteConfirmOpen = $state(false);
  let deletingBusy = $state(false);

  // Consume external drilldown whenever a new drilldown object arrives.
  let lastDrilldownRef: TransactionDrilldown | null = null;
  $effect(() => {
    if (drilldown && drilldown !== lastDrilldownRef) {
      lastDrilldownRef = drilldown;
      if (drilldown.date) {
        timeMode = "range";
      } else if (drilldown.year) {
        timeMode = "ym";
        filterYear = String(drilldown.year);
        filterMonth = drilldown.month ? String(drilldown.month) : "all";
      } else {
        timeMode = "all";
        filterYear = "all";
        filterMonth = "all";
      }
      startDate = drilldown.date ?? "";
      endDate = drilldown.date ?? "";
      filterDirection = drilldown.direction ?? "all";
      filterCategoryId = drilldown.categoryId ? String(drilldown.categoryId) : "all";
      filterAccountId = drilldown.accountId ? String(drilldown.accountId) : "all";
      filterCurrency = "all";
      filterSource = drilldown.sourceType ?? "all";
      searchInput = "";
      appliedQuery = "";
      page = 1;
    }
  });

  // Sync active filters & page into URL query parameters
  $effect(() => {
    if (typeof window === "undefined") return;
    const nextSearch = serializeTransactionFiltersToSearch({
      timeMode,
      filterYear,
      filterMonth,
      startDate,
      endDate,
      filterDirection,
      filterCategoryId,
      filterAccountId,
      filterCurrency,
      filterSource,
      q: appliedQuery,
      page
    });
    if (window.location.search !== nextSearch) {
      window.history.replaceState(null, "", `${window.location.pathname}${nextSearch}`);
    }
  });

  onMount(() => {
    const onPopState = () => {
      const p = new URLSearchParams(window.location.search);
      if (p.get("view") !== "transactions") return;
      const next = readTransactionFiltersFromSearch(window.location.search, String(ledgerToday().year));
      timeMode = next.timeMode;
      filterYear = next.filterYear;
      filterMonth = next.filterMonth;
      startDate = next.startDate;
      endDate = next.endDate;
      filterDirection = next.filterDirection;
      filterCategoryId = next.filterCategoryId;
      filterAccountId = next.filterAccountId;
      filterCurrency = next.filterCurrency;
      filterSource = next.filterSource;
      searchInput = next.q;
      appliedQuery = next.q;
      page = next.page;
    };
    window.addEventListener("popstate", onPopState);
    return () => window.removeEventListener("popstate", onPopState);
  });

  // Debounce keyword search input
  $effect(() => {
    const val = searchInput.trim();
    const timer = window.setTimeout(() => {
      if (appliedQuery !== val) {
        appliedQuery = val;
        page = 1;
      }
    }, 260);
    return () => window.clearTimeout(timer);
  });

  const yearOptions = $derived.by(() => {
    const currentYear = ledgerToday().year;
    const set = new Set<number>([currentYear, ...availableYears]);
    const selectedNum = Number(filterYear);
    if (Number.isFinite(selectedNum) && selectedNum >= 1970) {
      set.add(selectedNum);
    }
    return [...set].sort((a, b) => b - a);
  });

  const currencyFilterOptions = $derived(
    foreignCurrencies(accounts, ...seenForeignCurrencies, filterCurrency === "all" || filterCurrency === "foreign" ? "" : filterCurrency)
  );

  const isForeignCurrencyResult = $derived(
    resultCurrency !== "all" && resultCurrency.toUpperCase() !== "CNY"
  );

  const activeForeignSummaries = $derived.by<CurrencySummary[]>(() => {
    if (!result || !isForeignCurrencyResult) return [];
    const list = result.summary.foreignSummaries ?? [];
    if (list.length > 0) return list;
    if (resultCurrency !== "foreign") {
      return [
        {
          currency: resultCurrency.toUpperCase(),
          income: "0.00",
          expense: "0.00",
          net: "0.00",
          count: 0
        }
      ];
    }
    return [];
  });

  const currentFilterParams = $derived.by<TransactionFilterParams>(() =>
    buildTransactionFilterParams({
      page,
      timeMode,
      filterYear,
      filterMonth,
      startDate,
      endDate,
      filterDirection,
      filterCategoryId,
      filterAccountId,
      filterCurrency,
      filterSource,
      q: appliedQuery
    })
  );

  const invalidRange = $derived(
    timeMode === "range" && Boolean(startDate && endDate && startDate > endDate)
  );

  const hasActiveFilters = $derived(
    filterDirection !== "all" ||
      filterCategoryId !== "all" ||
      filterAccountId !== "all" ||
      filterCurrency !== "all" ||
      filterSource !== "all" ||
      Boolean(appliedQuery) ||
      timeMode !== "ym" ||
      filterMonth !== "all" ||
      filterYear !== String(ledgerToday().year)
  );

  const groupedItems = $derived(groupTransactionsByMonth(result?.items ?? []));

  const totalPages = $derived(
    result ? Math.max(1, Math.ceil(result.total / result.pageSize)) : 1
  );

  function recordSeenCurrencies(next: TransactionListResult) {
    const incoming = (next.summary.foreignSummaries ?? [])
      .map((fs) => fs.currency.trim().toUpperCase())
      .filter((c) => c && c !== "CNY");
    if (incoming.length === 0) return;
    const current = untrack(() => seenForeignCurrencies);
    const missing = incoming.filter((c) => !current.includes(c));
    if (missing.length > 0) {
      seenForeignCurrencies = [...current, ...missing];
    }
  }

  async function loadTransactions(params: TransactionFilterParams, signal?: AbortSignal) {
    activeController?.abort();
    const controller = signal ? null : new AbortController();
    activeController = controller;
    const effectiveSignal = signal ?? controller?.signal;
    const seq = ++requestSeq;
    const paramsCurrency = params.currency ?? "all";
    const cached = getCachedTransactions(params);
    if (cached) {
      result = cached;
      resultCurrency = paramsCurrency;
      recordSeenCurrencies(cached);
      loading = false;
    } else {
      result = null;
      loading = true;
    }
    error = null;
    try {
      const next = await fetchTransactions(params, effectiveSignal);
      if (seq !== requestSeq || effectiveSignal?.aborted) return;
      setCachedTransactions(params, next);
      result = next;
      resultCurrency = paramsCurrency;
      recordSeenCurrencies(next);
    } catch (err) {
      if (seq !== requestSeq || isAbortError(err)) return;
      error = err instanceof Error ? err.message : "加载交易流水失败";
    } finally {
      if (seq === requestSeq) {
        loading = false;
      }
      if (activeController === controller) {
        activeController = null;
      }
    }
  }

  $effect(() => {
    const params = currentFilterParams;
    void refreshSignal;
    if (invalidRange) {
      // Invalidate an earlier request so stale amounts cannot replace the date warning.
      activeController?.abort();
      activeController = null;
      requestSeq++;
      result = null;
      error = null;
      loading = false;
      return;
    }
    const controller = new AbortController();
    void loadTransactions(params, controller.signal);
    return () => {
      controller.abort();
    };
  });

  function resetFilters() {
    timeMode = "ym";
    filterYear = String(ledgerToday().year);
    filterMonth = "all";
    startDate = "";
    endDate = "";
    filterDirection = "all";
    filterCategoryId = "all";
    filterAccountId = "all";
    filterCurrency = "all";
    filterSource = "all";
    searchInput = "";
    appliedQuery = "";
    page = 1;
  }

  function openCreateDialog() {
    editingTx = null;
    dialogOpen = true;
  }

  function openEditDialog(tx: Transaction) {
    if (tx.sourceType === "trip_settlement") {
      emitToast({
        level: "info",
        message: "旅行结账汇总流水受保护，请前往对应旅行详情页重新结账或撤销结账。"
      });
      if (tx.tripId) onOpenTrip(tx.tripId);
      return;
    }
    editingTx = tx;
    dialogOpen = true;
  }

  function requestDelete(tx: Transaction) {
    if (tx.sourceType === "trip_settlement") {
      emitToast({
        level: "info",
        message: "旅行结账流水不可直接删除，请前往对应旅行详情页执行「撤销结账」。"
      });
      return;
    }
    deletingTx = tx;
    deleteConfirmOpen = true;
  }

  async function confirmDelete() {
    if (!deletingTx) return;
    deletingBusy = true;
    try {
      await deleteTransaction(deletingTx.id);
      emitToast({ level: "success", message: "流水已删除" });
      deleteConfirmOpen = false;
      deletingTx = null;
      onDataChanged();
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "删除流水失败"
      });
    } finally {
      deletingBusy = false;
    }
  }

  async function handleExportCSV() {
    exporting = true;
    try {
      const filename = await downloadTransactionsCSV(currentFilterParams);
      emitToast({ level: "success", message: `已导出 ${filename}` });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "导出 CSV 失败"
      });
    } finally {
      exporting = false;
    }
  }

  function changePage(next: number) {
    page = next;
    window.scrollTo({ top: 0, behavior: "instant" });
  }
</script>

<section class="space-y-4 sm:space-y-5">
  <h1 class="sr-only">交易流水</h1>

  <div class="almanac-enter" style:--stagger={0}>
    <TransactionsFilterBar
      bind:searchInput
      bind:filtersOpen
      bind:timeMode
      bind:filterYear
      bind:filterMonth
      bind:startDate
      bind:endDate
      bind:filterDirection
      bind:filterCategoryId
      bind:filterAccountId
      bind:filterCurrency
      bind:filterSource
      bind:page
      {categories}
      {accounts}
      {yearOptions}
      {currencyFilterOptions}
      {invalidRange}
      {hasActiveFilters}
      {result}
      {activeForeignSummaries}
      {loading}
      {exporting}
      onExportCSV={handleExportCSV}
      onReset={resetFilters}
    />
  </div>

  <!-- Grouped Ledger Sheets -->
  {#if loading && !result}
    <div role="status" aria-label="正在加载交易流水" class="almanac-sheet divide-y divide-border">
      {#each [1, 2, 3, 4, 5, 6] as row (row)}
        <div class="flex items-center justify-between gap-4 px-5 py-3.5">
          <div class="flex min-w-0 flex-col gap-2 sm:flex-row sm:items-center sm:gap-4">
            <div class="almanac-skeleton h-4 w-24"></div>
            <div class="almanac-skeleton h-4 w-36"></div>
          </div>
          <div class="almanac-skeleton h-4 w-20"></div>
        </div>
      {/each}
    </div>
  {:else if error}
    <ErrorPanel {error} title="加载交易流水失败" reset={() => loadTransactions(currentFilterParams)} />
  {:else if result && groupedItems.length === 0}
    <div class="almanac-sheet flex flex-col items-center justify-center gap-3 px-6 py-14 text-center">
      <p class="font-display text-base font-semibold text-foreground">
        {hasActiveFilters ? "没有符合筛选条件的流水" : "今年还没有流水"}
      </p>
      <p class="text-sm text-muted-foreground">
        {hasActiveFilters ? "试试其他关键词，或重置筛选条件。" : "可以切换年份查看历史账单，或记下第一笔收支。"}
      </p>
      <div class="flex items-center gap-2 pt-1">
        {#if hasActiveFilters}
          <Button type="button" variant="secondary" size="sm" onclick={resetFilters}>
            重置筛选
          </Button>
        {/if}
        <Button type="button" variant="outline" size="sm" onclick={openCreateDialog}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>记一笔</span>
        </Button>
      </div>
    </div>
  {:else if result}
    <div class="almanac-enter space-y-5" style:--stagger={1}>
      {#each groupedItems as group (group.key)}
        <div class="almanac-sheet overflow-hidden">
          <!-- Month Group Header -->
          <div class="almanac-rule-firm bg-surface-subtle/60 px-4 py-3 sm:px-6">
            <div class="flex flex-wrap items-baseline justify-between gap-2">
              <div class="flex items-baseline gap-2.5">
                <h2 class="font-display text-base font-semibold text-foreground">{group.label}</h2>
                <span class="num font-mono text-xs text-muted-foreground">{totalPages > 1 ? "本页 " : ""}{group.items.length} 笔</span>
              </div>
              <div
                class="month-totals flex flex-wrap items-center gap-x-3 gap-y-1 text-xs sm:gap-x-4 sm:text-sm"
                data-long={maxCNYLength(group.incomeCny, group.expenseCny, group.balanceCny) > 11}
              >
                <span class="font-body text-muted-foreground">
                  收入 <span class="num font-mono font-medium text-success-muted">{formatCNY(group.incomeCny)}</span>
                </span>
                <span class="font-body text-muted-foreground">
                  支出 <span class="num font-mono font-medium text-foreground">{formatCNY(group.expenseCny)}</span>
                </span>
                <span class="font-body text-muted-foreground">
                  结余
                  <span
                    class={cn(
                      "num font-mono font-medium",
                      isNegativeDecimal(group.balanceCny) ? "text-destructive-muted" : "text-foreground"
                    )}
                  >
                    {formatCNY(group.balanceCny)}
                  </span>
                </span>
              </div>
            </div>
            {#if isForeignCurrencyResult && group.foreignSummaries.length > 0}
              <div class="mt-2 space-y-1 border-t border-border/60 pt-2">
                {#each group.foreignSummaries as fs (fs.currency)}
                  <div class="flex flex-wrap items-baseline justify-between gap-2 text-xs">
                    <span class="num font-mono font-medium text-info-muted">
                      {fs.currency}
                      {#if group.foreignSummaries.length > 1}
                        <span class="font-normal text-muted-foreground"> · {fs.count} 笔</span>
                      {/if}
                    </span>
                    <div class="flex flex-wrap items-center gap-4 max-sm:grid max-sm:w-full max-sm:gap-1 max-sm:[&>span]:flex max-sm:[&>span]:justify-between">
                      <span class="font-body text-muted-foreground">
                        收入 <span class="num font-mono font-medium text-info-muted">{formatForeign(fs.income, fs.currency)}</span>
                      </span>
                      <span class="font-body text-muted-foreground">
                        支出 <span class="num font-mono font-medium text-info-muted">{formatForeign(fs.expense, fs.currency)}</span>
                      </span>
                      <span class="font-body text-muted-foreground">
                        结余 <span class="num font-mono font-medium text-info-muted">{formatForeign(fs.net, fs.currency)}</span>
                      </span>
                    </div>
                  </div>
                {/each}
              </div>
            {/if}
          </div>

          <!-- Transaction Rows -->
          <div class="divide-y divide-border">
            {#each group.items as tx (tx.id)}
              <LedgerEntry
                entry={tx}
                onEdit={() => openEditDialog(tx)}
                onDelete={() => requestDelete(tx)}
                {onOpenTrip}
              />
            {/each}
          </div>
        </div>
      {/each}

      <!-- Pagination -->
      {#if result && totalPages > 1}
        <Pagination {result} {page} {totalPages} onChange={changePage} class="pt-4" />
      {/if}
    </div>
  {/if}
</section>

<TransactionDialog
  bind:open={dialogOpen}
  editing={editingTx}
  {categories}
  {accounts}
  defaultDirection={filterDirection === "income" ? "income" : "expense"}
  onSaved={() => onDataChanged()}
/>

<ConfirmDialog
  bind:open={deleteConfirmOpen}
  title="删除交易流水"
  description={deletingTx
    ? `确定要删除 ${formatShortDateTime(deletingTx.occurredAt)} 的「${deletingTx.categoryName ?? ""} ${formatCNY(deletingTx.amountCny)}」吗？${deletingTx.sourceType === "recurring" ? "删除后不会补记这笔流水，也不会影响后续自动记账。" : "删除后将无法恢复。"}`
    : "确定要删除这条流水吗？"}
  confirmLabel="确认删除"
  busy={deletingBusy}
  onConfirm={confirmDelete}
/>

<style>
  @media (width < 40rem) {
    .month-totals {
      display: grid;
      width: 100%;
      grid-template-columns: repeat(3, minmax(0, 1fr));
      gap: var(--space-xs);
      border-top: 1px solid color-mix(in oklab, var(--border) 60%, transparent);
      padding-top: var(--space-xs);
    }
    .month-totals > span {
      min-width: 0;
      overflow-wrap: anywhere;
    }
    .month-totals .num { display: block; }
    .month-totals > span:nth-child(2) { text-align: center; }
    .month-totals > span:last-child { text-align: right; }
  }
  @media (width < 32rem) {
    .month-totals[data-long="true"] {
      grid-template-columns: 1fr;
      row-gap: var(--space-2xs);
    }
    .month-totals[data-long="true"] > span { display: flex; justify-content: space-between; }
  }
</style>
