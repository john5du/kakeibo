<script lang="ts">
  import { decimalToNumber, formatCNY } from "@/lib/format";

  let { days, activeDate, onSelect }: {
    days: { date: string; amountCny: string }[];
    activeDate: string | null;
    onSelect: (date: string | null) => void;
  } = $props();

  let viewportWidth = $state(0);
  let dayWidth = $state(0);

  const peak = $derived(days.reduce((max, day) => Math.max(max, decimalToNumber(day.amountCny)), 0));
  const crossYear = $derived(days[0]?.date.slice(0, 4) !== days.at(-1)?.date.slice(0, 4));
  // Fit whole columns, including when the font loads or the user enlarges text.
  const labelLength = $derived(Math.max(crossYear ? 10 : 8, formatCNY(peak).length));
  const visibleDays = $derived(dayWidth ? Math.max(1, Math.min(days.length, Math.floor(viewportWidth / dayWidth))) : 1);
</script>

<section class="almanac-sheet min-w-0">
  <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-2 px-4 py-3 sm:px-6">
    <h2 class="text-base">每日花费</h2>
    <span class="text-sm text-muted-foreground">{days.length} 个消费日，点选筛选明细</span>
  </div>
  <div class="relative mx-2 snap-x snap-mandatory overflow-x-auto py-3 sm:mx-4" bind:clientWidth={viewportWidth}>
    <span aria-hidden="true" class="num invisible absolute h-0 text-xs"
      style:width="calc({labelLength}ch + 1rem)" bind:clientWidth={dayWidth}></span>
    <div class="grid grid-flow-col" style:grid-auto-columns="calc(100% / {visibleDays})">
      {#each days as day (day.date)}
        <button type="button" aria-pressed={activeDate === day.date}
          class="group focus-ring-inset num flex snap-start flex-col items-center px-1.5 py-1 text-xs hover:bg-surface-subtle/60 aria-pressed:bg-selection"
          onclick={() => onSelect(activeDate === day.date ? null : day.date)}>
          <span class="flex h-32 w-full flex-col items-center justify-end gap-1 border-b border-rule-2">
            <span class="whitespace-nowrap">{formatCNY(day.amountCny)}</span>
            <span class="day-bar w-1/2 max-w-16 bg-info group-aria-pressed:bg-primary-signal"
              style:min-height={decimalToNumber(day.amountCny) > 0 ? "2px" : "0"}
              style:height={`${peak ? decimalToNumber(day.amountCny) / peak * 75 : 0}%`}></span>
          </span>
          <span class="mt-2">{crossYear ? day.date : day.date.slice(5)}</span>
        </button>
      {/each}
    </div>
  </div>
  {#if days.length > visibleDays}
    <div class="border-t border-border bg-surface-subtle/25 px-4 py-1.5 text-center font-body text-xs text-muted-foreground">
      左右滑动查看更多日期
    </div>
  {/if}
</section>

<style>
  .day-bar {
    transform-origin: 50% 100%;
    transition: height var(--dur-chart) var(--ease-expo-out), background-color var(--dur-micro) ease;
    animation: almanac-bar-rise var(--dur-chart) var(--ease-expo-out) both;
  }
  @media (prefers-reduced-motion: reduce) {
    .day-bar {
      transition: none;
      animation: none;
    }
  }
</style>
