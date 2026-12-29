<script lang="ts">
  import { CalendarRange, ChevronRight, Compass, Pencil, Plus, Trash2 } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import TripDialog from "@/components/kakeibo/dialogs/trip-dialog.svelte";
  import TripDetailView from "@/components/kakeibo/views/trip-detail-view.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
  import { deleteTrip, fetchTrips } from "@/lib/api";
  import { decimalToNumber, formatCNY, formatDateOnly, formatForeign } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import { getCachedTrips, setCachedTrips } from "@/lib/view-cache";
  import type { Account, Category, TripSummary } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    selectedTripId = $bindable<number | null>(null),
    categories,
    accounts,
    defaultTripCategoryId,
    refreshSignal = 0,
    onDataChanged
  }: {
    selectedTripId?: number | null;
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
  let requestSeq = 0;

  let tripDialogOpen = $state(false);
  let editingTrip = $state<TripSummary | null>(null);

  let deletingTrip = $state<TripSummary | null>(null);
  let deleteConfirmOpen = $state(false);
  let deleteBusy = $state(false);

  const ongoingCount = $derived(trips.filter((t) => t.status === "ongoing").length);
  const settledCount = $derived(trips.filter((t) => t.status === "settled").length);

  async function loadTrips() {
    const seq = ++requestSeq;
    const cached = getCachedTrips();
    if (cached !== null) {
      trips = cached;
      loading = false;
    } else {
      loading = true;
    }
    error = null;
    try {
      const next = await fetchTrips();
      if (seq !== requestSeq) return;
      setCachedTrips(next);
      trips = next;
    } catch (err) {
      if (seq !== requestSeq) return;
      error = err instanceof Error ? err.message : "加载旅行列表失败";
    } finally {
      if (seq === requestSeq) {
        loading = false;
      }
    }
  }

  $effect(() => {
    const _sig = refreshSignal;
    void _sig;
    if (selectedTripId === null) {
      void loadTrips();
    }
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
      await loadTrips();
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

{#if selectedTripId !== null}
  <TripDetailView
    tripId={selectedTripId}
    {categories}
    {accounts}
    {defaultTripCategoryId}
    {refreshSignal}
    onBack={() => (selectedTripId = null)}
    {onDataChanged}
  />
{:else}
  <section class="space-y-6">
    <!-- Folio Header -->
    <div class="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
      <div class="min-w-0 space-y-1.5">
        <div class="flex flex-wrap items-baseline gap-3">
          <h1 class="min-w-0 break-words font-display text-2xl font-semibold text-foreground">旅行账本</h1>
          {#if trips.length > 0}
            <span class="font-body text-sm text-muted-foreground">
              进行中 <span class="num font-mono text-foreground">{ongoingCount}</span>
            </span>
            <span class="font-body text-sm text-muted-foreground">
              已结束 <span class="num font-mono text-foreground">{settledCount}</span>
            </span>
          {/if}
        </div>
        <p class="font-body text-sm text-muted-foreground">
          专项记录旅行明细与多币种消费，同时仅支持一个进行中的旅行，结账后归入主账本即可新建下一行程
        </p>
      </div>

      <Button
        type="button"
        size="sm"
        disabled={ongoingCount > 0}
        title={ongoingCount > 0 ? "当前已有进行中的旅行，请先结账后再新建" : undefined}
        onclick={openCreateTrip}
      >
        <Plus class="size-3.5" aria-hidden="true" />
        <span>新建旅行</span>
      </Button>
    </div>

    {#if loading && trips.length === 0}
      <div role="status" aria-label="正在加载旅行账本" class="almanac-sheet divide-y divide-border">
        {#each [1, 2, 3] as row (row)}
          <div class="flex items-center justify-between gap-6 p-5 sm:px-6">
            <div class="space-y-2">
              <div class="almanac-skeleton h-5 w-44"></div>
              <div class="almanac-skeleton h-4 w-60"></div>
            </div>
            <div class="almanac-skeleton h-6 w-48"></div>
          </div>
        {/each}
      </div>
    {:else if error}
      <ErrorPanel {error} title="加载旅行列表失败" reset={loadTrips} />
    {:else if trips.length === 0}
      <div class="almanac-sheet flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
        <Compass class="size-7 text-muted-foreground" aria-hidden="true" />
        <p class="font-display text-base font-semibold text-foreground">暂无旅行账本</p>
        <p class="max-w-md font-body text-sm leading-relaxed text-muted-foreground">
          出行前创建一个进行中的旅行，旅途中的餐饮、交通与外币消费可独立记账，回家后一键扣除 AA 分摊并入主账。
        </p>
        <Button type="button" size="sm" onclick={openCreateTrip}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>创建第一个旅行</span>
        </Button>
      </div>
    {:else}
      <!-- Printed Almanac Trip Register (non-nested interactive controls for Gate 26a) -->
      <div class="almanac-sheet overflow-hidden">
        <div class="almanac-rule-firm hidden grid-cols-[minmax(0,1fr)_auto] items-center gap-6 bg-surface-subtle/50 px-6 py-2.5 font-body text-sm font-medium text-muted-foreground lg:grid">
          <span>行程与周期</span>
          <div class="grid grid-cols-[7.5rem_7.5rem_7.5rem_6.5rem] items-center gap-4 text-right">
            <span>总花费</span>
            <span>同行分摊</span>
            <span>净花费</span>
            <span class="sr-only">操作</span>
          </div>
        </div>

        <div class="divide-y divide-border">
          {#each trips as trip (trip.id)}
            <div
              class={cn(
                "surface-transition px-4 py-4 hover:bg-surface-subtle/55 sm:px-6",
                trip.status === "ongoing" && "border-l-2 border-l-primary-signal"
              )}
            >
              <div class="flex flex-col gap-4 lg:grid lg:grid-cols-[minmax(0,1fr)_auto] lg:items-center lg:gap-6">
                <!-- Left Info -->
                <div class="min-w-0 space-y-1.5">
                  <div class="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      onclick={() => (selectedTripId = trip.id)}
                      onkeydown={(e) => {
                        if (e.key === "Enter" || e.key === " ") {
                          e.preventDefault();
                          selectedTripId = trip.id;
                        }
                      }}
                      class="focus-ring min-w-0 break-words text-left font-display text-base font-semibold text-foreground hover:underline hover:decoration-primary-signal"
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
                    <p class="truncate font-body text-sm text-muted-foreground">{trip.note}</p>
                  {/if}

                  <div class="flex flex-wrap items-center gap-x-4 gap-y-1 font-body text-sm text-muted-foreground">
                    <span class="inline-flex items-center gap-1.5">
                      <CalendarRange class="size-3.5 shrink-0" aria-hidden="true" />
                      {#if trip.firstExpenseAt && trip.lastExpenseAt}
                        <span class="num font-mono text-xs">{formatDateOnly(trip.firstExpenseAt)} 至 {formatDateOnly(trip.lastExpenseAt)}</span>
                      {:else}
                        <span>暂无消费记录</span>
                      {/if}
                    </span>
                    <span><span class="num font-mono text-foreground">{trip.expenseCount}</span> 笔明细</span>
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
                <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between lg:grid lg:grid-cols-[7.5rem_7.5rem_7.5rem_6.5rem] lg:items-center lg:gap-4">
                  <div class="grid grid-cols-3 gap-4 sm:gap-6 lg:contents">
                    <div class="lg:text-right">
                      <div class="font-body text-xs text-muted-foreground lg:hidden">总花费</div>
                      <div class="num mt-0.5 font-mono text-sm font-medium text-foreground lg:mt-0">
                        {formatCNY(trip.totalCny)}
                      </div>
                    </div>
                    <div class="lg:text-right">
                      <div class="font-body text-xs text-muted-foreground lg:hidden">同行分摊</div>
                      <div class="num mt-0.5 font-mono text-sm font-medium text-success-muted lg:mt-0">
                        {decimalToNumber(trip.splitReimbursementCny) > 0 ? formatCNY(trip.splitReimbursementCny) : "¥0.00"}
                      </div>
                    </div>
                    <div class="lg:text-right">
                      <div class="font-body text-xs text-muted-foreground lg:hidden">
                        {trip.status === "settled" ? "入主账净额" : "预计净额"}
                      </div>
                      <div class="num mt-0.5 font-mono text-sm font-medium text-destructive-muted lg:mt-0">
                        {formatCNY(
                          trip.status === "settled" && trip.settlementAmountCny
                            ? trip.settlementAmountCny
                            : trip.netCny
                        )}
                      </div>
                    </div>
                  </div>

                  <div class="flex items-center justify-end gap-1 border-t border-border pt-2 sm:border-t-0 sm:pt-0">
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`编辑旅行 ${trip.name}`}
                      title="编辑旅行"
                      class="h-8 w-8 text-muted-foreground hover:text-foreground"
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
                      class="h-8 w-8 text-muted-foreground hover:text-destructive-muted"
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
                      class="h-8 w-8 text-muted-foreground hover:text-foreground"
                      onclick={() => (selectedTripId = trip.id)}
                    >
                      <ChevronRight class="size-4" aria-hidden="true" />
                    </Button>
                  </div>
                </div>
              </div>
            </div>
          {/each}
        </div>
      </div>
    {/if}
  </section>

  <TripDialog
    bind:open={tripDialogOpen}
    editing={editingTrip}
    onSaved={(saved) => {
      if (!editingTrip) {
        selectedTripId = saved.id;
      } else {
        void loadTrips();
      }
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
