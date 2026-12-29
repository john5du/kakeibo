<script lang="ts">
  import { CalendarRange, ChevronRight, Compass, Pencil, Plus, Trash2 } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import TripDialog from "@/components/kakeibo/dialogs/trip-dialog.svelte";
  import TripDetailView from "@/components/kakeibo/views/trip-detail-view.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
  import Spinner from "@/components/ui/spinner.svelte";
  import { deleteTrip, fetchTrips } from "@/lib/api";
  import { decimalToNumber, formatCNY, formatDateOnly, formatForeign } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type { Account, Category, TripSummary } from "@/lib/types";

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

  let loading = $state(true);
  let error = $state<string | null>(null);
  let trips = $state<TripSummary[]>([]);

  let tripDialogOpen = $state(false);
  let editingTrip = $state<TripSummary | null>(null);

  let deletingTrip = $state<TripSummary | null>(null);
  let deleteConfirmOpen = $state(false);
  let deleteBusy = $state(false);

  const ongoingCount = $derived(trips.filter((t) => t.status === "ongoing").length);
  const settledCount = $derived(trips.filter((t) => t.status === "settled").length);

  async function loadTrips() {
    loading = true;
    error = null;
    try {
      trips = await fetchTrips();
    } catch (err) {
      error = err instanceof Error ? err.message : "加载旅行列表失败";
    } finally {
      loading = false;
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
  <section class="space-y-5">
    <!-- Header -->
    <div class="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
      <div class="space-y-1">
        <div class="flex flex-wrap items-center gap-2">
          <h1 class="font-display text-2xl font-semibold text-foreground">旅行账本</h1>
          {#if trips.length > 0}
            <Badge variant="warning" class="num font-mono">进行中 {ongoingCount}</Badge>
            <Badge variant="secondary" class="num font-mono">已结束 {settledCount}</Badge>
          {/if}
        </div>
        <p class="text-xs text-muted-foreground">
          专项记录旅行明细与多币种消费，结账时扣除同行分摊后汇总归入主账本
        </p>
      </div>

      <Button type="button" size="sm" onclick={openCreateTrip}>
        <Plus class="size-4" aria-hidden="true" />
        <span>新建旅行</span>
      </Button>
    </div>

    {#if loading && trips.length === 0}
      <div role="status" class="flex min-h-[34vh] items-center justify-center gap-2 text-sm text-muted-foreground">
        <Spinner class="size-4" />
        <span>正在加载旅行账本…</span>
      </div>
    {:else if error}
      <ErrorPanel {error} title="加载旅行列表失败" reset={loadTrips} />
    {:else if trips.length === 0}
      <div class="surface-panel flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
        <Compass class="size-8 text-muted-foreground" aria-hidden="true" />
        <p class="text-sm font-medium text-foreground">暂无旅行账本</p>
        <p class="max-w-sm text-xs text-muted-foreground">
          出行前创建一个进行中的旅行，旅途中的餐饮、交通与外币消费可独立记账，回家后一键扣除 AA 分摊并入主账。
        </p>
        <Button type="button" size="sm" onclick={openCreateTrip}>
          <Plus class="size-4" aria-hidden="true" />
          <span>创建第一个旅行</span>
        </Button>
      </div>
    {:else}
      <div class="grid grid-cols-1 gap-3">
        {#each trips as trip (trip.id)}
          <div
            role="button"
            tabindex="0"
            onclick={() => (selectedTripId = trip.id)}
            onkeydown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                selectedTripId = trip.id;
              }
            }}
            class="surface-panel surface-transition focus-ring group cursor-pointer p-5 hover:border-input hover:bg-surface-subtle/30"
          >
            <div class="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
              <!-- Left Info -->
              <div class="min-w-0 space-y-2">
                <div class="flex flex-wrap items-center gap-2">
                  <h2 class="font-display text-base font-semibold text-foreground">
                    {trip.name}
                  </h2>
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
                  <p class="truncate text-xs text-muted-foreground">{trip.note}</p>
                {/if}

                <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                  <span class="num inline-flex items-center gap-1 font-mono">
                    <CalendarRange class="size-3.5" aria-hidden="true" />
                    {#if trip.firstExpenseAt && trip.lastExpenseAt}
                      {formatDateOnly(trip.firstExpenseAt)} 至 {formatDateOnly(trip.lastExpenseAt)}
                    {:else}
                      暂无消费记录
                    {/if}
                  </span>
                  <span class="num font-mono">{trip.expenseCount} 笔明细</span>
                </div>

                {#if trip.foreignTotals.length > 0}
                  <div class="flex flex-wrap gap-1.5 pt-0.5">
                    {#each trip.foreignTotals as ft (ft.currency)}
                      <Badge variant="info" class="num font-mono text-[11px]">
                        {formatForeign(ft.amount, ft.currency)}
                      </Badge>
                    {/each}
                  </div>
                {/if}
              </div>

              <!-- Right Figures & Actions -->
              <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between lg:justify-end lg:gap-6">
                <div class="grid grid-cols-3 gap-4 sm:gap-5">
                  <div>
                    <div class="text-[11px] text-muted-foreground">总花费</div>
                    <div class="num mt-0.5 font-mono text-sm font-semibold text-foreground">
                      {formatCNY(trip.totalCny)}
                    </div>
                  </div>
                  <div>
                    <div class="text-[11px] text-muted-foreground">同行分摊</div>
                    <div class="num mt-0.5 font-mono text-sm font-semibold text-success-muted">
                      {decimalToNumber(trip.splitReimbursementCny) > 0 ? formatCNY(trip.splitReimbursementCny) : "¥0.00"}
                    </div>
                  </div>
                  <div>
                    <div class="text-[11px] text-muted-foreground">
                      {trip.status === "settled" ? "入主账净额" : "预计净额"}
                    </div>
                    <div class="num mt-0.5 font-mono text-sm font-semibold text-destructive-muted">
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
                  <ChevronRight class="size-4 text-muted-foreground" aria-hidden="true" />
                </div>
              </div>
            </div>
          </div>
        {/each}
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
