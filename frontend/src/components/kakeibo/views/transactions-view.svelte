<script lang="ts">
  import {
    Compass,
    Download,
    Pencil,
    Plus,
    RotateCcw,
    Search,
    Trash2
  } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import TransactionDialog from "@/components/kakeibo/dialogs/transaction-dialog.svelte";
  import { Badge } from "@/components/ui/badge";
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
    formatImpliedRate,
    formatMonthGroupLabel,
    formatShortDateTime,
    getMonthGroupKey,
    isNegativeDecimal,
    parseDecimalToCents
  } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type {
    Account,
    Category,
    Transaction,
    TransactionDrilldown,
    TransactionFilterParams,
    TransactionListResult
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  type TimeMode = "ym" | "range" | "all";
  const MONTHS = Array.from({ length: 12 }, (_, idx) => idx + 1);
  const PAGE_SIZE = 50;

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

  let timeMode = $state<TimeMode>("ym");
  let filterYear = $state<string>(String(new Date().getFullYear()));
  let filterMonth = $state<string>("all");
  let startDate = $state<string>("");
  let endDate = $state<string>("");
  let filterDirection = $state<string>("all");
  let filterCategoryId = $state<string>("all");
  let filterAccountId = $state<string>("all");
  let filterCurrency = $state<string>("all");
  let searchInput = $state<string>("");
  let appliedQuery = $state<string>("");
  let page = $state<number>(1);

  let loading = $state(true);
  let error = $state<string | null>(null);
  let result = $state<TransactionListResult | null>(null);
  let exporting = $state(false);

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
      searchInput = "";
      appliedQuery = "";
      page = 1;
    }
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
    const currentYear = new Date().getFullYear();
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
    const set = new Set<string>(["USD", "HKD", "JPY", "EUR", "GBP"]);
    for (const acc of accounts) {
      if (acc.defaultCurrency && acc.defaultCurrency !== "CNY") {
        set.add(acc.defaultCurrency.toUpperCase());
      }
    }
    return [...set];
  });

  const currentFilterParams = $derived.by<TransactionFilterParams>(() => {
    const params: TransactionFilterParams = {
      page,
      pageSize: PAGE_SIZE
    };
    if (timeMode === "ym") {
      if (filterYear !== "all") {
        params.year = Number(filterYear);
        if (filterMonth !== "all") {
          params.month = Number(filterMonth);
        }
      }
    } else if (timeMode === "range") {
      if (startDate) params.startDate = startDate;
      if (endDate) params.endDate = endDate;
    }
    if (filterDirection === "expense" || filterDirection === "income") {
      params.direction = filterDirection;
    }
    if (filterCategoryId !== "all") {
      params.categoryId = Number(filterCategoryId);
    }
    if (filterAccountId !== "all") {
      params.accountId = Number(filterAccountId);
    }
    if (filterCurrency !== "all") {
      params.currency = filterCurrency;
    }
    if (appliedQuery) {
      params.q = appliedQuery;
    }
    return params;
  });

  const hasActiveFilters = $derived(
    filterDirection !== "all" ||
      filterCategoryId !== "all" ||
      filterAccountId !== "all" ||
      filterCurrency !== "all" ||
      Boolean(appliedQuery) ||
      timeMode === "range" ||
      filterMonth !== "all" ||
      filterYear !== String(new Date().getFullYear())
  );

  interface MonthGroup {
    key: string;
    label: string;
    items: Transaction[];
    incomeCny: string;
    expenseCny: string;
    balanceCny: string;
  }

  const groupedItems = $derived.by<MonthGroup[]>(() => {
    const items = result?.items ?? [];
    const groups: MonthGroup[] = [];
    const map = new Map<string, { items: Transaction[]; incomeCents: number; expenseCents: number }>();

    for (const item of items) {
      const key = getMonthGroupKey(item.occurredAt);
      let entry = map.get(key);
      if (!entry) {
        entry = { items: [], incomeCents: 0, expenseCents: 0 };
        map.set(key, entry);
      }
      entry.items.push(item);
      const cents = parseDecimalToCents(item.amountCny) ?? 0;
      if (item.direction === "income") {
        entry.incomeCents += cents;
      } else {
        entry.expenseCents += cents;
      }
    }

    for (const [key, entry] of map.entries()) {
      groups.push({
        key,
        label: formatMonthGroupLabel(key),
        items: entry.items,
        incomeCny: formatCentsToDecimal(entry.incomeCents),
        expenseCny: formatCentsToDecimal(entry.expenseCents),
        balanceCny: formatCentsToDecimal(entry.incomeCents - entry.expenseCents)
      });
    }
    return groups;
  });

  const totalPages = $derived(
    result ? Math.max(1, Math.ceil(result.total / result.pageSize)) : 1
  );

  async function loadTransactions(params: TransactionFilterParams) {
    loading = true;
    error = null;
    try {
      result = await fetchTransactions(params);
    } catch (err) {
      error = err instanceof Error ? err.message : "加载交易流水失败";
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    const params = currentFilterParams;
    const _sig = refreshSignal;
    void _sig;
    void loadTransactions(params);
  });

  function resetFilters() {
    timeMode = "ym";
    filterYear = String(new Date().getFullYear());
    filterMonth = "all";
    startDate = "";
    endDate = "";
    filterDirection = "all";
    filterCategoryId = "all";
    filterAccountId = "all";
    filterCurrency = "all";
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
</script>

<section class="space-y-5">
  <!-- Header -->
  <div class="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
    <div class="space-y-1">
      <h1 class="font-display text-2xl font-semibold text-foreground">交易流水</h1>
      <p class="text-xs text-muted-foreground">
        按月分组展示主账本收支明细，支持多维度筛选与导出
      </p>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <Button type="button" variant="outline" size="sm" disabled={exporting} onclick={handleExportCSV}>
        {#if exporting}
          <Spinner class="size-3.5" />
        {:else}
          <Download class="size-4" aria-hidden="true" />
        {/if}
        <span>导出 CSV</span>
      </Button>
      <Button type="button" size="sm" onclick={openCreateDialog}>
        <Plus class="size-4" aria-hidden="true" />
        <span>记一笔</span>
      </Button>
    </div>
  </div>

  <!-- Filter Bar -->
  <div class="surface-panel space-y-3 p-4">
    <!-- Row 1: Search & Dimension Filters -->
    <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-12">
      <div class="relative lg:col-span-4">
        <Search
          class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
          aria-hidden="true"
        />
        <Input
          type="search"
          size="sm"
          placeholder="搜索备注关键词…"
          aria-label="搜索备注关键词"
          bind:value={searchInput}
          class="pl-9"
        />
      </div>

      <div class="lg:col-span-2">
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

      <div class="lg:col-span-2">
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

      <div class="lg:col-span-2">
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

      <div class="lg:col-span-2">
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
    </div>

    <!-- Row 2: Time Range & Reset -->
    <div class="flex flex-wrap items-center gap-2 border-t border-border pt-3">
      <div class="inline-flex rounded-full border border-border bg-surface-subtle p-0.5 text-xs">
        <button
          type="button"
          onclick={() => {
            timeMode = "ym";
            page = 1;
          }}
          class={cn(
            "surface-transition focus-ring rounded-full px-3 py-1 font-medium",
            timeMode === "ym" ? "bg-card text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground"
          )}
        >
          按年月
        </button>
        <button
          type="button"
          onclick={() => {
            timeMode = "range";
            page = 1;
          }}
          class={cn(
            "surface-transition focus-ring rounded-full px-3 py-1 font-medium",
            timeMode === "range" ? "bg-card text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground"
          )}
        >
          自定义日期
        </button>
        <button
          type="button"
          onclick={() => {
            timeMode = "all";
            page = 1;
          }}
          class={cn(
            "surface-transition focus-ring rounded-full px-3 py-1 font-medium",
            timeMode === "all" ? "bg-card text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground"
          )}
        >
          全部时间
        </button>
      </div>

      {#if timeMode === "ym"}
        <div class="w-28">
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
          <div class="w-24">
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
        <div class="flex flex-wrap items-center gap-2">
          <Input
            type="date"
            size="sm"
            aria-label="开始日期"
            bind:value={startDate}
            onchange={() => {
              page = 1;
            }}
            class="w-36 font-mono"
          />
          <span class="text-xs text-muted-foreground">至</span>
          <Input
            type="date"
            size="sm"
            aria-label="结束日期"
            bind:value={endDate}
            onchange={() => {
              page = 1;
            }}
            class="w-36 font-mono"
          />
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

  <!-- Live Filter Summary Strip -->
  {#if result}
    <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
      <div class="surface-panel px-4 py-3">
        <div class="text-xs text-muted-foreground">筛选总收入</div>
        <div class="num mt-0.5 font-mono text-base font-semibold text-success-muted">
          {formatCNY(result.summary.incomeCny)}
        </div>
      </div>
      <div class="surface-panel px-4 py-3">
        <div class="text-xs text-muted-foreground">筛选总支出</div>
        <div class="num mt-0.5 font-mono text-base font-semibold text-destructive-muted">
          {formatCNY(result.summary.expenseCny)}
        </div>
      </div>
      <div class="surface-panel px-4 py-3">
        <div class="text-xs text-muted-foreground">筛选净额</div>
        <div
          class={cn(
            "num mt-0.5 font-mono text-base font-semibold",
            isNegativeDecimal(result.summary.netCny) ? "text-destructive-muted" : "text-foreground"
          )}
        >
          {formatCNY(result.summary.netCny)}
        </div>
      </div>
      <div class="surface-panel px-4 py-3">
        <div class="text-xs text-muted-foreground">匹配笔数</div>
        <div class="num mt-0.5 font-mono text-base font-semibold text-foreground">
          {result.summary.count} 笔
        </div>
      </div>
    </div>
  {/if}

  <!-- Grouped Ledger List -->
  {#if loading && !result}
    <div role="status" class="flex min-h-[32vh] items-center justify-center gap-2 text-sm text-muted-foreground">
      <Spinner class="size-4" />
      <span>正在加载交易流水…</span>
    </div>
  {:else if error}
    <ErrorPanel {error} title="加载交易流水失败" reset={() => loadTransactions(currentFilterParams)} />
  {:else if groupedItems.length === 0}
    <div class="surface-panel flex flex-col items-center justify-center gap-3 px-6 py-14 text-center">
      <p class="text-sm font-medium text-foreground">当前筛选条件下暂无流水记录</p>
      <p class="text-xs text-muted-foreground">你可以调整筛选条件，或直接记录一笔新交易。</p>
      <div class="flex items-center gap-2 pt-1">
        {#if hasActiveFilters}
          <Button type="button" variant="outline" size="sm" onclick={resetFilters}>
            重置筛选
          </Button>
        {/if}
        <Button type="button" size="sm" onclick={openCreateDialog}>
          <Plus class="size-4" aria-hidden="true" />
          <span>记一笔</span>
        </Button>
      </div>
    </div>
  {:else}
    <div class="space-y-4">
      {#each groupedItems as group (group.key)}
        <div class="surface-panel overflow-hidden">
          <!-- Month Group Header -->
          <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-surface-subtle/60 px-4 py-2.5 sm:px-5">
            <div class="flex items-center gap-2">
              <span class="font-display text-sm font-semibold text-foreground">{group.label}</span>
              <span class="num font-mono text-xs text-muted-foreground">{group.items.length} 笔</span>
            </div>
            <div class="flex flex-wrap items-center gap-3 text-xs sm:gap-4">
              <span class="num font-mono text-success-muted">收 {formatCNY(group.incomeCny)}</span>
              <span class="num font-mono text-destructive-muted">支 {formatCNY(group.expenseCny)}</span>
              <span
                class={cn(
                  "num hidden font-mono font-medium sm:inline",
                  isNegativeDecimal(group.balanceCny) ? "text-destructive-muted" : "text-foreground"
                )}
              >
                余 {formatCNY(group.balanceCny)}
              </span>
            </div>
          </div>

          <!-- Transaction Rows -->
          <div class="divide-y divide-border">
            {#each group.items as tx (tx.id)}
              <div class="surface-transition flex flex-col gap-2 px-4 py-3 hover:bg-surface-subtle/40 sm:flex-row sm:items-center sm:justify-between sm:gap-4 sm:px-5">
                <!-- Left: Time, Category, Note, Badges -->
                <div class="flex min-w-0 flex-1 items-start gap-3 sm:items-center">
                  <span class="num shrink-0 pt-0.5 font-mono text-xs text-muted-foreground sm:w-24 sm:pt-0">
                    {formatShortDateTime(tx.occurredAt)}
                  </span>

                  <div class="min-w-0 flex-1 space-y-1">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span class="inline-flex items-center gap-1 text-sm font-medium text-foreground">
                        <span aria-hidden="true">{tx.categoryEmoji ?? ""}</span>
                        <span>{tx.categoryName ?? "未分类"}</span>
                      </span>

                      {#if tx.accountName}
                        <Badge variant="secondary" class="px-2 py-0 text-[11px]">
                          {tx.accountName}
                        </Badge>
                      {/if}

                      {#if tx.sourceType === "trip_settlement"}
                        <button
                          type="button"
                          onclick={() => tx.tripId && onOpenTrip(tx.tripId)}
                          class="focus-ring inline-flex items-center gap-1 rounded-full border border-info-border bg-info-soft px-2 py-0.5 text-[11px] font-medium text-info-muted hover:brightness-95"
                          title="点击前往对应旅行账本查看明细与分摊"
                        >
                          <Compass class="size-3" aria-hidden="true" />
                          <span>旅行结账</span>
                        </button>
                      {/if}
                    </div>

                    {#if tx.note}
                      <p class="truncate text-xs text-muted-foreground" title={tx.note}>
                        {tx.note}
                      </p>
                    {/if}
                  </div>
                </div>

                <!-- Right: Amount & Actions -->
                <div class="flex items-center justify-between gap-3 pl-0 sm:justify-end sm:pl-0">
                  <div class="text-left sm:text-right">
                    <div
                      class={cn(
                        "num font-mono text-sm font-semibold",
                        tx.direction === "income" ? "text-success-muted" : "text-foreground"
                      )}
                    >
                      {tx.direction === "income"
                        ? formatCNY(tx.amountCny, { signed: true })
                        : `-${formatCNY(tx.amountCny)}`}
                    </div>
                    {#if tx.foreignAmount && tx.foreignCurrency}
                      <div
                        class="num font-mono text-[11px] text-info-muted"
                        title={formatImpliedRate(tx.amountCny, tx.foreignAmount, tx.foreignCurrency) ?? undefined}
                      >
                        {formatForeign(tx.foreignAmount, tx.foreignCurrency)}
                      </div>
                    {/if}
                  </div>

                  <div class="flex shrink-0 items-center gap-1">
                    {#if tx.sourceType === "trip_settlement"}
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        class="h-8 px-2.5 text-xs text-info-muted"
                        onclick={() => tx.tripId && onOpenTrip(tx.tripId)}
                      >
                        查看旅行
                      </Button>
                    {:else}
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        aria-label="编辑流水"
                        title="编辑"
                        class="h-8 w-8 text-muted-foreground hover:text-foreground"
                        onclick={() => openEditDialog(tx)}
                      >
                        <Pencil class="size-3.5" aria-hidden="true" />
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        aria-label="删除流水"
                        title="删除"
                        class="h-8 w-8 text-muted-foreground hover:text-destructive-muted"
                        onclick={() => requestDelete(tx)}
                      >
                        <Trash2 class="size-3.5" aria-hidden="true" />
                      </Button>
                    {/if}
                  </div>
                </div>
              </div>
            {/each}
          </div>
        </div>
      {/each}

      <!-- Pagination -->
      {#if result && totalPages > 1}
        <div class="flex items-center justify-between gap-3 pt-1">
          <span class="num font-mono text-xs text-muted-foreground">
            第 {result.page} / {totalPages} 页，共 {result.total} 条
          </span>
          <div class="flex items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={page <= 1}
              onclick={() => (page = Math.max(1, page - 1))}
            >
              上一页
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={page >= totalPages}
              onclick={() => (page = Math.min(totalPages, page + 1))}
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
    ? `确定要删除 ${formatShortDateTime(deletingTx.occurredAt)} 的「${deletingTx.categoryName ?? ""} ${formatCNY(deletingTx.amountCny)}」吗？删除后将无法恢复。`
    : "确定要删除这条流水吗？"}
  confirmLabel="确认删除"
  busy={deletingBusy}
  onConfirm={confirmDelete}
/>
