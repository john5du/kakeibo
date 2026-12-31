<script lang="ts">
  import { ChevronLeft, ChevronRight, RotateCcw } from "@lucide/svelte";
  import { Button } from "@/components/ui/button";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import {
    clampLedgerPeriod,
    clampRecordedLedgerYear,
    maxSelectableLedgerMonth,
    selectableLedgerYears,
    stepLedgerPeriod,
    stepRecordedLedgerYear
  } from "@/lib/analytics";
  import { ledgerToday } from "@/lib/format";

  let {
    year = $bindable(),
    month = $bindable(),
    availableYears
  }: {
    year: number;
    month?: number;
    availableYears: number[];
  } = $props();

  const today = ledgerToday();
  const months = Array.from({ length: 12 }, (_, i) => i + 1);
  const monthly = $derived(month !== undefined);
  const years = $derived(selectableLedgerYears(availableYears, monthly ? year : undefined, today));
  const maxMonth = $derived(maxSelectableLedgerMonth(year, today));
  const isCurrent = $derived(year === today.year && (!monthly || month === today.month));
  const atEarliest = $derived(
    monthly ? year <= 1970 && month === 1 : !years.some((y) => y < year)
  );
  const atLatest = $derived(
    monthly
      ? year > today.year || (year === today.year && (month ?? 12) >= today.month)
      : !years.some((y) => y > year)
  );

  function step(delta: number) {
    if (month === undefined) {
      year = stepRecordedLedgerYear(year, delta, availableYears, today);
      return;
    }
    const next = stepLedgerPeriod({ year, month }, delta, today);
    year = next.year;
    if (next.month !== undefined) month = next.month;
  }

  function resetPeriod() {
    year = today.year;
    if (monthly) month = today.month;
  }
</script>

<div class="flex w-full items-center gap-1 min-[360px]:gap-1.5 sm:w-auto sm:shrink-0">
  <Button
    type="button"
    variant="secondary"
    size="icon-sm"
    aria-label={monthly ? "上一个月" : "上一年"}
    disabled={atEarliest}
    onclick={() => step(-1)}
  >
    <ChevronLeft class="size-4" aria-hidden="true" />
  </Button>
  <div class="min-w-0 flex-[1.2] sm:w-28 sm:flex-none">
    <Select
      value={String(year)}
      onValueChange={(v) => {
        if (!v) return;
        if (month === undefined) {
          year = clampRecordedLedgerYear(Number(v), availableYears, today);
          return;
        }
        const next = clampLedgerPeriod(Number(v), month, today);
        year = next.year;
        month = next.month;
      }}
      items={years.map((y) => ({ value: String(y), label: `${y} 年` }))}
    >
      <SelectTrigger size="sm" aria-label="选择年份" class="justify-center gap-0 px-0.5 min-[360px]:gap-1 min-[360px]:px-1.5 min-[380px]:px-2 sm:justify-between sm:px-3">
        <span class="num">{year}<span class={monthly ? "max-[360px]:hidden" : undefined}> 年</span></span>
      </SelectTrigger>
      <SelectContent>
        {#each years as y (y)}
          <SelectItem value={String(y)} label={`${y} 年`}>
            <span class="num">{y} 年</span>
          </SelectItem>
        {/each}
      </SelectContent>
    </Select>
  </div>
  {#if monthly}
    <div class="min-w-0 flex-1 sm:w-24 sm:flex-none">
      <Select
        value={String(month)}
        onValueChange={(v) => {
          if (!v) return;
          month = clampLedgerPeriod(year, Number(v), today).month;
        }}
        items={months.map((m) => ({ value: String(m), label: `${m} 月`, disabled: m > maxMonth }))}
      >
        <SelectTrigger size="sm" aria-label="选择月份" class="justify-center gap-0 px-0.5 min-[360px]:gap-1 min-[360px]:px-1.5 min-[380px]:px-2 sm:justify-between sm:px-3">
          <span class="num">{month}<span class="max-[360px]:hidden"> 月</span></span>
        </SelectTrigger>
        <SelectContent>
          {#each months as m (m)}
            <SelectItem value={String(m)} label={`${m} 月`} disabled={m > maxMonth}>
              <span class="num">{m} 月</span>
            </SelectItem>
          {/each}
        </SelectContent>
      </Select>
    </div>
  {/if}
  <Button
    type="button"
    variant="secondary"
    size="icon-sm"
    aria-label={monthly ? "下一个月" : "下一年"}
    disabled={atLatest}
    onclick={() => step(1)}
  >
    <ChevronRight class="size-4" aria-hidden="true" />
  </Button>
  <Button
    type="button"
    variant={isCurrent ? "secondary" : "outline"}
    size="sm"
    class="shrink-0 px-2 sm:px-3"
    disabled={isCurrent}
    aria-label={isCurrent
      ? monthly ? "当前已是本月" : "当前已是今年"
      : monthly ? "返回本月" : "返回今年"}
    title={isCurrent
      ? monthly ? "当前已是本月" : "当前已是今年"
      : monthly ? "返回本月" : "返回今年"}
    onclick={resetPeriod}
  >
    <RotateCcw class="size-3.5" aria-hidden="true" />
    <span class="hidden lg:inline">{monthly ? "本月" : "今年"}</span>
  </Button>
</div>
