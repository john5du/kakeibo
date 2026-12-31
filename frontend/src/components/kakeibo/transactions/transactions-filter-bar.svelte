<script lang="ts">
  import { Download, RotateCcw, Search, SlidersHorizontal, X } from "@lucide/svelte";

  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import {
    formatCNY,
    formatForeign,
    formatImpliedRate,
    isNegativeDecimal,
    ledgerToday,
    maxCNYLength
  } from "@/lib/format";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import {
    parseSourceFilter,
    SOURCE_LABELS,
    type SourceFilter,
    type TimeMode
  } from "@/lib/transactions-filter";
  import type {
    Account,
    Category,
    CurrencySummary,
    TransactionListResult
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const MONTHS = Array.from({ length: 12 }, (_, idx) => idx + 1);

  let {
    searchInput = $bindable(""),
    filtersOpen = $bindable(false),
    timeMode = $bindable<TimeMode>("ym"),
    filterYear = $bindable(""),
    filterMonth = $bindable("all"),
    startDate = $bindable(""),
    endDate = $bindable(""),
    filterDirection = $bindable("all"),
    filterCategoryId = $bindable("all"),
    filterAccountId = $bindable("all"),
    filterCurrency = $bindable("all"),
    filterSource = $bindable<SourceFilter>("all"),
    page = $bindable(1),
    categories,
    accounts,
    yearOptions,
    currencyFilterOptions,
    invalidRange,
    hasActiveFilters,
    result,
    activeForeignSummaries,
    loading,
    exporting,
    onExportCSV,
    onReset
  }: {
    searchInput: string;
    filtersOpen: boolean;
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
    page: number;
    categories: Category[];
    accounts: Account[];
    yearOptions: number[];
    currencyFilterOptions: string[];
    invalidRange: boolean;
    hasActiveFilters: boolean;
    result: TransactionListResult | null;
    activeForeignSummaries: CurrencySummary[];
    loading: boolean;
    exporting: boolean;
    onExportCSV: () => void;
    onReset: () => void;
  } = $props();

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

  const defaultYear = String(ledgerToday().year);

  const activeFilterChips = $derived.by(() => {
    const chips: { key: string; label: string; clear: () => void }[] = [];
    const isCustomTime =
      timeMode === "range" ||
      timeMode === "all" ||
      filterMonth !== "all" ||
      filterYear !== defaultYear;
    if (isCustomTime) {
      const timeLabel =
        timeMode === "range"
          ? `${startDate || "不限"} ~ ${endDate || "不限"}`
          : timeMode === "all" || filterYear === "all"
            ? "全部时间"
            : `${filterYear} 年${filterMonth === "all" ? "" : ` ${filterMonth} 月`}`;
      chips.push({
        key: "time",
        label: timeLabel,
        clear: () => {
          timeMode = "ym";
          filterYear = defaultYear;
          filterMonth = "all";
          startDate = "";
          endDate = "";
          page = 1;
        }
      });
    }
    if (filterDirection !== "all") {
      chips.push({
        key: "direction",
        label: filterDirection === "income" ? "仅收入" : "仅支出",
        clear: () => {
          filterDirection = "all";
          page = 1;
        }
      });
    }
    if (filterCategoryId !== "all") {
      chips.push({
        key: "category",
        label: selectedCategoryLabel,
        clear: () => {
          filterCategoryId = "all";
          page = 1;
        }
      });
    }
    if (filterAccountId !== "all") {
      chips.push({
        key: "account",
        label: selectedAccountLabel,
        clear: () => {
          filterAccountId = "all";
          page = 1;
        }
      });
    }
    if (filterCurrency !== "all") {
      chips.push({
        key: "currency",
        label: selectedCurrencyLabel,
        clear: () => {
          filterCurrency = "all";
          page = 1;
        }
      });
    }
    if (filterSource !== "all") {
      chips.push({
        key: "source",
        label: SOURCE_LABELS[filterSource],
        clear: () => {
          filterSource = "all";
          page = 1;
        }
      });
    }
    return chips;
  });

  const filterDescription = $derived([
    timeMode === "range"
      ? `${startDate || "不限起始"} 至 ${endDate || "不限结束"}`
      : timeMode === "all" || filterYear === "all" ? "全部时间"
        : `${filterYear} 年${filterMonth === "all" ? " 全年" : ` ${filterMonth} 月`}`,
    filterDirection === "all" ? "" : filterDirection === "income" ? "收入" : "支出",
    filterCategoryId === "all" ? "" : selectedCategoryLabel,
    filterAccountId === "all" ? "" : selectedAccountLabel,
    filterCurrency === "all" ? "" : selectedCurrencyLabel,
    filterSource === "all" ? "" : SOURCE_LABELS[filterSource]
  ].filter(Boolean).join(" / "));
</script>

{#snippet exportButton()}
  <Button type="button" variant="outline" size="sm" disabled={exporting || invalidRange} onclick={onExportCSV}>
    {#if exporting}
      <Spinner class="size-3.5" />
    {:else}
      <Download class="size-3.5" aria-hidden="true" />
    {/if}
    <span>导出 CSV</span>
  </Button>
{/snippet}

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
      <span>{filtersOpen ? "收起" : "筛选"}</span>
      {#if activeFilterChips.length > 0 && !filtersOpen}
        <span class="num rounded-pill bg-primary px-1.5 py-0.5 font-mono text-[11px] leading-none text-primary-foreground">
          {activeFilterChips.length}
        </span>
      {/if}
    </Button>
    {#if !filtersOpen}
      <div class="col-span-2 flex min-w-0 flex-wrap items-center gap-1.5 text-sm lg:hidden">
        {#if activeFilterChips.length > 0}
          {#each activeFilterChips as chip (chip.key)}
            <button
              type="button"
              onclick={chip.clear}
              aria-label={`移除筛选：${chip.label}`}
              class="surface-transition focus-ring inline-flex min-h-11 max-w-full items-center gap-1 rounded-pill border border-border bg-sheet px-2 py-1 text-left font-display text-xs font-medium text-foreground hover:border-rule-2 hover:bg-surface-hover"
            >
              <span class="[overflow-wrap:anywhere]">{chip.label}</span>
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

    <div id="transaction-filters" class={cn(
      "col-span-2 grid-cols-2 gap-2 md:grid-cols-5 lg:contents",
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

      <div class="min-w-0 max-md:col-span-2 lg:col-span-2">
        <Select
          value={filterSource}
          onValueChange={(value) => {
            filterSource = parseSourceFilter(value);
            page = 1;
          }}
        >
          <SelectTrigger size="sm" aria-label="筛选流水来源">
            <span>{SOURCE_LABELS[filterSource]}</span>
          </SelectTrigger>
          <SelectContent>
            {#each Object.entries(SOURCE_LABELS) as [value, label] (value)}
              <SelectItem {value} {label}>{label}</SelectItem>
            {/each}
          </SelectContent>
        </Select>
      </div>

      <div class="col-span-full flex flex-wrap items-center gap-2 border-t border-border pt-3">
        <div
          {@attach slidingIndicator()}
          class="relative inline-flex min-h-9 w-full overflow-hidden rounded-pill border border-input bg-sheet text-sm sm:w-auto"
        >
          <span
            aria-hidden="true"
            class="almanac-indicator pointer-events-none absolute top-0 left-0 z-0 h-full bg-foreground"
          ></span>
          <button
            type="button"
            aria-pressed={timeMode === "ym"}
            onclick={() => {
              timeMode = "ym";
              page = 1;
            }}
            class={cn(
              "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 flex-1 items-center justify-center whitespace-nowrap px-1 font-display text-sm font-medium pointer-coarse:min-h-11 sm:px-3",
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
            onclick={() => {
              timeMode = "range";
              page = 1;
            }}
            class={cn(
              "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 flex-1 items-center justify-center whitespace-nowrap border-l border-border px-1 font-display text-sm font-medium pointer-coarse:min-h-11 sm:px-3",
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
            onclick={() => {
              timeMode = "all";
              page = 1;
            }}
            class={cn(
              "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 flex-1 items-center justify-center whitespace-nowrap border-l border-border px-1 font-display text-sm font-medium pointer-coarse:min-h-11 sm:px-3",
              timeMode === "all"
                ? "text-background"
                : "text-muted-foreground hover:bg-surface-hover/60 hover:text-foreground"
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
          <div class="grid w-full gap-2 sm:w-auto sm:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] sm:items-center">
            <label class="flex min-w-0 items-center gap-2">
              <span class="shrink-0 text-sm sm:sr-only">开始</span>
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
            <span class="hidden text-sm text-muted-foreground sm:inline">至</span>
            <label class="flex min-w-0 items-center gap-2">
              <span class="shrink-0 text-sm sm:sr-only">结束</span>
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

        <div class="ml-auto flex shrink-0 items-center gap-2">
          {#if hasActiveFilters}
            <Button type="button" variant="ghost" size="sm" onclick={onReset} class="text-muted-foreground">
              <RotateCcw class="size-3.5" aria-hidden="true" />
              <span>重置筛选</span>
            </Button>
          {/if}
          {@render exportButton()}
        </div>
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
        <div class="px-2 py-2 min-[360px]:px-3 sm:py-3 lg:px-5">
          <div class="almanac-skeleton h-5 w-20"></div>
          <div class="almanac-skeleton mt-0.5 h-6 w-24"></div>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  @media (width < 64rem) {
    #transaction-filters > div:not(.col-span-full) :global([role="combobox"]) {
      height: 100%;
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
</style>
