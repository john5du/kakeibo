<script lang="ts">
  import { MediaQuery } from "svelte/reactivity";
  import { Download, RotateCcw, Search, SlidersHorizontal, X } from "@lucide/svelte";

  import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import {
    formatCNY,
    formatForeign,
    formatImpliedRate,
    isNegativeDecimal,
    maxCNYLength
  } from "@/lib/format";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import {
    defaultTransactionFilterState,
    parseSourceFilter,
    SOURCE_LABELS,
    transactionRangeLabel,
    type TransactionFilterState
  } from "@/lib/transactions-filter";
  import type {
    Account,
    Category,
    CurrencySummary,
    TransactionListResult
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const mobile = new MediaQuery("(width < 48rem)");
  const DIRECTIONS = [
    { id: "all", label: "全部" },
    { id: "expense", label: "支出" },
    { id: "income", label: "收入" }
  ] as const;
  const MONTHS = Array.from({ length: 12 }, (_, idx) => idx + 1);

  let {
    searchInput = $bindable(""),
    filters,
    onChange,
    categories,
    accounts,
    yearOptions,
    currencyFilterOptions,
    invalidRange,
    hasCustomTime,
    hasActiveFilters,
    result,
    activeForeignSummaries,
    loading,
    exporting,
    onExportCSV,
    onReset
  }: {
    searchInput: string;
    filters: TransactionFilterState;
    onChange: (patch: Partial<TransactionFilterState>) => void;
    categories: Category[];
    accounts: Account[];
    yearOptions: number[];
    currencyFilterOptions: string[];
    invalidRange: boolean;
    hasCustomTime: boolean;
    hasActiveFilters: boolean;
    result: TransactionListResult | null;
    activeForeignSummaries: CurrencySummary[];
    loading: boolean;
    exporting: boolean;
    onExportCSV: () => void;
    onReset: () => void;
  } = $props();

  let filtersOpen = $state(false);
  // Only stage edited fields so a debounced keyword can still settle while the sheet is open.
  let draft = $state.raw<Partial<TransactionFilterState> | null>(null);
  const fields = $derived(draft ? { ...filters, ...draft } : filters);

  $effect(() => {
    if (!mobile.current) draft = null;
  });

  function editFilters(patch: Partial<TransactionFilterState>) {
    if (draft) draft = { ...draft, ...patch };
    else onChange(patch);
  }

  function applyDraft() {
    if (!draft) return;
    if (Object.entries(draft).some(([key, value]) => filters[key as keyof TransactionFilterState] !== value)) {
      onChange(draft);
    }
    draft = null;
  }

  const {
    timeMode, filterYear, filterMonth, startDate, endDate, filterDirection,
    filterCategoryId, filterAccountId, filterCurrency, filterSource
  } = $derived(filters);

  const hasDialogFilters = $derived(
    fields.filterCategoryId !== "all" ||
      fields.filterAccountId !== "all" ||
      fields.filterCurrency !== "all" ||
      fields.filterSource !== "all"
  );

  function resetDialogFilters() {
    editFilters({
      filterCategoryId: "all",
      filterAccountId: "all",
      filterCurrency: "all",
      filterSource: "all"
    });
  }

  function changeDirection(direction: string) {
    const category = categories.find((c) => String(c.id) === filterCategoryId);
    onChange({
      filterDirection: direction,
      filterCategoryId: category && direction !== "all" && category.direction !== direction ? "all" : filterCategoryId
    });
  }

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

  function categoryLabel(id: string) {
    const found = categories.find((c) => String(c.id) === id);
    return found ? `${found.emoji}${found.name}` : "全部分类";
  }

  function accountLabel(id: string) {
    return accounts.find((a) => String(a.id) === id)?.name ?? "全部账户";
  }

  function currencyLabel(currency: string) {
    return currency === "all" ? "全部币种" : currency === "foreign" ? "仅外币" : currency;
  }

  const activeFilterChips = $derived.by(() => {
    const chips: { key: string; label: string; clear: () => void }[] = [];
    if (hasCustomTime) {
      const timeLabel =
        timeMode === "range"
          ? transactionRangeLabel(startDate, endDate)
          : timeMode === "all" || filterYear === "all"
            ? "全部时间"
            : `${filterYear} 年${filterMonth === "all" ? "" : ` ${filterMonth} 月`}`;
      chips.push({
        key: "time",
        label: timeLabel,
        clear: () => {
          const defaults = defaultTransactionFilterState();
          onChange({
            timeMode: defaults.timeMode, filterYear: defaults.filterYear, filterMonth: defaults.filterMonth,
            startDate: "", endDate: ""
          });
        }
      });
    }
    if (filterDirection !== "all") {
      chips.push({
        key: "direction",
        label: filterDirection === "income" ? "仅收入" : "仅支出",
        clear: () => onChange({ filterDirection: "all" })
      });
    }
    if (filterCategoryId !== "all") {
      chips.push({
        key: "category",
        label: categoryLabel(filterCategoryId),
        clear: () => onChange({ filterCategoryId: "all" })
      });
    }
    if (filterAccountId !== "all") {
      chips.push({
        key: "account",
        label: accountLabel(filterAccountId),
        clear: () => onChange({ filterAccountId: "all" })
      });
    }
    if (filterCurrency !== "all") {
      chips.push({
        key: "currency",
        label: currencyLabel(filterCurrency),
        clear: () => onChange({ filterCurrency: "all" })
      });
    }
    if (filterSource !== "all") {
      chips.push({
        key: "source",
        label: SOURCE_LABELS[filterSource],
        clear: () => onChange({ filterSource: "all" })
      });
    }
    return chips;
  });

  const mobileChips = $derived(activeFilterChips.filter((chip) =>
    chip.key !== "direction" && (chip.key !== "time" || (timeMode === "range" && startDate !== endDate))
  ));
  const amountChars = $derived(result
    ? maxCNYLength(result.summary.incomeCny, result.summary.expenseCny, result.summary.netCny)
    : 0);

  const filterDescription = $derived([
    timeMode === "range"
      ? transactionRangeLabel(startDate, endDate)
      : timeMode === "all" || filterYear === "all" ? "全部时间"
        : `${filterYear} 年${filterMonth === "all" ? " 全年" : ` ${filterMonth} 月`}`,
    filterDirection === "all" ? "" : filterDirection === "income" ? "收入" : "支出",
    filterCategoryId === "all" ? "" : categoryLabel(filterCategoryId),
    filterAccountId === "all" ? "" : accountLabel(filterAccountId),
    filterCurrency === "all" ? "" : currencyLabel(filterCurrency),
    filterSource === "all" ? "" : SOURCE_LABELS[filterSource]
  ].filter(Boolean).join(" / "));
</script>

{#if mobile.current}
  <div
    role="group" aria-label="收支类型"
    {@attach slidingIndicator()}
    class="view-tabs relative mb-3 grid grid-cols-3 overflow-hidden rounded-pill border border-input bg-sheet"
  >
    <span aria-hidden="true" class="almanac-indicator pointer-events-none absolute top-0 left-0 h-full bg-foreground"></span>
    {#each DIRECTIONS as direction, index (direction.id)}
      <button
        type="button"
        aria-pressed={filterDirection === direction.id}
        onclick={() => changeDirection(direction.id)}
        class={cn(
          "surface-transition focus-ring-inset relative min-h-11 font-display text-sm font-semibold",
          index > 0 && "border-l border-border",
          filterDirection === direction.id ? "text-background" : "text-muted-foreground"
        )}
      >
        {direction.label}
      </button>
    {/each}
  </div>
{/if}

<div class={mobile.current ? "almanac-sheet" : "almanac-well"}>
  <div class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 p-3 sm:p-4 lg:grid-cols-12 lg:gap-3 lg:px-5">
    <div class="relative min-w-0 lg:col-span-2">
      <Search
        class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
        aria-hidden="true"
      />
      <Input
        type="search"
        size="sm"
        enterkeyhint="search"
        placeholder="搜索备注"
        aria-label="搜索备注关键词"
        bind:value={searchInput}
        class="pl-9 max-md:min-h-11"
      />
    </div>

    <Button
      type="button"
      size="sm"
      variant={filtersOpen && !mobile.current ? "secondary" : "outline"}
      aria-expanded={mobile.current ? draft !== null : filtersOpen}
      aria-controls={mobile.current ? undefined : "transaction-filters"}
      aria-haspopup={mobile.current ? "dialog" : undefined}
      onclick={() => {
        if (mobile.current) draft = {};
        else filtersOpen = !filtersOpen;
      }}
      class={cn("gap-1.5 px-3 max-md:min-h-11 max-md:bg-sheet lg:hidden",
        mobile.current && mobileChips.length > 0 && "border-primary-signal text-primary-signal"
      )}
    >
      <SlidersHorizontal class="size-4" aria-hidden="true" />
      <span>{!mobile.current && filtersOpen ? "收起" : "筛选"}</span>
      {#if mobile.current && mobileChips.length}
        <span class="num text-xs">{mobileChips.length}</span>
      {:else if !mobile.current && activeFilterChips.length > 0 && !filtersOpen}
        <span class="num rounded-pill bg-primary px-1.5 py-0.5 font-mono text-[11px] leading-none text-primary-foreground">
          {activeFilterChips.length}
        </span>
      {/if}
    </Button>
    {#if !mobile.current && !filtersOpen}
      <div class="col-span-2 flex min-w-0 flex-wrap items-center gap-1.5 text-sm lg:hidden">
        {#if activeFilterChips.length > 0}
          {#each activeFilterChips as chip (chip.key)}
            <button
              type="button"
              onclick={chip.clear}
              aria-label={`移除筛选：${chip.label}`}
              class="surface-transition focus-ring inline-flex min-h-11 max-w-full items-center gap-1 rounded-pill border border-border bg-sheet px-2 py-1 text-left font-display text-xs font-medium text-foreground hover:border-rule-2 hover:bg-surface-hover"
            >
              <span class={["[overflow-wrap:anywhere]", chip.key === "time" && "num"]}>{chip.label}</span>
              <X class="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
            </button>
          {/each}
          <Button type="button" variant="ghost" size="sm" onclick={onReset} class="ml-auto shrink-0 gap-1 px-2 text-muted-foreground">
            <RotateCcw class="size-3.5" aria-hidden="true" />重置
          </Button>
        {:else}
          <span class="min-w-0 truncate text-muted-foreground">{filterDescription}</span>
          {#if hasActiveFilters}
            <Button type="button" variant="ghost" size="sm" onclick={onReset} class="ml-auto shrink-0 gap-1 px-2 text-muted-foreground">
              <RotateCcw class="size-3.5" aria-hidden="true" />重置
            </Button>
          {/if}
        {/if}
      </div>
    {/if}

    {#if mobile.current}
      {#if mobileChips.length}
        <div role="group" aria-label="已应用的筛选" class="col-span-full -my-1 flex min-w-0 flex-wrap gap-x-1.5">
          {#each mobileChips as chip (chip.key)}
            <button
              type="button" onclick={chip.clear} aria-label={`移除筛选：${chip.label}`}
              class="focus-ring-inset flex min-h-11 max-w-full shrink-0 items-center rounded-pill text-left text-xs text-primary-signal"
            >
              <span class="inline-flex min-h-8 items-center gap-1 rounded-pill bg-selection px-1.5 py-1">
                <span class={["[overflow-wrap:anywhere]", chip.key === "time" && "num"]}>
                  {chip.key === "time" ? transactionRangeLabel(startDate, endDate, { compact: true }) : chip.label}
                </span>
                <X class="size-3.5 shrink-0" aria-hidden="true" />
              </span>
            </button>
          {/each}
        </div>
      {/if}
      <Dialog bind:open={() => draft !== null, (open) => (draft = open ? {} : null)}>
        <DialogContent aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle>筛选流水</DialogTitle>
          </DialogHeader>
          <DialogBody class="space-y-3">
            {@render filterFields()}
            <Button
              type="button"
              variant="ghost"
              class="w-full text-muted-foreground"
              disabled={!hasDialogFilters}
              onclick={resetDialogFilters}
            >
              <RotateCcw class="size-4" aria-hidden="true" />
              <span>重置筛选</span>
            </Button>
          </DialogBody>
          <DialogFooter>
            <Button type="button" class="w-full" onclick={applyDraft}>查看流水</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    {:else}
      {@render filterFields()}
    {/if}
  </div>

  {#snippet filterFields()}
    <div id="transaction-filters" class={cn(
      "col-span-2 grid-cols-2 gap-x-2 gap-y-3 md:grid-cols-5 md:gap-y-2 lg:contents",
      mobile.current || filtersOpen ? "grid" : "hidden"
    )}>
      {#if !mobile.current}
        <div class="min-w-0 lg:col-span-2">
          <Select
            value={filterDirection}
            onValueChange={changeDirection}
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
      {/if}

      <div class="min-w-0 lg:col-span-2">
        <span class="mb-1.5 block text-sm text-muted-foreground md:hidden">分类</span>
        <Select
          value={fields.filterCategoryId}
          onValueChange={(v) => editFilters({ filterCategoryId: v })}
        >
          <SelectTrigger size="sm" aria-label="筛选分类">
            <span>{categoryLabel(fields.filterCategoryId)}</span>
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
        <span class="mb-1.5 block text-sm text-muted-foreground md:hidden">账户</span>
        <Select
          value={fields.filterAccountId}
          onValueChange={(v) => editFilters({ filterAccountId: v })}
        >
          <SelectTrigger size="sm" aria-label="筛选账户">
            <span>{accountLabel(fields.filterAccountId)}</span>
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
        <span class="mb-1.5 block text-sm text-muted-foreground md:hidden">币种</span>
        <Select
          value={fields.filterCurrency}
          onValueChange={(v) => editFilters({ filterCurrency: v })}
        >
          <SelectTrigger size="sm" aria-label="筛选币种">
            <span>{currencyLabel(fields.filterCurrency)}</span>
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

      <div class="min-w-0 lg:col-span-2">
        <span class="mb-1.5 block text-sm text-muted-foreground md:hidden">来源</span>
        <Select
          value={fields.filterSource}
          onValueChange={(value) => editFilters({ filterSource: parseSourceFilter(value) })}
        >
          <SelectTrigger size="sm" aria-label="筛选流水来源">
            <span>{SOURCE_LABELS[fields.filterSource]}</span>
          </SelectTrigger>
          <SelectContent>
            {#each Object.entries(SOURCE_LABELS) as [value, label] (value)}
              <SelectItem {value} {label}>{label}</SelectItem>
            {/each}
          </SelectContent>
        </Select>
      </div>

      {#if !mobile.current}
        <div class="col-span-full flex flex-wrap items-center gap-2 border-t border-border pt-3">
          <div
            {@attach slidingIndicator()}
            class="relative inline-flex min-h-9 w-auto overflow-hidden rounded-pill border border-input bg-sheet text-sm"
          >
            <span
              aria-hidden="true"
              class="almanac-indicator pointer-events-none absolute top-0 left-0 z-0 h-full bg-foreground"
            ></span>
            <button
              type="button"
              aria-pressed={timeMode === "ym"}
              onclick={() => onChange({ timeMode: "ym" })}
              class={cn(
                "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 flex-1 items-center justify-center whitespace-nowrap px-3 font-display text-sm font-medium pointer-coarse:min-h-11",
                timeMode === "ym"
                  ? "text-background"
                  : "text-muted-foreground hover:bg-surface-hover/60 hover:text-foreground"
              )}
            >
              按年月
            </button>
            <button
              type="button"
              aria-pressed={timeMode === "range"}
              onclick={() => onChange({ timeMode: "range" })}
              class={cn(
                "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 flex-1 items-center justify-center whitespace-nowrap border-l border-border px-3 font-display text-sm font-medium pointer-coarse:min-h-11",
                timeMode === "range"
                  ? "text-background"
                  : "text-muted-foreground hover:bg-surface-hover/60 hover:text-foreground"
              )}
            >
              自定义日期
            </button>
            <button
              type="button"
              aria-pressed={timeMode === "all"}
              onclick={() => onChange({ timeMode: "all" })}
              class={cn(
                "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 flex-1 items-center justify-center whitespace-nowrap border-l border-border px-3 font-display text-sm font-medium pointer-coarse:min-h-11",
                timeMode === "all"
                  ? "text-background"
                  : "text-muted-foreground hover:bg-surface-hover/60 hover:text-foreground"
              )}
            >
              全部时间
            </button>
          </div>

          {#if timeMode === "ym"}
            <div class="w-28">
              <Select
                value={filterYear}
                onValueChange={(v) => onChange({ filterYear: v, filterMonth: v === "all" ? "all" : filterMonth })}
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
                  onValueChange={(v) => onChange({ filterMonth: v })}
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
            <div class="grid w-auto grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-2">
              <label class="flex min-w-0 items-center gap-2">
                <span class="sr-only">开始</span>
                <Input
                  type="date"
                  size="sm"
                  aria-label="开始日期"
                  aria-invalid={invalidRange}
                  aria-describedby={invalidRange ? "range-error" : undefined}
                  value={startDate}
                  oninput={(e) => onChange({ startDate: e.currentTarget.value })}
                  class="w-40 font-mono"
                />
              </label>
              <span class="text-sm text-muted-foreground">至</span>
              <label class="flex min-w-0 items-center gap-2">
                <span class="sr-only">结束</span>
                <Input
                  type="date"
                  size="sm"
                  aria-label="结束日期"
                  aria-invalid={invalidRange}
                  aria-describedby={invalidRange ? "range-error" : undefined}
                  value={endDate}
                  oninput={(e) => onChange({ endDate: e.currentTarget.value })}
                  class="w-40 font-mono"
                />
              </label>
            </div>
          {/if}

          <div class="ml-auto flex shrink-0 items-center gap-2">
            {#if hasActiveFilters}
              <Button type="button" variant="ghost" size="sm" class="text-muted-foreground" onclick={onReset}>
                <RotateCcw class="size-3.5" aria-hidden="true" />
                <span>重置筛选</span>
              </Button>
            {/if}
            <Button type="button" variant="outline" size="sm" disabled={exporting || invalidRange} onclick={onExportCSV}>
              {#if exporting}
                <Spinner class="size-3.5" />
              {:else}
                <Download class="size-3.5" aria-hidden="true" />
              {/if}
              <span>导出 CSV</span>
            </Button>
          </div>
        </div>
      {/if}
    </div>
  {/snippet}

  <!-- Live Hairline-Ruled Summary Strip integrated inside the well -->
  {#if invalidRange}
    <div id="range-error" role="alert" class="surface-status-destructive flex w-full flex-wrap items-center justify-between gap-2 border-t px-3 py-2 text-sm sm:px-5">
      <span>结束日期不能早于开始日期。</span>
      <Button
        type="button" size="sm" variant="outline" class="ml-auto"
        onclick={() => onChange({ startDate: endDate, endDate: startDate })}
      >
        交换日期
      </Button>
    </div>
  {:else if result}
    <div
      class="summary-grid grid grid-cols-2 border-t border-border bg-sheet/60 md:grid-cols-4"
      style:--amount-chars={amountChars}
      data-long={amountChars > 16}
    >
      <div class="min-w-0 px-2 py-2 min-[360px]:px-3 sm:py-3 lg:px-5">
        <div class="font-body text-sm text-muted-foreground">{mobile.current ? "收入" : "筛选总收入"}</div>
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
        <div class="font-body text-sm text-muted-foreground">{mobile.current ? "支出" : "筛选总支出"}</div>
        <div class="num mt-0.5 font-mono text-base font-medium text-primary-signal md:text-foreground">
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
        <div class="font-body text-sm text-muted-foreground">{mobile.current ? "净额" : "筛选净额"}</div>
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
        <div class="font-body text-sm text-muted-foreground">{mobile.current ? "笔数" : "匹配笔数"}</div>
        <div class="num mt-0.5 font-mono text-base font-medium text-foreground">
          {result.summary.count}<span class="hidden md:inline"> 笔</span>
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
        <div class="px-2 py-2 min-[360px]:px-3 sm:py-3 lg:px-5">
          <div class="almanac-skeleton h-5 w-20"></div>
          <div class="almanac-skeleton mt-0.5 h-6 w-24"></div>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  @media (width < 48rem) {
    #transaction-filters > div {
      display: grid;
      grid-template-rows: auto 1fr;
    }
  }
  @media (width < 64rem) {
    #transaction-filters > div:not(.col-span-full) :global([role="combobox"]) {
      height: auto;
      min-height: 2.75rem;
      padding-inline: var(--space-xs);
      column-gap: var(--space-2xs);
      text-align: left;
    }
    #transaction-filters > div:not(.col-span-full) :global([role="combobox"] > span) {
      white-space: normal;
      overflow-wrap: anywhere;
    }
  }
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
  @media (width < 48rem) {
    .summary-grid > div:nth-child(3) { border-left: 0; }
    .summary-grid > div:nth-child(n+3) { border-top: 1px solid var(--border); }
  }
  @media (width < 23rem) {
    .summary-grid[data-long="true"] { grid-template-columns: 1fr; }
    .summary-grid[data-long="true"] > div {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr);
      align-items: baseline;
    }
    .summary-grid[data-long="true"] > div + div {
      border-left: 0;
      border-top: 1px solid var(--border);
    }
    .summary-grid[data-long="true"] > div > :not(:first-child) {
      grid-column: 2;
      text-align: right;
    }
  }
</style>
