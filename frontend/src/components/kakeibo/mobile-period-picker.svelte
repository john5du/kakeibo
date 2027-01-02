<script lang="ts">
  import { ChevronDown, ChevronLeft, ChevronRight, RotateCcw } from "@lucide/svelte";
  import { Button } from "@/components/ui/button";
  import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
  import { Input } from "@/components/ui/input";
  import SegmentedFilter from "@/components/ui/segmented-filter.svelte";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import { maxSelectableLedgerMonth, selectableLedgerYears } from "@/lib/analytics";
  import { ledgerToday } from "@/lib/format";
  import {
    invalidTransactionRange,
    selectTransactionPeriod,
    selectTransactionRange,
    transactionFilterYears,
    type TransactionFilterState
  } from "@/lib/transactions-filter";

  let {
    view,
    year = $bindable(),
    month = $bindable(),
    filters = $bindable(),
    availableYears
  }: {
    view: "monthly" | "yearly" | "transactions";
    year: number;
    month: number;
    filters: TransactionFilterState;
    availableYears: number[];
  } = $props();

  const today = ledgerToday();
  const months = Array.from({ length: 12 }, (_, i) => i + 1);
  const transactions = $derived(view === "transactions");
  const byRange = $derived(transactions && filters.timeMode === "range");
  const rangeDate = $derived(byRange ? filters.startDate || filters.endDate : "");
  const selectedYear = $derived(transactions
    ? Number(rangeDate.slice(0, 4)) || Number(filters.filterYear) || today.year
    : year);
  const selectedMonth = $derived(transactions ? Number(filters.filterMonth) || 0 : month);
  const byPeriod = $derived(!transactions || (filters.timeMode === "ym" && filters.filterYear !== "all"));
  const title = $derived.by(() => {
    if (byRange && rangeDate) return filters.startDate === filters.endDate ? rangeDate : "日期范围";
    if (!byPeriod) return "全部时间";
    if (view === "yearly") return `${year} 年`;
    return `${selectedYear} 年 ${selectedMonth ? selectedMonth + " 月" : "全年"}`;
  });

  let open = $state(false);
  let rangeMode = $state(false);
  let startDate = $state("");
  let endDate = $state("");
  const invalidRange = $derived(invalidTransactionRange({ timeMode: "range", startDate, endDate }));
  let browsingYear = $state(today.year);
  const years = $derived(transactions
    ? transactionFilterYears(availableYears, String(selectedYear))
    : selectableLedgerYears(availableYears, view === "monthly" ? browsingYear : undefined, today)
  );
  const maxMonth = $derived(transactions ? 12 : maxSelectableLedgerMonth(browsingYear, today));
  const highlightedMonth = $derived(byPeriod && selectedYear === browsingYear ? selectedMonth : -1);
  const index = $derived(years.indexOf(browsingYear));
  const previousYear = $derived(transactions ? years[index + 1] : browsingYear - 1);
  const nextYear = $derived(transactions ? years[index - 1] : browsingYear + 1);

  function chooseRange(start: string, end: string) {
    filters = selectTransactionRange(filters, start, end);
    open = false;
  }

  function choose(y: number, m?: number) {
    if (transactions) {
      filters = selectTransactionPeriod(filters, y, m);
    } else {
      year = y;
      if (m) month = m;
    }
    open = false;
  }
</script>

<button
  type="button"
  class="focus-ring-inset inline-flex h-11 min-w-0 items-center justify-center gap-2 justify-self-center rounded-pill font-display text-base font-medium min-[360px]:text-[17px]"
  aria-label={`${title}，选择日期`}
  aria-haspopup="dialog"
  aria-expanded={open}
  onclick={() => {
    browsingYear = selectedYear;
    rangeMode = byRange;
    startDate = byRange ? filters.startDate : "";
    endDate = byRange ? filters.endDate : "";
    open = true;
  }}
>
  <img src="/icon.svg" alt="" width={23} height={23} />
  <span class="num truncate">{title}</span>
  <ChevronDown class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
</button>

<Dialog bind:open>
  <DialogContent aria-describedby={undefined}>
    <DialogHeader>
      <DialogTitle>{transactions ? "选择日期" : view === "yearly" ? "选择年份" : "选择月份"}</DialogTitle>
    </DialogHeader>
    <DialogBody class={transactions && rangeMode ? "space-y-3" : "space-y-3 pb-[max(1rem,env(safe-area-inset-bottom))]"}>
      {#if transactions}
        <SegmentedFilter
          label="日期选择方式"
          class="grid grid-cols-2 text-sm"
          options={[{ id: "ym", label: "按年月" }, { id: "range", label: "按日期范围" }]}
          value={rangeMode ? "range" : "ym"}
          onSelect={(id) => (rangeMode = id === "range")}
        />
      {/if}
      {#if transactions && rangeMode}
        <div class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,10.5rem),1fr))] gap-3">
          <label class="grid min-w-0 gap-1.5 text-sm font-medium">
            开始日期
            <Input type="date" class="num" bind:value={startDate} aria-invalid={invalidRange} />
          </label>
          <label class="grid min-w-0 gap-1.5 text-sm font-medium">
            结束日期
            <Input type="date" class="num" bind:value={endDate} aria-invalid={invalidRange} />
          </label>
        </div>
        {#if invalidRange}
          <div role="alert" class="flex flex-wrap items-center justify-between gap-x-2 text-sm text-destructive-muted">
            结束日期不能早于开始日期。
            <Button type="button" variant="outline" size="sm" onclick={() => ([startDate, endDate] = [endDate, startDate])}>交换日期</Button>
          </div>
        {:else}
          <p class="text-xs text-muted-foreground">可只填开始或结束日期。两项都留空时查看全部流水。</p>
        {/if}
      {:else if view === "yearly"}
        <div class="grid gap-2" style:grid-template-columns={`repeat(${Math.min(3, years.length)}, minmax(0, 1fr))`}>
          {#each years as y (y)}
            <Button
              type="button"
              variant={year === y ? "default" : "secondary"}
              aria-pressed={year === y}
              class="num px-1"
              onclick={() => choose(y)}
            >{y} 年</Button>
          {/each}
        </div>
      {:else}
        <div class="flex items-center gap-2">
          <Button
            type="button" size="icon-sm" variant="secondary" aria-label="上一年"
            disabled={!previousYear || previousYear < 1970}
            onclick={() => (browsingYear = previousYear)}
          >
            <ChevronLeft class="size-4" aria-hidden="true" />
          </Button>
          <Select value={String(browsingYear)} onValueChange={(v) => { if (v) browsingYear = Number(v); }}>
            <SelectTrigger aria-label="选择年份" class="justify-center">
              <span class="num">{browsingYear} 年</span>
            </SelectTrigger>
            <SelectContent>
              {#each years as y (y)}
                <SelectItem value={String(y)} label={`${y} 年`}>{y} 年</SelectItem>
              {/each}
            </SelectContent>
          </Select>
          <Button
            type="button" size="icon-sm" variant="secondary" aria-label="下一年"
            disabled={!nextYear || (!transactions && nextYear > today.year)}
            onclick={() => (browsingYear = nextYear)}
          >
            <ChevronRight class="size-4" aria-hidden="true" />
          </Button>
        </div>
        {#if transactions}
          <div class="grid grid-cols-2 gap-2">
            <Button type="button" class="px-1" variant={!byPeriod && !byRange ? "default" : "outline"}
              aria-pressed={!byPeriod && !byRange} onclick={() => chooseRange("", "")}>全部时间</Button>
            <Button type="button" class="num px-1" variant={highlightedMonth === 0 ? "default" : "outline"}
              aria-pressed={highlightedMonth === 0} onclick={() => choose(browsingYear)}>{browsingYear} 年全年</Button>
          </div>
        {/if}
        <div class="grid grid-cols-4 gap-2">
          {#each months as m (m)}
            <Button
              type="button"
              class="num px-1"
              variant={highlightedMonth === m ? "default" : "secondary"}
              disabled={m > maxMonth}
              aria-pressed={highlightedMonth === m}
              onclick={() => choose(browsingYear, m)}
            >{m} 月</Button>
          {/each}
        </div>
        <Button type="button" variant="ghost" class="w-full" onclick={() => choose(today.year, today.month)}>
          <RotateCcw class="size-4" aria-hidden="true" />返回本月
        </Button>
      {/if}
    </DialogBody>
    {#if transactions && rangeMode}
      <DialogFooter>
        <Button type="button" disabled={invalidRange} onclick={() => chooseRange(startDate, endDate)}>查看流水</Button>
      </DialogFooter>
    {/if}
  </DialogContent>
</Dialog>
