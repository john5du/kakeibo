<script lang="ts">
  import { onMount, untrack } from "svelte";
  import {
    Download,
    Plus,
    RotateCcw,
    Search,
    SlidersHorizontal
  } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import TransactionDialog from "@/components/kakeibo/dialogs/transaction-dialog.svelte";
  import LedgerEntry from "@/components/kakeibo/ledger-entry.svelte";
  import { Button } from "@/components/ui/button";
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
  import { Input } from "@/components/ui/input";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import {
    deleteTransaction,
    downloadTransactionsCSV,
    fetchTransactions
  } from "@/lib/api";
  import {
    formatCentsToDecimal,
    formatCNY,
    formatForeign,
    formatForeignUnitsToDecimal,
    formatImpliedRate,
    formatMonthGroupLabel,
    formatShortDateTime,
    getMonthGroupKey,
    isNegativeDecimal,
    ledgerToday,
    maxCNYLength,
    parseDecimalToCents,
    parseDecimalToForeignUnits
  } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import { getCachedTransactions, setCachedTransactions } from "@/lib/view-cache";
  import type {
    Account,
    Category,
    CurrencySummary,
    Transaction,
    TransactionDrilldown,
    TransactionFilterParams,
    TransactionListResult,
    TransactionSourceType
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  type TimeMode = "ym" | "range" | "all";
  type SourceFilter = TransactionSourceType | "all";
  const sources: Record<SourceFilter, string> = {
    all: "全部来源",
    recurring: "自动记账",
    normal: "普通流水",
    trip_settlement: "旅行结账"
  };

  function sourceFilter(value: string | null): SourceFilter {
    return value && Object.hasOwn(sources, value) ? value as SourceFilter : "all";
  }

  const MONTHS = Array.from({ length: 12 }, (_, idx) => idx + 1);
  const PAGE_SIZE = 50;
  const PRESET_CURRENCIES = ["USD", "HKD", "JPY", "EUR", "GBP", "SGD", "TWD", "KRW", "AUD", "CAD"];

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

  function readFiltersFromUrl() {
    const defaultYear = String(ledgerToday().year);
    if (typeof window === "undefined") {
      return {
        timeMode: "ym" as TimeMode,
        filterYear: defaultYear,
        filterMonth: "all",
        startDate: "",
        endDate: "",
        filterDirection: "all",
        filterCategoryId: "all",
        filterAccountId: "all",
        filterCurrency: "all",
        filterSource: "all" as SourceFilter,
        q: "",
        page: 1
      };
    }
    const p = new URLSearchParams(window.location.search);
    const rawMode = p.get("mode");
    const timeMode: TimeMode =
      rawMode === "range" || rawMode === "all" || rawMode === "ym" ? rawMode : "ym";
    const filterYear = p.get("year") || defaultYear;
    const filterMonth = p.get("month") || "all";
    const startDate = p.get("start") || "";
    const endDate = p.get("end") || "";
    const rawDir = p.get("dir");
    const filterDirection = rawDir === "expense" || rawDir === "income" ? rawDir : "all";
    const filterCategoryId = p.get("cat") || "all";
    const filterAccountId = p.get("acc") || "all";
    const rawCur = (p.get("cur") || "all").trim();
    const filterCurrency =
      rawCur === "" || rawCur.toLowerCase() === "all"
        ? "all"
        : rawCur.toLowerCase() === "foreign"
          ? "foreign"
          : rawCur.toUpperCase();
    const q = p.get("q") || "";
    const parsedPage = Number(p.get("page"));
    const page = Number.isFinite(parsedPage) && parsedPage >= 1 ? Math.floor(parsedPage) : 1;
    return {
      timeMode,
      filterYear,
      filterMonth,
      startDate,
      endDate,
      filterDirection,
      filterCategoryId,
      filterAccountId,
      filterCurrency,
      filterSource: sourceFilter(p.get("sourceType")),
      q,
      page
    };
  }

  function buildFilterParams(input: {
    page: number;
    timeMode: TimeMode;
    filterYear: string;
    filterMonth: string;
    startDate: string;
    endDate: string;
    filterDirection: string;
    filterCategoryId: string;
    filterAccountId: string;
    filterCurrency: string;
    filterSource: SourceFilter;
    appliedQuery: string;
  }): TransactionFilterParams {
    const params: TransactionFilterParams = {
      page: input.page,
      pageSize: PAGE_SIZE
    };
    if (input.timeMode === "ym") {
      if (input.filterYear !== "all") {
        params.year = Number(input.filterYear);
        if (input.filterMonth !== "all") {
          params.month = Number(input.filterMonth);
        }
      }
    } else if (input.timeMode === "range") {
      if (input.startDate) params.startDate = input.startDate;
      if (input.endDate) params.endDate = input.endDate;
    }
    if (input.filterDirection === "expense" || input.filterDirection === "income") {
      params.direction = input.filterDirection;
    }
    if (input.filterCategoryId !== "all") {
      params.categoryId = Number(input.filterCategoryId);
    }
    if (input.filterAccountId !== "all") {
      params.accountId = Number(input.filterAccountId);
    }
    if (input.filterCurrency !== "all") {
      params.currency = input.filterCurrency;
    }
    if (input.filterSource !== "all") params.sourceType = input.filterSource;
    if (input.appliedQuery) {
      params.q = input.appliedQuery;
    }
    return params;
  }

  const initialFilters = readFiltersFromUrl();
  const initialResult = untrack(() =>
    drilldown
      ? null
      : getCachedTransactions(
          buildFilterParams({
            page: initialFilters.page,
            timeMode: initialFilters.timeMode,
            filterYear: initialFilters.filterYear,
            filterMonth: initialFilters.filterMonth,
            startDate: initialFilters.startDate,
            endDate: initialFilters.endDate,
            filterDirection: initialFilters.filterDirection,
            filterCategoryId: initialFilters.filterCategoryId,
            filterAccountId: initialFilters.filterAccountId,
            filterCurrency: initialFilters.filterCurrency,
            filterSource: initialFilters.filterSource,
            appliedQuery: initialFilters.q
          })
        )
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
      if (drilldown.year) {
        timeMode = "ym";
        filterYear = String(drilldown.year);
        filterMonth = drilldown.month ? String(drilldown.month) : "all";
      } else {
        timeMode = "all";
        filterYear = "all";
        filterMonth = "all";
      }
      startDate = "";
      endDate = "";
      filterDirection = drilldown.direction ?? "all";
      filterCategoryId = drilldown.categoryId ? String(drilldown.categoryId) : "all";
      filterAccountId = drilldown.accountId ? String(drilldown.accountId) : "all";
      filterCurrency = "all";
      filterSource = "all";
      searchInput = "";
      appliedQuery = "";
      page = 1;
    }
  });

  // Sync active filters & page into URL query parameters
  $effect(() => {
    if (typeof window === "undefined") return;
    const params = new URLSearchParams();
    params.set("view", "transactions");
    if (timeMode !== "ym") params.set("mode", timeMode);
    if (timeMode === "ym") {
      params.set("year", filterYear);
      if (filterMonth !== "all") params.set("month", filterMonth);
    } else if (timeMode === "range") {
      if (startDate) params.set("start", startDate);
      if (endDate) params.set("end", endDate);
    }
    if (filterDirection !== "all") params.set("dir", filterDirection);
    if (filterCategoryId !== "all") params.set("cat", filterCategoryId);
    if (filterAccountId !== "all") params.set("acc", filterAccountId);
    if (filterCurrency !== "all") params.set("cur", filterCurrency);
    if (filterSource !== "all") params.set("sourceType", filterSource);
    if (appliedQuery) params.set("q", appliedQuery);
    if (page > 1) params.set("page", String(page));

    const nextSearch = `?${params.toString()}`;
    if (window.location.search !== nextSearch) {
      window.history.replaceState(null, "", `${window.location.pathname}${nextSearch}`);
    }
  });

  onMount(() => {
    const onPopState = () => {
      const p = new URLSearchParams(window.location.search);
      if (p.get("view") !== "transactions") return;
      const next = readFiltersFromUrl();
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

  const visibleCategories = $derived.by(() => {
    const list =
      filterDirection === "expense" || filterDirection === "income"
        ? categories.filter((c) => c.direction === filterDirection)
        : categories;
    return [...list].sort((a, b) => {
      if (a.direction !== b.direction) return a.direction === "expense" ? -1 : 1;
      return a.sortOrder - b.sortOrder;
    });
  });

  const currencyFilterOptions = $derived.by(() => {
    const set = new Set<string>(PRESET_CURRENCIES);
    for (const acc of accounts) {
      if (acc.defaultCurrency && acc.defaultCurrency.toUpperCase() !== "CNY") {
        set.add(acc.defaultCurrency.toUpperCase());
      }
    }
    for (const cur of seenForeignCurrencies) {
      if (cur && cur !== "CNY") {
        set.add(cur);
      }
    }
    if (
      filterCurrency !== "all" &&
      filterCurrency !== "foreign" &&
      filterCurrency.toUpperCase() !== "CNY"
    ) {
      set.add(filterCurrency.toUpperCase());
    }
    return [...set];
  });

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
    buildFilterParams({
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
      appliedQuery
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

  interface MonthGroup {
    key: string;
    label: string;
    items: Transaction[];
    incomeCny: string;
    expenseCny: string;
    balanceCny: string;
    foreignSummaries: CurrencySummary[];
  }

  const groupedItems = $derived.by<MonthGroup[]>(() => {
    const items = result?.items ?? [];
    const groups: MonthGroup[] = [];
    const map = new Map<
      string,
      {
        items: Transaction[];
        incomeCents: number;
        expenseCents: number;
        foreignMap: Map<string, { incomeUnits: number; expenseUnits: number; count: number }>;
      }
    >();

    for (const item of items) {
      const key = getMonthGroupKey(item.occurredAt);
      let entry = map.get(key);
      if (!entry) {
        entry = { items: [], incomeCents: 0, expenseCents: 0, foreignMap: new Map() };
        map.set(key, entry);
      }
      entry.items.push(item);
      const cents = parseDecimalToCents(item.amountCny) ?? 0;
      if (item.direction === "income") {
        entry.incomeCents += cents;
      } else {
        entry.expenseCents += cents;
      }
      if (item.foreignAmount && item.foreignCurrency) {
        const cur = item.foreignCurrency.trim().toUpperCase();
        if (cur) {
          let fEntry = entry.foreignMap.get(cur);
          if (!fEntry) {
            fEntry = { incomeUnits: 0, expenseUnits: 0, count: 0 };
            entry.foreignMap.set(cur, fEntry);
          }
          const units = parseDecimalToForeignUnits(item.foreignAmount) ?? 0;
          fEntry.count += 1;
          if (item.direction === "income") {
            fEntry.incomeUnits += units;
          } else {
            fEntry.expenseUnits += units;
          }
        }
      }
    }

    for (const [key, entry] of map.entries()) {
      const foreignSummaries: CurrencySummary[] = [...entry.foreignMap.entries()]
        .sort(([a], [b]) => a.localeCompare(b))
        .map(([currency, f]) => ({
          currency,
          income: formatForeignUnitsToDecimal(f.incomeUnits),
          expense: formatForeignUnitsToDecimal(f.expenseUnits),
          net: formatForeignUnitsToDecimal(f.incomeUnits - f.expenseUnits),
          count: f.count
        }));
      groups.push({
        key,
        label: formatMonthGroupLabel(key),
        items: entry.items,
        incomeCny: formatCentsToDecimal(entry.incomeCents),
        expenseCny: formatCentsToDecimal(entry.expenseCents),
        balanceCny: formatCentsToDecimal(entry.incomeCents - entry.expenseCents),
        foreignSummaries
      });
    }
    return groups;
  });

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

  async function loadTransactions(params: TransactionFilterParams) {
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
      const next = await fetchTransactions(params);
      if (seq !== requestSeq) return;
      setCachedTransactions(params, next);
      result = next;
      resultCurrency = paramsCurrency;
      recordSeenCurrencies(next);
    } catch (err) {
      if (seq !== requestSeq) return;
      error = err instanceof Error ? err.message : "加载交易流水失败";
    } finally {
      if (seq === requestSeq) {
        loading = false;
      }
    }
  }

  $effect(() => {
    const params = currentFilterParams;
    const _sig = refreshSignal;
    void _sig;
    if (invalidRange) {
      // Invalidate an earlier request so stale amounts cannot replace the date warning.
      requestSeq++;
      result = null;
      error = null;
      loading = false;
      return;
    }
    void loadTransactions(params);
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

  const selectedCategoryLabel = $derived.by(() => {
    if (filterCategoryId === "all") return "全部分类";
    const found = categories.find((c) => String(c.id) === filterCategoryId);
    return found ? `${found.emoji}${found.name}` : "全部分类";
  });

  const selectedAccountLabel = $derived.by(() => {
    if (filterAccountId === "all") return "全部账户";
    const found = accounts.find((a) => String(a.id) === filterAccountId);
    return found ? found.name : "全部账户";
  });

  const selectedCurrencyLabel = $derived(
    filterCurrency === "all"
      ? "全部币种"
      : filterCurrency === "foreign"
        ? "仅外币"
        : filterCurrency
  );

  const filterDescription = $derived([
    timeMode === "range"
      ? `${startDate || "不限起始"} 至 ${endDate || "不限结束"}`
      : timeMode === "all" || filterYear === "all" ? "全部时间"
        : `${filterYear} 年${filterMonth === "all" ? " 全年" : ` ${filterMonth} 月`}`,
    filterDirection === "all" ? "" : filterDirection === "income" ? "收入" : "支出",
    filterCategoryId === "all" ? "" : selectedCategoryLabel,
    filterAccountId === "all" ? "" : selectedAccountLabel,
    filterCurrency === "all" ? "" : selectedCurrencyLabel,
    filterSource === "all" ? "" : sources[filterSource]
  ].filter(Boolean).join(" / "));

  function changePage(next: number) {
    page = next;
    window.scrollTo({ top: 0, behavior: "instant" });
  }
</script>

<section class="space-y-4 sm:space-y-6">
  <div class="flex items-center justify-between gap-3">
    <h1 class="text-xl sm:text-2xl">交易流水</h1>
    <div class="flex flex-wrap items-center gap-2">
      <Button type="button" variant="outline" size="sm" disabled={exporting || invalidRange} onclick={handleExportCSV}>
        {#if exporting}
          <Spinner class="size-3.5" />
        {:else}
          <Download class="size-3.5" aria-hidden="true" />
        {/if}
        <span>导出 CSV</span>
      </Button>
    </div>
  </div>

  <!-- Stepped-down Almanac Workbench Well (Filter + Live Summary Strip) -->
  <div class="almanac-well">
    <div class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 p-3 sm:p-4 lg:grid-cols-12 lg:gap-3 lg:px-5">
      <div class="relative min-w-0 lg:col-span-2">
        <Search
          class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
          aria-hidden="true"
        />
        <Input
          type="search"
          size="sm"
          placeholder="搜索备注"
          aria-label="搜索备注关键词"
          bind:value={searchInput}
          class="pl-9"
        />
      </div>

      <Button
        type="button"
        size="sm"
        variant={filtersOpen ? "secondary" : "outline"}
        aria-expanded={filtersOpen}
        aria-controls="transaction-filters"
        onclick={() => (filtersOpen = !filtersOpen)}
        class="gap-1.5 px-3 lg:hidden"
      >
        <SlidersHorizontal class="size-4" aria-hidden="true" />
        {filtersOpen ? "收起" : "筛选"}
      </Button>
      {#if !filtersOpen}
        <div class="col-span-2 flex items-center justify-between gap-2 text-sm lg:hidden">
          <span class="min-w-0 text-muted-foreground [overflow-wrap:anywhere]">{filterDescription}</span>
          {#if hasActiveFilters}
            <Button type="button" variant="ghost" size="sm" onclick={resetFilters} class="gap-1 px-1">
              <RotateCcw class="size-3.5" aria-hidden="true" />重置
            </Button>
          {/if}
        </div>
      {/if}

      <div id="transaction-filters" class={cn(
        "col-span-2 grid-cols-2 gap-2 sm:grid-cols-5 lg:contents",
        filtersOpen ? "grid" : "hidden"
      )}>
        <div class="min-w-0 lg:col-span-2">
          <Select
            value={filterDirection}
            onValueChange={(v) => {
              filterDirection = v;
              // Reset category if mismatched
              if (filterCategoryId !== "all" && (v === "expense" || v === "income")) {
                const cat = categories.find((c) => String(c.id) === filterCategoryId);
                if (cat && cat.direction !== v) filterCategoryId = "all";
              }
              page = 1;
            }}
            items={[
              { value: "all", label: "全部收支" },
              { value: "expense", label: "仅支出" },
              { value: "income", label: "仅收入" }
            ]}
          >
            <SelectTrigger size="sm" aria-label="筛选收支类型">
              <span>
                {filterDirection === "expense"
                  ? "仅支出"
                  : filterDirection === "income"
                    ? "仅收入"
                    : "全部收支"}
              </span>
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all" label="全部收支">全部收支</SelectItem>
              <SelectItem value="expense" label="仅支出">仅支出</SelectItem>
              <SelectItem value="income" label="仅收入">仅收入</SelectItem>
            </SelectContent>
          </Select>
        </div>

        <div class="min-w-0 lg:col-span-2">
          <Select
            value={filterCategoryId}
            onValueChange={(v) => {
              filterCategoryId = v;
              page = 1;
            }}
          >
            <SelectTrigger size="sm" aria-label="筛选分类">
              <span>{selectedCategoryLabel}</span>
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all" label="全部分类">全部分类</SelectItem>
              {#each visibleCategories as cat (cat.id)}
                <SelectItem value={String(cat.id)} label={`${cat.emoji}${cat.name}`}>
                  <span class="flex items-center gap-1.5">
                    <span aria-hidden="true">{cat.emoji}</span>
                    <span>{cat.name}</span>
                  </span>
                </SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>

        <div class="min-w-0 lg:col-span-2">
          <Select
            value={filterAccountId}
            onValueChange={(v) => {
              filterAccountId = v;
              page = 1;
            }}
          >
            <SelectTrigger size="sm" aria-label="筛选账户">
              <span>{selectedAccountLabel}</span>
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all" label="全部账户">全部账户</SelectItem>
              {#each accounts as acc (acc.id)}
                <SelectItem value={String(acc.id)} label={acc.name}>
                  {acc.name}
                </SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>

        <div class="min-w-0 lg:col-span-2">
          <Select
            value={filterCurrency}
            onValueChange={(v) => {
              filterCurrency = v;
              page = 1;
            }}
          >
            <SelectTrigger size="sm" aria-label="筛选币种">
              <span>{selectedCurrencyLabel}</span>
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all" label="全部币种">全部币种</SelectItem>
              <SelectItem value="foreign" label="仅外币">仅外币</SelectItem>
              {#each currencyFilterOptions as cur (cur)}
                <SelectItem value={cur} label={cur}>
                  <span class="font-mono">{cur}</span>
                </SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>

        <div class="min-w-0 max-sm:col-span-2 lg:col-span-2">
          <Select
            value={filterSource}
            onValueChange={(value) => {
              filterSource = sourceFilter(value);
              page = 1;
            }}
          >
            <SelectTrigger size="sm" aria-label="筛选流水来源">
              <span>{sources[filterSource]}</span>
            </SelectTrigger>
            <SelectContent>
              {#each Object.entries(sources) as [value, label] (value)}
                <SelectItem {value} {label}>{label}</SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>

        <div class="col-span-full flex flex-wrap items-center gap-2 border-t border-border pt-3">
          <div class="inline-flex min-h-9 w-full items-stretch border border-input bg-card text-sm sm:w-auto">
            <button
              type="button"
              aria-pressed={timeMode === "ym"}
              onclick={() => {
                timeMode = "ym";
                page = 1;
              }}
              class={cn(
                "surface-transition focus-ring-inset inline-flex flex-1 items-center justify-center whitespace-nowrap px-1 font-display sm:px-3 text-sm font-medium",
                timeMode === "ym"
                  ? "bg-foreground text-sheet"
                  : "text-muted-foreground hover:bg-surface-subtle hover:text-foreground"
              )}
            >
              按年月
            </button>
            <button
              type="button"
              aria-pressed={timeMode === "range"}
              onclick={() => {
                timeMode = "range";
                page = 1;
              }}
              class={cn(
                "surface-transition focus-ring-inset inline-flex flex-1 items-center justify-center whitespace-nowrap border-l border-input px-1 font-display sm:px-3 text-sm font-medium",
                timeMode === "range"
                  ? "bg-foreground text-sheet"
                  : "text-muted-foreground hover:bg-surface-subtle hover:text-foreground"
              )}
            >
              自定义日期
            </button>
            <button
              type="button"
              aria-pressed={timeMode === "all"}
              onclick={() => {
                timeMode = "all";
                page = 1;
              }}
              class={cn(
                "surface-transition focus-ring-inset inline-flex flex-1 items-center justify-center whitespace-nowrap border-l border-input px-1 font-display sm:px-3 text-sm font-medium",
                timeMode === "all"
                  ? "bg-foreground text-sheet"
                  : "text-muted-foreground hover:bg-surface-subtle hover:text-foreground"
              )}
            >
              全部时间
            </button>
          </div>

          {#if timeMode === "ym"}
            <div class="w-28 max-sm:flex-1">
              <Select
                value={filterYear}
                onValueChange={(v) => {
                  filterYear = v;
                  if (v === "all") filterMonth = "all";
                  page = 1;
                }}
              >
                <SelectTrigger size="sm" aria-label="筛选年份">
                  <span class="num font-mono">{filterYear === "all" ? "全部年份" : `${filterYear} 年`}</span>
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all" label="全部年份">全部年份</SelectItem>
                  {#each yearOptions as y (y)}
                    <SelectItem value={String(y)} label={`${y} 年`}>
                      <span class="num font-mono">{y} 年</span>
                    </SelectItem>
                  {/each}
                </SelectContent>
              </Select>
            </div>

            {#if filterYear !== "all"}
              <div class="w-24 max-sm:flex-1">
                <Select
                  value={filterMonth}
                  onValueChange={(v) => {
                    filterMonth = v;
                    page = 1;
                  }}
                >
                  <SelectTrigger size="sm" aria-label="筛选月份">
                    <span class="num font-mono">{filterMonth === "all" ? "全年" : `${filterMonth} 月`}</span>
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="all" label="全年">全年</SelectItem>
                    {#each MONTHS as m (m)}
                      <SelectItem value={String(m)} label={`${m} 月`}>
                        <span class="num font-mono">{m} 月</span>
                      </SelectItem>
                    {/each}
                  </SelectContent>
                </Select>
              </div>
            {/if}
          {:else if timeMode === "range"}
            <div class="grid w-full gap-2 min-[400px]:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] min-[400px]:items-center sm:w-auto">
              <label class="flex min-w-0 items-center gap-2">
                <span class="shrink-0 text-sm min-[400px]:sr-only">开始</span>
                <Input
                  type="date"
                  size="sm"
                  aria-label="开始日期"
                  aria-invalid={invalidRange}
                  aria-describedby={invalidRange ? "range-error" : undefined}
                  bind:value={startDate}
                  onchange={() => {
                    page = 1;
                  }}
                  class="font-mono max-sm:px-2 sm:w-40"
                />
              </label>
              <span class="hidden text-sm text-muted-foreground min-[400px]:inline">至</span>
              <label class="flex min-w-0 items-center gap-2">
                <span class="shrink-0 text-sm min-[400px]:sr-only">结束</span>
                <Input
                  type="date"
                  size="sm"
                  aria-label="结束日期"
                  aria-invalid={invalidRange}
                  aria-describedby={invalidRange ? "range-error" : undefined}
                  bind:value={endDate}
                  onchange={() => {
                    page = 1;
                  }}
                  class="font-mono max-sm:px-2 sm:w-40"
                />
              </label>
            </div>
          {/if}

          {#if hasActiveFilters}
            <Button type="button" variant="ghost" size="sm" onclick={resetFilters} class="ml-auto text-muted-foreground">
              <RotateCcw class="size-3.5" aria-hidden="true" />
              <span>重置筛选</span>
            </Button>
          {/if}
        </div>
      </div>
    </div>

    <!-- Live Hairline-Ruled Summary Strip integrated inside the well -->
    {#if invalidRange}
      <div id="range-error" role="alert" class="surface-status-destructive flex flex-wrap items-center justify-between gap-2 border-t px-3 py-2 text-sm sm:px-5">
        <span>结束日期不能早于开始日期。</span>
        <Button
          type="button" size="sm" variant="outline" class="ml-auto"
          onclick={() => {
            [startDate, endDate] = [endDate, startDate];
            page = 1;
          }}
        >
          交换日期
        </Button>
      </div>
    {:else if result}
      <div
        class="summary-grid grid grid-cols-2 border-t border-border bg-sheet/60 md:grid-cols-4"
        style:--amount-chars={maxCNYLength(result.summary.incomeCny, result.summary.expenseCny, result.summary.netCny)}
      >
        <div class="min-w-0 px-2 py-2 min-[360px]:px-3 sm:py-3 lg:px-5">
          <div class="font-body text-sm text-muted-foreground">筛选总收入</div>
          <div class="num mt-0.5 font-mono text-base font-medium text-success-muted">
            {formatCNY(result.summary.incomeCny)}
          </div>
          {#if activeForeignSummaries.length > 0}
            <div class="mt-1 space-y-0.5">
              {#each activeForeignSummaries as fs (fs.currency)}
                <div
                  class="num font-mono text-xs text-info-muted"
                  title={activeForeignSummaries.length === 1
                    ? (formatImpliedRate(result.summary.incomeCny, fs.income, fs.currency) ?? undefined)
                    : undefined}
                >
                  {formatForeign(fs.income, fs.currency)}
                </div>
              {/each}
            </div>
          {/if}
        </div>
        <div class="min-w-0 px-2 py-2 min-[360px]:px-3 sm:py-3 lg:px-5">
          <div class="font-body text-sm text-muted-foreground">筛选总支出</div>
          <div class="num mt-0.5 font-mono text-base font-medium text-foreground">
            {formatCNY(result.summary.expenseCny)}
          </div>
          {#if activeForeignSummaries.length > 0}
            <div class="mt-1 space-y-0.5">
              {#each activeForeignSummaries as fs (fs.currency)}
                <div
                  class="num font-mono text-xs text-info-muted"
                  title={activeForeignSummaries.length === 1
                    ? (formatImpliedRate(result.summary.expenseCny, fs.expense, fs.currency) ?? undefined)
                    : undefined}
                >
                  {formatForeign(fs.expense, fs.currency)}
                </div>
              {/each}
            </div>
          {/if}
        </div>
        <div class="min-w-0 px-2 py-2 min-[360px]:px-3 sm:py-3 lg:px-5">
          <div class="font-body text-sm text-muted-foreground">筛选净额</div>
          <div
            class={cn(
              "num mt-0.5 font-mono text-base font-medium",
              isNegativeDecimal(result.summary.netCny) ? "text-destructive-muted" : "text-foreground"
            )}
          >
            {formatCNY(result.summary.netCny)}
          </div>
          {#if activeForeignSummaries.length > 0}
            <div class="mt-1 space-y-0.5">
              {#each activeForeignSummaries as fs (fs.currency)}
                <div class="num font-mono text-xs text-info-muted">
                  {formatForeign(fs.net, fs.currency)}
                </div>
              {/each}
            </div>
          {/if}
        </div>
        <div class="min-w-0 px-2 py-2 min-[360px]:px-3 sm:py-3 lg:px-5">
          <div class="font-body text-sm text-muted-foreground">匹配笔数</div>
          <div class="num mt-0.5 font-mono text-base font-medium text-foreground">
            {result.summary.count} 笔
          </div>
          {#if activeForeignSummaries.length > 0}
            <div class="mt-1 space-y-0.5">
              {#each activeForeignSummaries as fs (fs.currency)}
                <div class="num font-mono text-xs text-muted-foreground">
                  {fs.currency} · {fs.count} 笔
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>
    {:else if loading}
      <div
        aria-hidden="true"
        class="summary-grid grid grid-cols-2 border-t border-border bg-sheet/60 md:grid-cols-4"
      >
        {#each [1, 2, 3, 4] as col (col)}
          <div class="px-4 py-3 sm:px-5">
            <div class="almanac-skeleton h-5 w-20"></div>
            <div class="almanac-skeleton mt-0.5 h-6 w-24"></div>
          </div>
        {/each}
      </div>
    {/if}
  </div>

  <!-- Grouped Ledger Sheets -->
  {#if loading && !result}
    <div role="status" aria-label="正在加载交易流水" class="almanac-sheet divide-y divide-border">
      {#each [1, 2, 3, 4, 5, 6] as row (row)}
        <div class="flex items-center justify-between gap-4 px-5 py-3.5">
          <div class="flex items-center gap-4">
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
    <div class="space-y-5">
      {#each groupedItems as group (group.key)}
        <div class="almanac-sheet overflow-hidden">
          <!-- Month Group Header -->
          <div class="almanac-rule-firm bg-surface-subtle/60 px-4 py-3 sm:px-6">
            <div class="flex flex-wrap items-baseline justify-between gap-2">
              <div class="flex items-baseline gap-2.5">
                <h2 class="font-display text-base font-semibold text-foreground">{group.label}</h2>
                <span class="num font-mono text-xs text-muted-foreground">{totalPages > 1 ? "本页 " : ""}{group.items.length} 笔</span>
              </div>
              <div class="month-totals flex flex-wrap items-center gap-x-3 gap-y-1 text-xs sm:gap-x-4 sm:text-sm">
                <span class="font-body text-muted-foreground">
                  收 <span class="num font-mono font-medium text-success-muted">{formatCNY(group.incomeCny)}</span>
                </span>
                <span class="font-body text-muted-foreground">
                  支 <span class="num font-mono font-medium text-foreground">{formatCNY(group.expenseCny)}</span>
                </span>
                <span class="font-body text-muted-foreground">
                  余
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
                    <div class="flex flex-wrap items-center gap-4">
                      <span class="font-body text-muted-foreground">
                        收 <span class="num font-mono font-medium text-info-muted">{formatForeign(fs.income, fs.currency)}</span>
                      </span>
                      <span class="font-body text-muted-foreground">
                        支 <span class="num font-mono font-medium text-info-muted">{formatForeign(fs.expense, fs.currency)}</span>
                      </span>
                      <span class="font-body text-muted-foreground">
                        余 <span class="num font-mono font-medium text-info-muted">{formatForeign(fs.net, fs.currency)}</span>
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
        <div class="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4">
          <span class="font-body text-sm text-muted-foreground">
            第 <span class="num font-mono text-foreground">{result.page}</span> / <span class="num font-mono">{totalPages}</span> 页，共 <span class="num font-mono text-foreground">{result.total}</span> 条
          </span>
          <div class="flex items-center gap-2">
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={page <= 1}
              onclick={() => changePage(page - 1)}
            >
              上一页
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={page >= totalPages}
              onclick={() => changePage(page + 1)}
            >
              下一页
            </Button>
          </div>
        </div>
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
  .summary-grid > div {
    container-type: inline-size;
    overflow-wrap: anywhere;
  }
  .summary-grid > div > .num {
    font-size: clamp(var(--text-xs), min(13cqi, 156cqi / var(--amount-chars)), var(--text-md));
  }
  .summary-grid > div + div {
    border-left: 1px solid var(--border);
  }
  @media (width < 24rem) {
    .month-totals {
      width: 100%;
      gap: var(--space-2xs);
      justify-content: space-between;
    }
    .month-totals .num { display: block; }
  }
  @media (width < 48rem) {
    .summary-grid > div:nth-child(3) { border-left: 0; }
    .summary-grid > div:nth-child(n+3) { border-top: 1px solid var(--border); }
  }
</style>
