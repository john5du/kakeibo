<script lang="ts">
  import { getAbortSignal, type Snippet } from "svelte";
  import { CalendarRange, ChevronRight, Compass, Pencil, Plus, Trash2 } from "@lucide/svelte";

  import TravelComparison from "@/components/kakeibo/charts/travel-comparison.svelte";
  import ErrorPanel from "@/components/error-panel.svelte";
  import TripDialog from "@/components/kakeibo/dialogs/trip-dialog.svelte";
  import TripDetailView from "@/components/kakeibo/views/trip-detail-view.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
  import { deleteTrip, fetchTrips } from "@/lib/api";
  import { decimalToNumber, formatCNY, formatDateOnly, formatForeign, maxCNYLength } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import { getCachedTrips, setCachedTrips } from "@/lib/view-cache";
  import type { Account, Category, TripSummary } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    ledgerTabs,
    selectedTripId,
    selectTrip,
    categories,
    accounts,
    defaultTripCategoryId,
    refreshSignal = 0,
    onDataChanged
  }: {
    ledgerTabs: Snippet;
    selectedTripId: number | null;
    selectTrip: (id: number | null) => void;
    categories: Category[];
    accounts: Account[];
    defaultTripCategoryId: number | null;
    refreshSignal?: number;
    onDataChanged: () => void;
  } = $props();

  const initialTrips = getCachedTrips();

  let loading = $state(initialTrips === null);
  let error = $state<string | null>(null);
  let trips = $state<TripSummary[]>(initialTrips ?? []);
  let retry = $state(0);

  let tripDialogOpen = $state(false);
  let editingTrip = $state<TripSummary | null>(null);

  let deletingTrip = $state<TripSummary | null>(null);
  let deleteConfirmOpen = $state(false);
  let deleteBusy = $state(false);

  const ongoing = $derived(trips.find((t) => t.status === "ongoing"));
  const settledCount = $derived(trips.filter((t) => t.status === "settled").length);

  $effect(() => {
    if (selectedTripId !== null) return;
    void refreshSignal;
    void retry;
    const signal = getAbortSignal();
    const cached = getCachedTrips();
    if (cached) trips = cached;
    loading = !cached;
    error = null;
    fetchTrips(signal).then((next) => {
      if (signal.aborted) return;
      setCachedTrips(next);
      trips = next;
    }).catch((err) => {
      if (!signal.aborted) error = err instanceof Error ? err.message : "加载旅行列表失败";
    }).finally(() => {
      if (!signal.aborted) loading = false;
    });
  });

  function openCreateTrip() {
    editingTrip = null;
    tripDialogOpen = true;
  }

  function openEditTrip(trip: TripSummary, event: MouseEvent) {
    event.stopPropagation();
    editingTrip = trip;
    tripDialogOpen = true;
  }

  function requestDeleteTrip(trip: TripSummary, event: MouseEvent) {
    event.stopPropagation();
    deletingTrip = trip;
    deleteConfirmOpen = true;
  }

  async function confirmDeleteTrip() {
    if (!deletingTrip) return;
    deleteBusy = true;
    try {
      const force = deletingTrip.status === "settled";
      await deleteTrip(deletingTrip.id, force);
      emitToast({ level: "success", message: `已删除旅行「${deletingTrip.name}」` });
      deleteConfirmOpen = false;
      deletingTrip = null;
      onDataChanged();
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "删除旅行失败"
      });
    } finally {
      deleteBusy = false;
    }
  }
</script>

<section class="space-y-4 sm:space-y-5">
  <div class={["flex flex-wrap items-center justify-between gap-2 sm:gap-3", selectedTripId !== null && "max-md:hidden"]}>
    {@render ledgerTabs()}
    {#if selectedTripId === null}
      <h1 class="sr-only">旅行账本</h1>
      {#if trips.length}
        <span class="text-sm text-muted-foreground sm:ml-auto sm:mr-3">
          已结束 <span class="num text-foreground">{settledCount}</span> 次
        </span>
      {/if}
      {#if ongoing}
        <Button type="button" size="sm" onclick={() => selectTrip(ongoing?.id ?? null)}>
          <Compass class="size-4" aria-hidden="true" />
          <span>当前旅行</span>
        </Button>
      {:else if trips.length}
        <Button type="button" size="sm" onclick={openCreateTrip}>
          <Plus class="size-4" aria-hidden="true" />
          <span>新建旅行</span>
        </Button>
      {/if}
    {/if}
  </div>
  {#if selectedTripId !== null}
    {#key selectedTripId}
      <div class="almanac-enter">
        <TripDetailView
          tripId={selectedTripId}
          {categories}
          {accounts}
          {defaultTripCategoryId}
          {refreshSignal}
          onBack={() => selectTrip(null)}
          {onDataChanged}
        />
      </div>
    {/key}
  {:else}
    {#if loading && trips.length === 0}
      <div role="status" aria-label="正在加载旅行账本" class="almanac-sheet divide-y divide-border">
        {#each [1, 2, 3] as row (row)}
          <div class="flex flex-col gap-3 p-5 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:px-6">
            <div class="min-w-0 space-y-2">
              <div class="almanac-skeleton h-5 w-44"></div>
              <div class="almanac-skeleton h-4 w-60"></div>
            </div>
            <div class="almanac-skeleton h-6 w-48"></div>
          </div>
        {/each}
      </div>
    {:else if error}
      <ErrorPanel {error} title="加载旅行列表失败" reset={() => retry++} />
    {:else if trips.length === 0}
      <div class="almanac-sheet empty-state flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
        <Compass class="size-7 text-muted-foreground max-md:mb-1" aria-hidden="true" />
        <h2 class="text-base">暂无旅行账本</h2>
        <p class="max-w-md font-body text-sm leading-relaxed text-muted-foreground">
          旅行消费单独记录。结束后扣除同行分摊，将自己的花费一次计入主账。
        </p>
        <Button type="button" size="sm" onclick={openCreateTrip}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>新建旅行</span>
        </Button>
      </div>
    {:else}
      <div class="almanac-enter space-y-4 sm:space-y-5" style:--stagger={0}>
        <TravelComparison {trips} onSelect={selectTrip} />
      </div>
      <div class="almanac-sheet almanac-enter overflow-hidden" style:--stagger={1}>
        <div class="almanac-rule-firm hidden grid-cols-[minmax(0,1fr)_auto] items-center gap-6 bg-surface-subtle/50 px-6 py-2.5 font-body text-sm font-medium text-muted-foreground lg:grid">
          <span>行程与周期</span>
          <div class="grid grid-cols-[9.5rem_9.5rem_9.5rem_8.75rem] items-center gap-4 text-right">
            <span>总花费</span>
            <span>同行分摊</span>
            <span>净花费</span>
            <span class="text-right">操作</span>
          </div>
        </div>

        <div class="divide-y divide-border">
          {#each trips as trip (trip.id)}
            <div
              class={cn(
                "surface-transition relative px-4 py-3 hover:bg-surface-subtle/55 sm:px-6 sm:py-4",
                trip.status === "ongoing" && "before:absolute before:inset-y-0 before:left-0 before:w-0.5 before:bg-primary-signal"
              )}
            >
              <div class="flex flex-col gap-3 lg:grid lg:grid-cols-[minmax(0,1fr)_auto] lg:items-center lg:gap-6">
                <!-- Left Info -->
                <div class="min-w-0 space-y-1.5">
                  <div class="flex flex-wrap items-center gap-2 max-md:gap-y-1">
                    <button
                      type="button"
                      onclick={() => selectTrip(trip.id)}
                      class="focus-ring min-w-0 [overflow-wrap:anywhere] text-left font-display text-base font-semibold text-foreground hover:underline hover:decoration-primary-signal max-md:-my-2 max-md:py-2 max-md:text-balance"
                    >
                      {trip.name}
                    </button>
                    {#if trip.status === "ongoing"}
                      <Badge variant="warning">进行中</Badge>
                    {:else}
                      <Badge variant="success">已结束</Badge>
                    {/if}
                    {#if trip.needsResync}
                      <Badge variant="destructive">金额待同步</Badge>
                    {/if}
                  </div>

                  {#if trip.note}
                    <p class="line-clamp-2 text-sm text-muted-foreground [overflow-wrap:anywhere]">{trip.note}</p>
                  {/if}

                  <div class="flex flex-wrap items-center gap-x-2 gap-y-1 font-body text-xs text-muted-foreground sm:gap-x-4 sm:text-sm">
                    <span class="inline-flex items-center gap-1.5">
                      <CalendarRange class="size-3.5 shrink-0" aria-hidden="true" />
                      {#if trip.firstExpenseAt && trip.lastExpenseAt}
                        <span class="num text-xs">
                          {formatDateOnly(trip.firstExpenseAt)}
                          {#if formatDateOnly(trip.firstExpenseAt) !== formatDateOnly(trip.lastExpenseAt)}
                            至 {formatDateOnly(trip.lastExpenseAt)}
                          {/if}
                        </span>
                      {:else}
                        <span>暂无消费记录</span>
                      {/if}
                    </span>
                    <span class="max-md:ml-auto"><span class="num text-foreground">{trip.expenseCount}</span> 笔<span class="hidden min-[360px]:inline">明细</span></span>
                  </div>

                  {#if trip.foreignTotals.length > 0}
                    <div class="flex flex-wrap gap-1.5 pt-1">
                      {#each trip.foreignTotals as ft (ft.currency)}
                        <Badge variant="info" class="num font-mono text-xs">
                          {formatForeign(ft.amount, ft.currency)}
                        </Badge>
                      {/each}
                    </div>
                  {/if}
                </div>

                <!-- Right Figures & Independent Action Cluster -->
                <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between lg:grid lg:grid-cols-[9.5rem_9.5rem_9.5rem_8.75rem] lg:items-center lg:gap-4">
                  <div
                    class="trip-amounts grid min-w-0 gap-2 [overflow-wrap:anywhere] min-[360px]:grid-cols-3 md:gap-3 lg:contents"
                    data-long={maxCNYLength(trip.totalCny, trip.splitReimbursementCny, trip.settlementAmountCny ?? trip.netCny) > 11}
                  >
                    <div class="flex min-w-0 items-center justify-between gap-2 min-[360px]:block lg:text-right">
                      <div class="shrink-0 text-xs text-muted-foreground lg:hidden">总花费</div>
                      <div class="num mt-0.5 font-mono text-sm font-medium text-foreground lg:mt-0">
                        {formatCNY(trip.totalCny)}
                      </div>
                    </div>
                    <div class="flex min-w-0 items-center justify-between gap-2 min-[360px]:block lg:text-right">
                      <div class="shrink-0 text-xs text-muted-foreground lg:hidden">同行分摊</div>
                      <div class={cn(
                        "num mt-0.5 font-mono text-sm font-medium lg:mt-0",
                        decimalToNumber(trip.splitReimbursementCny) > 0 ? "text-success-muted" : "text-muted-foreground"
                      )}>
                        {decimalToNumber(trip.splitReimbursementCny) > 0 ? formatCNY(trip.splitReimbursementCny) : "¥0.00"}
                      </div>
                    </div>
                    <div class="flex min-w-0 items-center justify-between gap-2 min-[360px]:block lg:text-right">
                      <div class="shrink-0 text-xs text-muted-foreground lg:hidden">
                        {trip.status === "settled" ? "入主账净额" : "预计净额"}
                      </div>
                      <div class="num mt-0.5 font-mono text-sm font-semibold text-foreground lg:mt-0">
                        {formatCNY(
                          trip.status === "settled" && trip.settlementAmountCny
                            ? trip.settlementAmountCny
                            : trip.netCny
                        )}
                      </div>
                    </div>
                  </div>

                  <div class="flex items-center justify-end border-t border-border pt-1 max-md:-mb-2 md:gap-1 md:border-t-0 md:pt-0">
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`编辑旅行 ${trip.name}`}
                      title="编辑旅行"
                      class="text-muted-foreground hover:text-foreground max-md:-ml-2"
                      onclick={(e) => openEditTrip(trip, e)}
                    >
                      <Pencil class="size-3.5" aria-hidden="true" />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`删除旅行 ${trip.name}`}
                      title="删除旅行"
                      class="text-muted-foreground hover:text-destructive-muted"
                      onclick={(e) => requestDeleteTrip(trip, e)}
                    >
                      <Trash2 class="size-3.5" aria-hidden="true" />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`进入旅行详情 ${trip.name}`}
                      title="查看详情"
                      class="ml-auto w-auto gap-1 px-1 text-primary-signal md:ml-0 md:w-9 md:px-0"
                      onclick={() => selectTrip(trip.id)}
                    >
                      <span class="md:hidden">查看明细</span>
                      <ChevronRight class="size-4" aria-hidden="true" />
                    </Button>
                  </div>
                </div>
              </div>
            </div>
          {/each}
        </div>
        {#if ongoing}
          <p class="border-t border-border bg-surface-subtle/50 px-4 py-3 text-sm text-muted-foreground sm:px-6">
            当前旅行结账后，即可新建下一次旅行。
          </p>
        {/if}
      </div>
    {/if}
  {/if}
</section>

{#if selectedTripId === null}
  <TripDialog
    bind:open={tripDialogOpen}
    editing={editingTrip}
    onSaved={(saved) => {
      if (!editingTrip) selectTrip(saved.id);
      onDataChanged();
    }}
  />

  <ConfirmDialog
    bind:open={deleteConfirmOpen}
    title={deletingTrip?.status === "settled" ? "删除已结账旅行" : "删除旅行账本"}
    description={deletingTrip
      ? deletingTrip.status === "settled"
        ? `「${deletingTrip.name}」已经结账入主账。强制删除将同时移除主账中对应的汇总支出流水以及该旅行下的全部 ${deletingTrip.expenseCount} 笔明细，且不可恢复。建议先进入详情撤销结账再确认是否删除。`
        : `确定要删除旅行「${deletingTrip.name}」及其下的全部 ${deletingTrip.expenseCount} 笔明细吗？删除后无法恢复。`
      : "确定要删除这个旅行吗？"}
    confirmLabel={deletingTrip?.status === "settled" ? "确认强制删除" : "确认删除"}
    busy={deleteBusy}
    onConfirm={confirmDeleteTrip}
  />
{/if}

<style>
  @media (width < 32rem) {
    .trip-amounts[data-long="true"] { grid-template-columns: 1fr; }
    .trip-amounts[data-long="true"] > div { display: flex; }
  }
  @media (32rem <= width < 64rem) {
    .trip-amounts[data-long="true"] .num { font-size: var(--text-xs); }
  }
</style>
