<script lang="ts">
  import {
    AlertTriangle,
    ArrowLeft,
    ArrowUpDown,
    CheckCircle2,
    Pencil,
    Plus,
    RefreshCw,
    RotateCcw,
    Trash2
  } from "@lucide/svelte";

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
    settleTrip,
    unsettleTrip
  } from "@/lib/api";
  import {
    decimalToNumber,
    formatCNY,
    formatForeign,
    formatFullDateTime,
    formatImpliedRate,
    formatShortDateTime
  } from "@/lib/format";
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

  async function loadDetail(id: number, sortOrder: "asc" | "desc") {
    loading = true;
    error = null;
    try {
      detail = await fetchTripDetail(id, sortOrder);
    } catch (err) {
      error = err instanceof Error ? err.message : "加载旅行详情失败";
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    const id = tripId;
    const ord = order;
    const _sig = refreshSignal;
    void _sig;
    void loadDetail(id, ord);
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
      await loadDetail(tripId, order);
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

<section class="space-y-6">
  <!-- Printed Trip Folio Sheet -->
  <div class="almanac-sheet">
    <!-- Top Bar -->
    <div class="almanac-rule-firm flex flex-col gap-4 px-5 py-5 sm:flex-row sm:items-start sm:justify-between sm:px-6">
      <div class="min-w-0 space-y-2">
        <button
          type="button"
          onclick={onBack}
          class="focus-ring inline-flex items-center gap-1.5 whitespace-nowrap font-display text-sm font-medium text-muted-foreground hover:text-foreground"
        >
          <ArrowLeft class="size-3.5 shrink-0" aria-hidden="true" />
          <span>返回旅行列表</span>
        </button>

        {#if detail}
          <div class="flex flex-wrap items-center gap-2.5">
            <h1 class="min-w-0 break-words font-display text-2xl font-semibold text-foreground">{detail.trip.name}</h1>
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
            <p class="font-body text-sm text-muted-foreground">{detail.trip.note}</p>
          {/if}
        {/if}
      </div>

      {#if detail}
        <div class="flex flex-wrap items-center gap-2">
          <Button type="button" variant="secondary" size="sm" onclick={() => (editTripOpen = true)}>
            <Pencil class="size-3.5" aria-hidden="true" />
            <span>编辑旅行</span>
          </Button>

          {#if detail.trip.status === "settled"}
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onclick={() => (unsettleConfirmOpen = true)}
            >
              <RotateCcw class="size-3.5" aria-hidden="true" />
              <span>撤销结账</span>
            </Button>
            <Button type="button" variant="outline" size="sm" onclick={() => (settleDialogOpen = true)}>
              <RefreshCw class="size-3.5" aria-hidden="true" />
              <span>重新结账</span>
            </Button>
          {:else}
            <Button type="button" variant="outline" size="sm" onclick={() => (settleDialogOpen = true)}>
              <CheckCircle2 class="size-3.5" aria-hidden="true" />
              <span>一键结账入主账</span>
            </Button>
          {/if}

          <Button type="button" size="sm" onclick={openAddExpense}>
            <Plus class="size-3.5" aria-hidden="true" />
            <span>记旅行消费</span>
          </Button>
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
      <div class="p-5 sm:p-6">
        <ErrorPanel {error} title="加载旅行详情失败" reset={() => loadDetail(tripId, order)} />
      </div>
    {:else if detail}
      <!-- Resync Drift Warning Strip -->
      {#if detail.trip.needsResync}
        <div
          role="alert"
          class="surface-status-warning flex flex-col gap-3 border-b border-warning-border px-5 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:px-6"
        >
          <div class="flex items-start gap-2.5">
            <AlertTriangle class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
            <div class="space-y-0.5 text-sm">
              <div class="font-display font-semibold">检测到旅行明细金额变动，与主账已结账金额不一致</div>
              <p class="font-body">
                当前净花费为 <span class="num font-mono font-medium">{formatCNY(detail.trip.netCny)}</span>，主账已入账金额为 <span class="num font-mono font-medium">{formatCNY(detail.trip.settlementAmountCny ?? "0")}</span>。
              </p>
            </div>
          </div>
          <div class="flex shrink-0 items-center gap-2">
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

      <!-- Ruled 3-Column Trip Overview Strip -->
      <div class="grid grid-cols-1 divide-y divide-border sm:grid-cols-3 sm:divide-x sm:divide-y-0">
        <div class="p-5 sm:px-6">
          <div class="flex items-center justify-between gap-2">
            <span class="font-body text-sm font-medium text-muted-foreground">明细 CNY 总花费</span>
            <span class="num font-mono text-xs text-muted-foreground">{detail.trip.expenseCount} 笔</span>
          </div>
          <div class="num mt-2 font-mono text-2xl font-medium text-foreground">
            {formatCNY(detail.trip.totalCny)}
          </div>
          {#if detail.trip.foreignTotals.length > 0}
            <div class="mt-2.5 flex flex-wrap gap-1.5">
              {#each detail.trip.foreignTotals as ft (ft.currency)}
                <Badge variant="info" class="num font-mono text-xs">
                  {formatForeign(ft.amount, ft.currency)}
                </Badge>
              {/each}
            </div>
          {/if}
        </div>

        <div class="p-5 sm:px-6">
          <div class="font-body text-sm font-medium text-muted-foreground">同行分摊返还</div>
          <div class="num mt-2 font-mono text-2xl font-medium text-success-muted">
            {formatCNY(detail.trip.splitReimbursementCny)}
          </div>
          <div class="mt-1.5 font-body text-sm text-muted-foreground">
            {detail.trip.splitNote || "结账时可录入 AA 分摊返还金额"}
          </div>
        </div>

        <div class="p-5 sm:px-6">
          <div class="font-body text-sm font-medium text-muted-foreground">
            {detail.trip.status === "settled" ? "实际入主账净额" : "预计入主账净额"}
          </div>
          <div class="num mt-2 font-mono text-2xl font-medium text-destructive-muted">
            {formatCNY(
              detail.trip.status === "settled" && detail.trip.settlementAmountCny
                ? detail.trip.settlementAmountCny
                : detail.trip.netCny
            )}
          </div>
          <div class="mt-1.5 font-body text-sm text-muted-foreground">
            {#if detail.settlementTransaction}
              入账于 <span class="num font-mono text-xs">{formatFullDateTime(detail.settlementTransaction.occurredAt)}</span>
              （{detail.settlementTransaction.categoryEmoji ?? ""}{detail.settlementTransaction.categoryName ?? ""}）
            {:else}
              总花费减去同行分摊返还
            {/if}
          </div>
        </div>
      </div>
    {/if}
  </div>

  {#if detail}
    <!-- Category & Account Breakdown Sheets -->
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <!-- Category Distribution -->
      <div class="almanac-sheet">
        <div class="almanac-rule-firm flex items-baseline justify-between px-5 py-3.5 sm:px-6">
          <h2 class="font-display text-base font-semibold text-foreground">分类花费分布</h2>
          <span class="font-body text-sm text-muted-foreground">
            <span class="num font-mono">{detail.categoryBreakdown.length}</span> 类
          </span>
        </div>

        <div class="p-5 sm:px-6">
          {#if detail.categoryBreakdown.length === 0}
            <p class="py-6 text-center font-body text-sm text-muted-foreground">暂无分类花费统计</p>
          {:else}
            <div class="space-y-3.5">
              {#each detail.categoryBreakdown as cat (cat.categoryId)}
                <div>
                  <div class="flex items-baseline justify-between gap-2 text-sm">
                    <span class="flex items-center gap-1.5 font-body font-medium text-foreground">
                      <span aria-hidden="true">{cat.categoryEmoji}</span>
                      <span>{cat.categoryName}</span>
                      <span class="num font-mono text-xs font-normal text-muted-foreground">
                        {cat.count} 笔
                      </span>
                    </span>
                    <span class="flex items-baseline gap-3">
                      <span class="num font-mono text-sm font-medium text-foreground">
                        {formatCNY(cat.amountCny)}
                      </span>
                      <span class="num w-12 text-right font-mono text-xs text-muted-foreground">
                        {cat.percentage}%
                      </span>
                    </span>
                  </div>
                  <div class="mt-1.5 h-1.5 w-full overflow-hidden bg-surface-subtle">
                    <svg viewBox="0 0 100 6" preserveAspectRatio="none" class="h-full w-full" aria-hidden="true">
                      <rect
                        x="0"
                        y="0"
                        width={((peakCategoryAmount > 0 ? Math.max(0.03, decimalToNumber(cat.amountCny) / peakCategoryAmount) : 0) * 100).toFixed(2)}
                        height="6"
                        rx="1"
                        fill={cat.categoryColor || "var(--color-accent-signal)"}
                      />
                    </svg>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>

      <!-- Account Reimbursement / Payment Subtotal -->
      <div class="almanac-sheet">
        <div class="almanac-rule-firm flex items-baseline justify-between px-5 py-3.5 sm:px-6">
          <h2 class="font-display text-base font-semibold text-foreground">各账户垫付小计</h2>
          <span class="font-body text-sm text-muted-foreground">核对各支付渠道垫付总额</span>
        </div>

        {#if detail.accountBreakdown.length === 0}
          <p class="px-5 py-8 text-center font-body text-sm text-muted-foreground">暂无账户垫付记录</p>
        {:else}
          <div class="divide-y divide-border px-5 sm:px-6">
            {#each detail.accountBreakdown as acc (acc.accountId)}
              <div class="flex flex-wrap items-center justify-between gap-2 py-3">
                <div>
                  <div class="font-body text-sm font-medium text-foreground">{acc.accountName}</div>
                  <div class="font-body text-sm text-muted-foreground">
                    <span class="num font-mono text-xs">{acc.count}</span> 笔消费
                  </div>
                </div>
                <div class="text-right">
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

    <!-- Trip Expenses Ledger Sheet -->
    <div class="almanac-sheet overflow-hidden">
      <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-2 bg-surface-subtle/50 px-5 py-3.5 sm:px-6">
        <div class="flex items-baseline gap-2.5">
          <h2 class="font-display text-base font-semibold text-foreground">旅行消费明细</h2>
          <span class="font-body text-sm text-muted-foreground">
            共 <span class="num font-mono text-foreground">{detail.expenses.length}</span> 笔
          </span>
        </div>

        <Button
          type="button"
          variant="ghost"
          size="sm"
          class="h-8 px-3 text-sm text-muted-foreground"
          onclick={() => (order = order === "desc" ? "asc" : "desc")}
        >
          <ArrowUpDown class="size-3.5" aria-hidden="true" />
          <span>{order === "desc" ? "按时间倒序" : "按时间正序"}</span>
        </Button>
      </div>

      {#if detail.expenses.length === 0}
        <div class="flex flex-col items-center justify-center gap-3 px-6 py-12 text-center">
          <p class="font-display text-base font-semibold text-foreground">还没有旅行消费明细</p>
          <p class="font-body text-sm text-muted-foreground">
            点击下方按钮手工记录，或通过「记一笔」/ iOS 快捷指令开启「记入旅行」直接记入当前进行中的旅行。
          </p>
          <Button type="button" variant="outline" size="sm" onclick={openAddExpense}>
            <Plus class="size-3.5" aria-hidden="true" />
            <span>记第一笔旅行消费</span>
          </Button>
        </div>
      {:else}
        <div class="divide-y divide-border">
          {#each detail.expenses as exp (exp.id)}
            <div class="surface-transition flex flex-col gap-2 px-4 py-3 hover:bg-surface-subtle/45 sm:flex-row sm:items-center sm:justify-between sm:gap-4 sm:px-6">
              <div class="flex min-w-0 flex-1 items-start gap-3 sm:items-center">
                <span class="num shrink-0 pt-0.5 font-mono text-xs text-muted-foreground sm:w-28 sm:pt-0">
                  {formatShortDateTime(exp.occurredAt)}
                </span>
                <div class="min-w-0 flex-1 space-y-0.5">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="inline-flex items-center gap-1 font-body text-sm font-medium text-foreground">
                      <span aria-hidden="true">{exp.categoryEmoji ?? ""}</span>
                      <span>{exp.categoryName ?? "未分类"}</span>
                    </span>
                    {#if exp.accountName}
                      <Badge variant="secondary" class="px-1.5 py-0 text-xs">
                        {exp.accountName}
                      </Badge>
                    {/if}
                  </div>
                  {#if exp.note}
                    <p class="truncate font-body text-sm text-muted-foreground" title={exp.note}>
                      {exp.note}
                    </p>
                  {/if}
                </div>
              </div>

              <div class="flex items-center justify-between gap-3 sm:justify-end">
                <div class="text-left sm:text-right">
                  <div class="num font-mono text-sm font-medium text-foreground">
                    {formatCNY(exp.amountCny)}
                  </div>
                  {#if exp.foreignAmount && exp.foreignCurrency}
                    <div
                      class="num font-mono text-xs text-info-muted"
                      title={formatImpliedRate(exp.amountCny, exp.foreignAmount, exp.foreignCurrency) ?? undefined}
                    >
                      {formatForeign(exp.foreignAmount, exp.foreignCurrency)}
                    </div>
                  {/if}
                </div>

                <div class="flex shrink-0 items-center gap-1">
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="编辑旅行明细"
                    title="编辑"
                    class="h-8 w-8 text-muted-foreground hover:text-foreground"
                    onclick={() => openEditExpense(exp)}
                  >
                    <Pencil class="size-3.5" aria-hidden="true" />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="删除旅行明细"
                    title="删除"
                    class="h-8 w-8 text-muted-foreground hover:text-destructive-muted"
                    onclick={() => {
                      deletingExpense = exp;
                      deleteExpenseOpen = true;
                    }}
                  >
                    <Trash2 class="size-3.5" aria-hidden="true" />
                  </Button>
                </div>
              </div>
            </div>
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
        void loadDetail(tripId, order);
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
      description={`撤销结账将在单个事务中删除主账本中对应的「${detail.trip.name}」汇总支出流水，并将本次旅行恢复为「进行中」状态。旅行内的所有消费明细会完整保留。`}
      confirmLabel="确认撤销结账"
      busy={unsettleBusy}
      onConfirm={confirmUnsettle}
    />
  {/if}
</section>
