<script lang="ts">
  import { getAbortSignal, onMount, untrack } from "svelte";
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
    fetchTransactions
  } from "@/lib/api";
  import { foreignCurrencies } from "@/lib/entry";
  import { formatCNY, formatShortDateTime, ledgerToday } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import {
    buildTransactionFilterParams,
    defaultTransactionFilterState,
    groupTransactionsByMonth,
    readTransactionFiltersFromSearch,
    serializeTransactionFiltersToSearch,
    type TransactionFilterState
  } from "@/lib/transactions-filter";
  import { getCachedTransactions, setCachedTransactions } from "@/lib/view-cache";
  import type {
    Account,
    Category,
    CurrencySummary,
    Transaction,
    TransactionListResult
  } from "@/lib/types";

  let {
    categories,
    accounts,
    availableYears = [],
    refreshSignal = 0,
    onDataChanged,
    onOpenTrip
  }: {
    categories: Category[];
    accounts: Account[];
    availableYears?: number[];
    refreshSignal?: number;
    onDataChanged: () => void;
    onOpenTrip: (tripId: number) => void;
  } = $props();

  const initialFilters =
    typeof window === "undefined"
      ? defaultTransactionFilterState()
      : readTransactionFiltersFromSearch(window.location.search);
  const initialResult = getCachedTransactions(buildTransactionFilterParams(initialFilters));
  let filters = $state.raw(initialFilters);
  let searchInput = $state(initialFilters.q);
  let retry = $state(0);

  let loading = $state(!initialResult);
  let error = $state<string | null>(null);
  let result = $state<TransactionListResult | null>(initialResult);
  let resultCurrency = $state<string>(initialResult ? initialFilters.filterCurrency : "all");
  let seenForeignCurrencies = $state.raw<string[]>(
    (initialResult?.summary.foreignSummaries ?? [])
      .map((fs) => fs.currency.trim().toUpperCase())
      .filter((c) => c && c !== "CNY")
  );
  let exporting = $state(false);

  // Dialog states
  let dialogOpen = $state(false);
  let editingTx = $state<Transaction | null>(null);
  let deletingTx = $state<Transaction | null>(null);
  let deleteConfirmOpen = $state(false);
  let deletingBusy = $state(false);

  $effect(() => {
    const search = serializeTransactionFiltersToSearch(filters);
    if (window.location.search !== search) {
      window.history.replaceState(null, "", search);
    }
  });

  function applyFilters(next: TransactionFilterState) {
    filters = next;
    searchInput = next.q;
  }

  function changeFilters(patch: Partial<TransactionFilterState>) {
    filters = { ...filters, ...patch, page: 1 };
  }

  onMount(() => {
    const onPopState = () => {
      const p = new URLSearchParams(window.location.search);
      if (p.get("view") !== "transactions") return;
      applyFilters(readTransactionFiltersFromSearch(window.location.search));
    };
    window.addEventListener("popstate", onPopState);
    return () => window.removeEventListener("popstate", onPopState);
  });

  // Debounce keyword search input
  $effect(() => {
    const val = searchInput.trim();
    if (val === filters.q) return;
    const timer = window.setTimeout(() => changeFilters({ q: val }), 260);
    return () => window.clearTimeout(timer);
  });

  const yearOptions = $derived.by(() => {
    const currentYear = ledgerToday().year;
    const set = new Set<number>([currentYear, ...availableYears]);
    const selectedNum = Number(filters.filterYear);
    if (Number.isFinite(selectedNum) && selectedNum >= 1970) {
      set.add(selectedNum);
    }
    return [...set].sort((a, b) => b - a);
  });

  const currencyFilterOptions = $derived(
    foreignCurrencies(accounts, ...seenForeignCurrencies,
      filters.filterCurrency === "all" || filters.filterCurrency === "foreign" ? "" : filters.filterCurrency)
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

  const currentFilterParams = $derived(buildTransactionFilterParams(filters));

  const invalidRange = $derived(
    filters.timeMode === "range" && Boolean(filters.startDate && filters.endDate && filters.startDate > filters.endDate)
  );

  const hasCustomTime = $derived.by(() => {
    const defaults = defaultTransactionFilterState();
    return filters.timeMode !== defaults.timeMode || filters.filterYear !== defaults.filterYear ||
      filters.filterMonth !== defaults.filterMonth;
  });

  const hasActiveFilters = $derived(
    filters.filterDirection !== "all" ||
      filters.filterCategoryId !== "all" ||
      filters.filterAccountId !== "all" ||
      filters.filterCurrency !== "all" ||
      filters.filterSource !== "all" ||
      Boolean(filters.q) ||
      hasCustomTime
  );

  const groupedItems = $derived(groupTransactionsByMonth(result?.items ?? []));

  function pageCount(list: TransactionListResult) {
    return Math.max(1, Math.ceil(list.total / list.pageSize));
  }
  const totalPages = $derived(result ? pageCount(result) : 1);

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

  $effect(() => {
    void refreshSignal;
    void retry;
    error = null;
    if (invalidRange) {
      result = null;
      loading = false;
      return;
    }

    const params = currentFilterParams;
    const signal = getAbortSignal();
    const cached = getCachedTransactions(params);
    result = cached;
    resultCurrency = params.currency ?? "all";
    if (cached) recordSeenCurrencies(cached);
    loading = !cached;
    fetchTransactions(params, signal).then((next) => {
      if (signal.aborted) return;
      // A deletion or stale bookmark can leave the user beyond the last page.
      const last = pageCount(next);
      if (next.page > last) {
        filters = { ...filters, page: last };
        return;
      }
      setCachedTransactions(params, next);
      result = next;
      recordSeenCurrencies(next);
    }).catch((err) => {
      if (!signal.aborted) error = err instanceof Error ? err.message : "加载交易流水失败";
    }).finally(() => {
      if (!signal.aborted) loading = false;
    });
  });

  function resetFilters() {
    applyFilters(defaultTransactionFilterState());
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
      if (result && result.page > 1 && result.items.length === 1 && result.items[0].id === deletingTx.id) {
        filters = { ...filters, page: result.page - 1 };
      }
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
    // Export the text already visible in the field, including during debounce.
    if (searchInput.trim() !== filters.q) changeFilters({ q: searchInput.trim() });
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
    filters = { ...filters, page: next };
    window.scrollTo({ top: 0, behavior: "instant" });
  }
</script>

<section class="space-y-4 sm:space-y-5">
  <h1 class="sr-only">交易流水</h1>

  <div class="almanac-enter" style:--stagger={0}>
    <TransactionsFilterBar
      bind:searchInput
      {filters}
      onChange={changeFilters}
      {categories}
      {accounts}
      {yearOptions}
      {currencyFilterOptions}
      {invalidRange}
      {hasCustomTime}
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
    <ErrorPanel {error} title="加载交易流水失败" reset={() => retry++} />
  {:else if result && groupedItems.length === 0}
    <div class="almanac-sheet flex flex-col items-center justify-center gap-3 px-6 py-14 text-center">
      <p class="font-display text-base font-semibold text-foreground">
        {hasActiveFilters ? "没有符合筛选条件的流水" : "本月还没有流水"}
      </p>
      <p class="text-sm text-muted-foreground">
        {hasActiveFilters ? "试试其他关键词，或重置筛选条件。" : "可以切换月份查看历史账单，或记下第一笔收支。"}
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
          <div class="almanac-rule-firm flex items-baseline gap-2.5 bg-surface-subtle/60 px-4 py-3 sm:px-6">
            <h2 class="font-display text-base font-semibold text-foreground">{group.label}</h2>
            <span class="num font-mono text-xs text-muted-foreground">{totalPages > 1 ? "本页 " : ""}{group.items.length} 笔</span>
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
        <Pagination {result} page={filters.page} {totalPages} onChange={changePage} class="pt-4" />
      {/if}
    </div>
  {/if}
</section>

<TransactionDialog
  bind:open={dialogOpen}
  editing={editingTx}
  {categories}
  {accounts}
  defaultDirection={filters.filterDirection === "income" ? "income" : "expense"}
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
