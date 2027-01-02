<script lang="ts">
  import { ChevronDown, ChevronRight } from "@lucide/svelte";
  import RollingNumber from "@/components/ui/rolling-number.svelte";
  import { travelTotals } from "@/lib/analytics";
  import { decimalToNumber, formatCNY, maxCNYLength } from "@/lib/format";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import type { TripSummary } from "@/lib/types";

  let { trips, onSelect }: { trips: TripSummary[]; onSelect: (id: number) => void } = $props();

  let posted = $state(false);
  let expanded = $state(false);
  const totals = $derived(travelTotals(trips));
  const metrics = $derived([
    { label: "全部行程花费", amount: totals.total, note: `共 ${trips.length} 次旅行`, color: "text-primary-signal" },
    { label: "同行分摊返还", amount: totals.split, note: "已结账行程", color: "text-success-muted" },
    { label: "已入主账", amount: totals.posted, note: "按实际入账金额", color: "text-foreground" }
  ]);
  const ranked = $derived(trips
    .filter((trip) => !posted || trip.status === "settled")
    .map((trip) => ({ trip, amount: posted ? trip.settlementAmountCny ?? "0" : trip.totalCny }))
    .sort((a, b) => decimalToNumber(b.amount) - decimalToNumber(a.amount)));
  const peak = $derived(decimalToNumber(ranked[0]?.amount));
</script>

<div class="almanac-sheet">
  <dl class="ledger-grid"
    style:--amount-chars={maxCNYLength(totals.total, totals.split, totals.posted)}>
    {#each metrics as metric (metric.label)}
      <div class="ledger-metric text-sm text-muted-foreground [overflow-wrap:anywhere]">
        <dt>{metric.label}</dt>
        <dd class="ledger-total num {metric.color}">
          <RollingNumber value={formatCNY(metric.amount)} />
        </dd>
        <dd class="text-xs sm:text-sm">{metric.note}</dd>
      </div>
    {/each}
  </dl>
</div>

<section class="almanac-sheet">
  <div class="flex min-h-[3.25rem] flex-wrap items-center justify-between gap-2 border-b border-border px-4 sm:px-6">
    <h2 class="text-base">行程花费对比</h2>
    <div {@attach slidingIndicator()} class="relative flex self-stretch text-sm font-medium">
      <span
        aria-hidden="true"
        class="almanac-indicator pointer-events-none absolute bottom-0 left-0 h-[2px] bg-primary-signal"
      ></span>
      {#each ["总花费", "已入账"] as label, i (label)}
        <button type="button" class="surface-transition focus-ring-inset min-h-[3.25rem] px-2 font-display text-muted-foreground hover:text-foreground aria-pressed:text-primary-signal pointer-coarse:min-h-11 sm:px-3"
          aria-pressed={posted === Boolean(i)} onclick={() => (posted = Boolean(i))}>{label}</button>
      {/each}
    </div>
  </div>
  {#if !ranked.length}
    <p class="empty-state p-6 text-center text-sm text-muted-foreground">暂无已结账行程</p>
  {:else}
    <div class="py-2">
      {#each ranked.slice(0, expanded ? undefined : 5) as { trip, amount } (trip.id)}
        <button type="button" onclick={() => onSelect(trip.id)}
          class="group comparison surface-transition focus-ring-inset grid min-h-11 w-full items-center gap-x-4 gap-y-1 px-4 py-2 text-left text-sm hover:bg-surface-subtle/50 sm:px-6">
          <span class="min-w-0 font-medium max-sm:line-clamp-2 max-sm:text-balance max-sm:[overflow-wrap:anywhere] sm:truncate" title={trip.name}>{trip.name}</span>
          <span class="bar flex h-3 bg-surface-subtle" aria-hidden="true">
            <span class={["bar-fill", posted ? "bg-info" : "bg-primary-signal"]} style:width={`${peak ? decimalToNumber(amount) / peak * 100 : 0}%`}></span>
          </span>
          <span class="num flex items-center justify-end gap-2 text-right text-xs sm:text-sm">
            {formatCNY(amount)}<ChevronRight class="size-3.5 shrink-0 text-muted-foreground transition-transform duration-150 group-hover:translate-x-0.5" aria-hidden="true" />
          </span>
        </button>
      {/each}
    </div>
    {#if ranked.length > 5}
      <button type="button" class="focus-ring-inset flex min-h-11 w-full items-center justify-center gap-2 border-t border-border text-sm text-muted-foreground hover:text-foreground"
        aria-expanded={expanded} onclick={() => (expanded = !expanded)}>
        {expanded ? "收起" : `查看全部 ${ranked.length} 次旅行`}
        <ChevronDown class="size-4 {expanded ? 'rotate-180' : ''}" aria-hidden="true" />
      </button>
    {/if}
  {/if}
</section>

<style>
  .bar-fill {
    transform-origin: 0% 50%;
    transition: width var(--dur-chart) var(--ease-expo-out), background-color var(--dur-tab) ease;
    animation: almanac-bar-x var(--dur-chart) var(--ease-expo-out) both;
  }
  .comparison { grid-template-columns: minmax(0, 1fr) auto; }
  .bar { grid-area: 2 / 1 / 3 / -1; }
  @media (width >= 40rem) {
    .bar { grid-area: auto; }
    .comparison { grid-template-columns: 20% minmax(0, 1fr) 12rem; }
  }
  @media (prefers-reduced-motion: reduce) {
    .bar-fill {
      transition: none;
      animation: none;
    }
  }
</style>
