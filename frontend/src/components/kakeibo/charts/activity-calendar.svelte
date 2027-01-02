<script lang="ts">
  import { ChevronRight } from "@lucide/svelte";
  import { firstWeekdayOfMonth } from "@/lib/entry";
  import { decimalToNumber, formatCNY } from "@/lib/format";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import type { MonthlyAnalytics } from "@/lib/types";

  let { data, period = $bindable(), onSelect }: {
    data: MonthlyAnalytics;
    period: number;
    onSelect: (day: number) => void;
  } = $props();

  let income = $state(false);
  let previewTouch = false;
  const field = $derived(income ? "incomeCny" : "expenseCny");
  const peak = $derived(Math.max(...data.days.map((day) => decimalToNumber(day[field]))));
  const firstColumn = $derived(firstWeekdayOfMonth(data.year, data.month) + 1);
  const active = $derived(data.days[period - 1]);

  function level(value: string) {
    const amount = decimalToNumber(value);
    return peak && amount ? Math.ceil(4 * Math.sqrt(amount / peak)) : 0;
  }
</script>

<section class={["almanac-sheet flex min-w-0 flex-col", { income }]}>
  <div class="flex min-h-[3.25rem] flex-wrap items-center justify-between gap-2 border-b border-border px-4 sm:px-6">
    <h2 class="text-base">收支日历</h2>
    <div {@attach slidingIndicator()} class="relative flex self-stretch text-sm font-medium">
      <span
        aria-hidden="true"
        class="almanac-indicator pointer-events-none absolute bottom-0 left-0 h-[2px]"
        style:background="var(--tone)"
      ></span>
      {#each ["支出", "收入"] as label, i (label)}
        <button type="button" class="surface-transition focus-ring-inset min-h-11 px-3 font-display text-muted-foreground hover:text-foreground sm:min-h-[3.25rem]"
          aria-pressed={income === Boolean(i)} onclick={() => (income = Boolean(i))}>{label}</button>
      {/each}
    </div>
  </div>
  <div class="flex flex-1 flex-col gap-1 px-1 py-3 min-[375px]:px-2 min-[380px]:px-3 min-[420px]:px-4 sm:px-6">
    <div class="grid grid-cols-7 gap-0.5 min-[420px]:gap-1 text-center text-xs text-muted-foreground">
      {#each ["一", "二", "三", "四", "五", "六", "日"] as weekday (weekday)}
        <span>{weekday}</span>
      {/each}
    </div>
    <div class="grid flex-1 auto-rows-fr grid-cols-7 gap-0.5 min-[420px]:gap-1">
      {#each data.days as day (day.day)}
        <button
          type="button"
          class={["day num min-h-11 min-w-0 text-sm sm:min-h-8 pointer-coarse:min-h-11", { current: day.day === period }]}
          style:grid-column-start={day.day === 1 ? firstColumn : undefined}
          data-level={level(day[field])}
          aria-label={`${data.month} 月 ${day.day} 日，收入 ${formatCNY(day.incomeCny)}，支出 ${formatCNY(day.expenseCny)}，${day.count} 笔流水`}
          onpointerenter={(e) => { if (e.pointerType === "mouse") period = day.day; }}
          onpointerdown={(e) => {
            previewTouch = e.pointerType === "touch" && period !== day.day;
          }}
          onfocus={() => (period = day.day)}
          onclick={() => {
            period = day.day;
            if (!previewTouch) onSelect(day.day);
            previewTouch = false;
          }}
        >{day.day}</button>
      {/each}
    </div>
    <div class="flex items-center justify-end gap-1 pt-1 text-xs text-muted-foreground">
      {#if peak}
        <span>少</span>
        {#each [1, 2, 3, 4] as step (step)}
          <span class="size-3" data-level={step}></span>
        {/each}
        <span>多</span>
      {:else}
        本月暂无{income ? "收入" : "支出"}
      {/if}
    </div>
  </div>
  <div class="flex min-h-[3.25rem] flex-wrap items-center justify-between gap-2 border-t border-border bg-surface-subtle/30 px-4 py-1.5 text-sm sm:px-6">
    <button
      type="button"
      class="focus-ring-inset inline-flex min-h-9 items-center gap-1 font-display font-semibold hover:text-primary-signal pointer-coarse:min-h-11"
      onclick={() => onSelect(period)}
    >
      {period} 日流水 <span class="ml-1 text-xs font-normal text-muted-foreground"><span class="num">{active.count}</span> 笔</span>
      <ChevronRight class="size-3.5" aria-hidden="true" />
    </button>
    <span class="ml-auto text-right text-xs text-muted-foreground">{income ? "收入" : "支出"}
      <span class={["num ml-1 text-sm font-medium", income ? "text-success-muted" : "text-primary-signal"]}>{formatCNY(active[field])}</span>
    </span>
  </div>
</section>

<style>
  section { --tone: var(--color-accent-signal); }
  section.income { --tone: var(--color-success); }
  [aria-pressed="true"] { color: var(--tone); }
  .day {
    transition:
      background-color 240ms ease,
      color 240ms ease,
      transform 160ms var(--ease-expo-out);
  }
  [data-level="0"] { background: color-mix(in oklab, var(--color-paper) 50%, transparent); }
  [data-level="1"] { background: color-mix(in oklab, var(--tone) 18%, var(--color-sheet)); }
  [data-level="2"] { background: color-mix(in oklab, var(--tone) 32%, var(--color-sheet)); }
  [data-level="3"] { background: color-mix(in oklab, var(--tone) 50%, var(--color-sheet)); }
  :global(:root.dark) [data-level="1"],
  :global([data-mode="dark"]) [data-level="1"] { background: color-mix(in oklab, var(--tone) 16%, var(--color-sheet)); }
  :global(:root.dark) [data-level="2"],
  :global([data-mode="dark"]) [data-level="2"] { background: color-mix(in oklab, var(--tone) 28%, var(--color-sheet)); }
  :global(:root.dark) [data-level="3"],
  :global([data-mode="dark"]) [data-level="3"] { background: color-mix(in oklab, var(--tone) 44%, var(--color-sheet)); }
  [data-level="4"] { background: var(--tone); color: var(--color-sheet); }
  .day.current, .day:focus-visible { outline: 2px solid var(--color-ink); outline-offset: -2px; }
  [data-level="4"].current { box-shadow: inset 0 0 0 2px var(--color-ink), inset 0 0 0 3px var(--color-sheet); }
  @media (prefers-reduced-motion: reduce) {
    .day {
      transition: none;
    }
  }
</style>
