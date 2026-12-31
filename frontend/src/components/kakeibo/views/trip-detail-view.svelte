<script lang="ts">
  import {
    AlertTriangle,
    ArrowLeft,
    ArrowUpDown,
    CheckCircle2,
    Pencil,
    Plus,
    RefreshCw,
    RotateCcw
  } from "@lucide/svelte";

  import CategoryBarChart from "@/components/kakeibo/charts/category-bar-chart.svelte";
  import TripDayChart from "@/components/kakeibo/charts/trip-day-chart.svelte";
  import LedgerEntry from "@/components/kakeibo/ledger-entry.svelte";
  import ErrorPanel from "@/components/error-panel.svelte";
  import TripDialog from "@/components/kakeibo/dialogs/trip-dialog.svelte";
  import TripExpenseDialog from "@/components/kakeibo/dialogs/trip-expense-dialog.svelte";
  import TripSettleDialog from "@/components/kakeibo/dialogs/trip-settle-dialog.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
  import Spinner from "@/components/ui/spinner.svelte";
  import {
    deleteTripExpense,
    fetchTripDetail,
    isAbortError,
    settleTrip,
    unsettleTrip
  } from "@/lib/api";
  import {
    decimalToNumber,
    formatCNY,
    maxCNYLength,
    formatForeign,
    formatDateOnly,
    formatFullDateTime,
    formatShortDateTime
  } from "@/lib/format";
  import { tripDays } from "@/lib/analytics";
  import { emitToast } from "@/lib/toast";
  import type { Account, Category, TripDetail, TripExpense } from "@/lib/types";

  let {
    tripId,
    categories,
    accounts,
    defaultTripCategoryId,
    refreshSignal = 0,
    onBack,
    onDataChanged
  }: {
    tripId: number;
    categories: Category[];
    accounts: Account[];
    defaultTripCategoryId: number | null;
    refreshSignal?: number;
    onBack: () => void;
    onDataChanged: () => void;
  } = $props();

  let order = $state<"desc" | "asc">("desc");
  let loading = $state(true);
  let error = $state<string | null>(null);
  let detail = $state<TripDetail | null>(null);
  let requestSeq = 0;
  let activeController: AbortController | null = null;
  let dayFilter = $state<string | null>(null);
  const days = $derived(tripDays(detail?.expenses ?? []));
  const activeDate = $derived(days.find((day) => day.date === dayFilter)?.date ?? null);
  const visibleExpenses = $derived((detail?.expenses ?? []).filter((item) =>
    !activeDate || formatDateOnly(item.occurredAt) === activeDate
  ));

  let editTripOpen = $state(false);
  let expenseDialogOpen = $state(false);
  let editingExpense = $state<TripExpense | null>(null);
  let settleDialogOpen = $state(false);

  let deletingExpense = $state<TripExpense | null>(null);
  let deleteExpenseOpen = $state(false);
  let deleteBusy = $state(false);

  let unsettleConfirmOpen = $state(false);
  let unsettleBusy = $state(false);
  let quickSyncBusy = $state(false);

  const expenseCategories = $derived(
    categories
      .filter((c) => c.direction === "expense" && c.isActive)
      .sort((a, b) => a.sortOrder - b.sortOrder)
  );

  const peakCategoryAmount = $derived(
    (detail?.categoryBreakdown ?? []).reduce(
      (max, item) => Math.max(max, decimalToNumber(item.amountCny)),
      0
    )
  );

  async function loadDetail(id: number, sortOrder: "asc" | "desc", signal?: AbortSignal) {
    activeController?.abort();
    const controller = signal ? null : new AbortController();
    activeController = controller;
    const effectiveSignal = signal ?? controller?.signal;
    const seq = ++requestSeq;
    loading = true;
    error = null;
    try {
      const next = await fetchTripDetail(id, sortOrder, effectiveSignal);
      if (seq === requestSeq && !effectiveSignal?.aborted) detail = next;
    } catch (err) {
      if (seq === requestSeq && !isAbortError(err)) {
        error = err instanceof Error ? err.message : "加载旅行详情失败";
      }
    } finally {
      if (seq === requestSeq) loading = false;
      if (activeController === controller) activeController = null;
    }
  }

  let skipNextRefresh = false;
  let lastLoadedKey = "";

  $effect(() => {
    const id = tripId;
    const ord = order;
    const key = `${id}|${ord}`;
    void refreshSignal;
    if (skipNextRefresh && lastLoadedKey === key) {
      skipNextRefresh = false;
      return;
    }
    skipNextRefresh = false;
    lastLoadedKey = key;
    const controller = new AbortController();
    void loadDetail(id, ord, controller.signal);
    return () => {
      controller.abort();
    };
  });

  function openAddExpense() {
    editingExpense = null;
    expenseDialogOpen = true;
  }

  function openEditExpense(item: TripExpense) {
    editingExpense = item;
    expenseDialogOpen = true;
  }

  async function confirmDeleteExpense() {
    if (!deletingExpense) return;
    deleteBusy = true;
    try {
      await deleteTripExpense(tripId, deletingExpense.id);
      emitToast({ level: "success", message: "旅行明细已删除" });
      deleteExpenseOpen = false;
      deletingExpense = null;
      onDataChanged();
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "删除失败"
      });
    } finally {
      deleteBusy = false;
    }
  }

  async function handleQuickResync() {
    if (!detail) return;
    quickSyncBusy = true;
    try {
      const updated = await settleTrip(detail.trip.id, {
        splitReimbursementCny: detail.trip.splitReimbursementCny,
        splitNote: detail.trip.splitNote
      });
      detail = updated;
      emitToast({
        level: "success",
        message: `已同步主账金额至 ${formatCNY(updated.trip.settlementAmountCny ?? updated.trip.netCny)}`
      });
      skipNextRefresh = true;
      onDataChanged();
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "同步失败，请打开结账窗口调整"
      });
    } finally {
      quickSyncBusy = false;
    }
  }

  async function confirmUnsettle() {
    if (!detail) return;
    unsettleBusy = true;
    try {
      detail = await unsettleTrip(detail.trip.id);
      unsettleConfirmOpen = false;
      emitToast({ level: "success", message: "已撤销结账，主账汇总流水已移除" });
      skipNextRefresh = true;
      onDataChanged();
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "撤销结账失败"
      });
    } finally {
      unsettleBusy = false;
    }
  }
</script>

<section class="space-y-4 sm:space-y-6">
  <div class="almanac-sheet">
    <div class="almanac-rule-firm px-4 pb-4 sm:px-6 sm:pb-5">
      <div class="flex items-center justify-between gap-3 py-2">
        <button
          type="button"
          onclick={onBack}
          class="focus-ring-inset inline-flex min-h-9 items-center pointer-coarse:min-h-11 gap-1.5 font-display text-sm font-medium text-muted-foreground hover:text-foreground"
        >
          <ArrowLeft class="size-3.5 shrink-0" aria-hidden="true" />
          返回旅行列表
        </button>
        {#if detail}
          <Button type="button" variant="ghost" size="sm" class="px-2" onclick={() => (editTripOpen = true)}>
            <Pencil class="size-3.5" aria-hidden="true" />编辑旅行
          </Button>
        {/if}
      </div>

      {#if detail}
        <div class="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
          <div class="min-w-0 space-y-1.5 [overflow-wrap:anywhere]">
            <div class="flex flex-wrap items-center gap-2.5">
              <h1 class="text-xl sm:text-2xl">{detail.trip.name}</h1>
              {#if detail.trip.status === "ongoing"}
                <Badge variant="warning">进行中</Badge>
              {:else}
                <Badge variant="success">已结束</Badge>
              {/if}
              {#if detail.trip.needsResync}
                <Badge variant="destructive">金额待同步</Badge>
              {/if}
            </div>
            {#if detail.trip.note}
              <p class="text-sm text-muted-foreground">{detail.trip.note}</p>
            {/if}
          </div>

          <div class="grid shrink-0 grid-cols-2 gap-2 sm:flex sm:flex-wrap">
            {#if detail.trip.status === "settled"}
              <Button type="button" variant="secondary" size="sm" onclick={() => (unsettleConfirmOpen = true)}>
                <RotateCcw class="size-3.5" aria-hidden="true" />撤销结账
              </Button>
              <Button type="button" variant="outline" size="sm" onclick={() => (settleDialogOpen = true)}>
                <RefreshCw class="size-3.5" aria-hidden="true" />重新结账
              </Button>
            {:else}
              <Button
                type="button" variant="outline" size="sm" class="gap-1.5 px-2 sm:px-3.5"
                onclick={() => (settleDialogOpen = true)}
              >
                <CheckCircle2 class="size-3.5" aria-hidden="true" />结账入主账
              </Button>
            {/if}
            <Button type="button" size="sm" class={detail.trip.status === "settled" ? "col-span-2" : "px-2 sm:px-3.5"} onclick={openAddExpense}>
              <Plus class="size-3.5" aria-hidden="true" />记旅行消费
            </Button>
          </div>
        </div>
      {/if}
    </div>

    {#if loading && !detail}
      <div role="status" aria-label="正在加载旅行详情" class="grid grid-cols-1 divide-y divide-border sm:grid-cols-3 sm:divide-x sm:divide-y-0">
        {#each [1, 2, 3] as col (col)}
          <div class="space-y-2.5 p-5 sm:px-6">
            <div class="almanac-skeleton h-4 w-24"></div>
            <div class="almanac-skeleton h-8 w-36"></div>
            <div class="almanac-skeleton h-4 w-28"></div>
          </div>
        {/each}
      </div>
    {:else if error}
      <ErrorPanel embedded {error} title="加载旅行详情失败" reset={() => loadDetail(tripId, order)} />
    {:else if detail}
      <!-- Resync Drift Warning Strip -->
      {#if detail.trip.needsResync}
        <div
          role="alert"
          class="surface-status-warning flex flex-col gap-3 border-b border-warning-border px-4 py-3.5 sm:px-6 md:flex-row md:items-center md:justify-between"
        >
          <div class="flex items-start gap-2.5">
            <AlertTriangle class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
            <div class="space-y-0.5 text-sm">
              <div class="font-display font-semibold">旅行花费已变更，主账金额待同步</div>
              <p class="font-body">
                当前净花费为 <span class="num font-mono font-medium">{formatCNY(detail.trip.netCny)}</span>，主账已入账金额为 <span class="num font-mono font-medium">{formatCNY(detail.trip.settlementAmountCny ?? "0")}</span>。
              </p>
            </div>
          </div>
          <div class="flex shrink-0 flex-wrap items-center gap-2">
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onclick={() => (settleDialogOpen = true)}
            >
              调整分摊
            </Button>
            <Button type="button" variant="outline" size="sm" disabled={quickSyncBusy} onclick={handleQuickResync}>
              {#if quickSyncBusy}
                <Spinner class="size-3.5" />
              {:else}
                <RefreshCw class="size-3.5" aria-hidden="true" />
              {/if}
              <span>同步更新主账金额</span>
            </Button>
          </div>
        </div>
      {/if}

      <div
        class="trip-totals grid divide-y divide-border sm:grid-cols-3 sm:divide-x sm:divide-y-0"
        style:--amount-chars={maxCNYLength(
          detail.trip.totalCny,
          detail.trip.splitReimbursementCny,
          detail.trip.settlementAmountCny ?? detail.trip.netCny
        )}
      >
        <div>
          <span>总花费（CNY）</span>
          <strong class="ledger-total num">{formatCNY(detail.trip.totalCny)}</strong>
          <div class="flex flex-wrap items-center gap-1.5 text-xs">
            <span class="num">{detail.trip.expenseCount} 笔</span>
            {#each detail.trip.foreignTotals as ft (ft.currency)}
              <Badge variant="info" class="num font-mono text-xs">{formatForeign(ft.amount, ft.currency)}</Badge>
            {/each}
          </div>
        </div>
        <div>
          <span>同行分摊返还</span>
          <strong class="ledger-total num text-success-muted">{formatCNY(detail.trip.splitReimbursementCny)}</strong>
          {#if detail.trip.splitNote}
            <p>{detail.trip.splitNote}</p>
          {:else if detail.trip.status === "ongoing"}
            <p class="hidden sm:block">结账时可填写返还金额</p>
          {/if}
        </div>
        <div>
          <span>{detail.trip.status === "settled" ? "已入主账" : "预计入主账"}</span>
          <strong class="ledger-total num">{formatCNY(detail.trip.settlementAmountCny ?? detail.trip.netCny)}</strong>
          {#if detail.settlementTransaction}
            <p>
              <span class="num text-xs">{formatFullDateTime(detail.settlementTransaction.occurredAt)}</span>
              {detail.settlementTransaction.categoryEmoji ?? ""}{detail.settlementTransaction.categoryName ?? ""}
            </p>
          {:else}
            <p class="hidden sm:block">总花费减去同行分摊返还</p>
          {/if}
        </div>
      </div>
    {/if}
  </div>

  {#if detail}
    {#if detail.expenses.length}
      <div class="grid grid-cols-1 items-start gap-4 sm:gap-6 lg:grid-cols-2">
        <!-- Category Distribution -->
        <div class="almanac-sheet">
          <div class="almanac-rule-firm flex items-baseline justify-between gap-2 px-4 py-3.5 sm:px-6">
            <h2 class="font-display text-base font-semibold text-foreground">分类花费分布</h2>
            <span class="font-body text-sm text-muted-foreground">
              <span class="num font-mono">{detail.categoryBreakdown.length}</span> 类
            </span>
          </div>

          <div class="p-4 sm:px-6">
            {#if detail.categoryBreakdown.length === 0}
              <p class="py-6 text-center font-body text-sm text-muted-foreground">暂无分类花费统计</p>
            {:else}
              <div class="space-y-3.5">
                {#each detail.categoryBreakdown as cat (cat.categoryId)}
                  <div>
                    <div class="flex flex-wrap items-baseline justify-between gap-2 text-sm [overflow-wrap:anywhere]">
                      <span class="flex min-w-0 items-center gap-1.5 font-body font-medium text-foreground">
                        <span aria-hidden="true">{cat.categoryEmoji}</span>
                        <span>{cat.categoryName}</span>
                        <span class="num shrink-0 text-xs font-normal text-muted-foreground">
                          {cat.count} 笔
                        </span>
                      </span>
                      <span class="ml-auto flex items-baseline gap-3">
                        <span class="num font-mono text-sm font-medium text-foreground">
                          {formatCNY(cat.amountCny)}
                        </span>
                        <span class="num w-12 text-right font-mono text-xs text-muted-foreground">
                          {cat.percentage}%
                        </span>
                      </span>
                    </div>
                    <div class="mt-1.5">
                      <CategoryBarChart amount={cat.amountCny} peak={peakCategoryAmount} color={cat.categoryColor} />
                    </div>
                  </div>
                {/each}
              </div>
            {/if}
          </div>
        </div>

        <!-- Account Reimbursement / Payment Subtotal -->
        <div class="almanac-sheet">
          <div class="almanac-rule-firm flex items-baseline justify-between gap-2 px-4 py-3.5 sm:px-6">
            <h2 class="font-display text-base font-semibold text-foreground">各账户垫付小计</h2>
            <span class="font-body text-sm text-muted-foreground">{detail.accountBreakdown.length} 个账户</span>
          </div>

          {#if detail.accountBreakdown.length === 0}
            <p class="px-5 py-8 text-center font-body text-sm text-muted-foreground">暂无账户垫付记录</p>
          {:else}
            <div class="divide-y divide-border px-4 sm:px-6">
              {#each detail.accountBreakdown as acc (acc.accountId)}
                <div class="flex flex-wrap items-center justify-between gap-2 py-3 [overflow-wrap:anywhere]">
                  <div>
                    <div class="font-body text-sm font-medium text-foreground">{acc.accountName}</div>
                    <div class="font-body text-sm text-muted-foreground">
                      <span class="num font-mono text-xs">{acc.count}</span> 笔消费
                    </div>
                  </div>
                  <div class="ml-auto min-w-0 text-right">
                    <div class="num font-mono text-sm font-medium text-foreground">
                      {formatCNY(acc.totalCny)}
                    </div>
                    {#if acc.foreignTotals.length > 0}
                      <div class="mt-0.5 flex flex-wrap justify-end gap-2">
                        {#each acc.foreignTotals as ft (ft.currency)}
                          <span class="num font-mono text-xs text-info-muted">
                            {formatForeign(ft.amount, ft.currency)}
                          </span>
                        {/each}
                      </div>
                    {/if}
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>
      <TripDayChart {days} {activeDate} onSelect={(date) => (dayFilter = date)} />
    {/if}

    <!-- Trip Expenses Ledger Sheet -->
    <div class="almanac-sheet overflow-hidden">
      <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-2 bg-surface-subtle/50 px-4 py-2.5 sm:px-6">
        <div class="flex items-baseline gap-2.5">
          <h2 class="font-display text-base font-semibold text-foreground">旅行消费明细</h2>
          <span class="font-body text-sm text-muted-foreground">
            共 <span class="num font-mono text-foreground">{visibleExpenses.length}</span> 笔
          </span>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          {#if activeDate}
            <Button type="button" variant="outline" size="sm" onclick={() => (dayFilter = null)}>
              <span class="num">{activeDate}</span> 清除筛选
            </Button>
          {/if}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            class="gap-1.5 px-2 text-sm text-muted-foreground"
            onclick={() => (order = order === "desc" ? "asc" : "desc")}
          >
            <ArrowUpDown class="size-3.5" aria-hidden="true" />
            <span>{order === "desc" ? "最新在前" : "最早在前"}</span>
          </Button>
        </div>
      </div>

      {#if detail.expenses.length === 0}
        <div class="flex flex-col items-center justify-center gap-3 px-6 py-12 text-center">
          <p class="font-display text-base font-semibold text-foreground">还没有旅行消费明细</p>
          <p class="font-body text-sm text-muted-foreground">
            使用「记旅行消费」添加明细。进行中的旅行也可通过快捷指令记账。
          </p>
        </div>
      {:else}
        <div class="divide-y divide-border">
          {#each visibleExpenses as exp (exp.id)}
            <LedgerEntry
              entry={exp}
              onEdit={() => openEditExpense(exp)}
              onDelete={() => {
                deletingExpense = exp;
                deleteExpenseOpen = true;
              }}
            />
          {/each}
        </div>
      {/if}
    </div>

    <TripDialog
      bind:open={editTripOpen}
      editing={detail.trip}
      onSaved={() => {
        void loadDetail(tripId, order);
        onDataChanged();
      }}
    />

    <TripExpenseDialog
      bind:open={expenseDialogOpen}
      {tripId}
      tripName={detail.trip.name}
      editing={editingExpense}
      {categories}
      {accounts}
      onSaved={() => {
        dayFilter = null;
        onDataChanged();
      }}
    />

    <TripSettleDialog
      bind:open={settleDialogOpen}
      {detail}
      {expenseCategories}
      {defaultTripCategoryId}
      onSettled={(updated) => {
        detail = updated;
        skipNextRefresh = true;
        onDataChanged();
      }}
    />

    <ConfirmDialog
      bind:open={deleteExpenseOpen}
      title="删除旅行消费明细"
      description={deletingExpense
        ? `确定删除 ${formatShortDateTime(deletingExpense.occurredAt)} 的「${deletingExpense.categoryName ?? ""} ${formatCNY(deletingExpense.amountCny)}」吗？`
        : "确定删除该笔旅行明细吗？"}
      confirmLabel="确认删除"
      busy={deleteBusy}
      onConfirm={confirmDeleteExpense}
    />

    <ConfirmDialog
      bind:open={unsettleConfirmOpen}
      title="撤销旅行结账"
      description={`撤销后，主账将删除「${detail.trip.name}」的汇总支出，旅行恢复为进行中，全部消费明细都会保留。`}
      confirmLabel="确认撤销结账"
      busy={unsettleBusy}
      onConfirm={confirmUnsettle}
    />
  {/if}
</section>

<style>
  .trip-totals > div {
    container-type: inline-size;
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: baseline;
    gap: var(--space-2xs) var(--space-xs);
    padding: var(--space-sm) var(--space-md);
    font-size: var(--text-sm);
    color: var(--color-muted);
    overflow-wrap: anywhere;
  }

  .trip-totals strong:not(.text-success-muted) { color: var(--color-ink); }
  .trip-totals strong + :is(div, p) { grid-column: 1 / -1; }
  @media (width >= 40rem) {
    .trip-totals > div {
      grid-template-columns: minmax(0, 1fr);
      align-content: start;
      gap: var(--space-xs);
      padding: var(--space-lg) clamp(var(--space-sm), 2vw, var(--space-lg));
    }
  }
</style>
