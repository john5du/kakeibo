<script lang="ts">
  import { untrack } from "svelte";
  import {
    ArrowLeftRight,
    ClipboardCheck,
    Coins,
    Layers,
    LayoutDashboard,
    Plus,
    RefreshCw
  } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import BatchDialog from "@/components/kakeibo/offramp/dialogs/batch-dialog.svelte";
  import CostPeriodDialog from "@/components/kakeibo/offramp/dialogs/cost-period-dialog.svelte";
  import HKDUsageDialog from "@/components/kakeibo/offramp/dialogs/hkd-usage-dialog.svelte";
  import MonthlySyncDialog from "@/components/kakeibo/offramp/dialogs/monthly-sync-dialog.svelte";
  import ReconciliationDialog from "@/components/kakeibo/offramp/dialogs/reconciliation-dialog.svelte";
  import USDTUsageDialog from "@/components/kakeibo/offramp/dialogs/usdt-usage-dialog.svelte";
  import {
    formatBatchLabel,
    formatCostPeriodLabel,
    formatHKDUsageLabel,
    formatUSDTUsageLabel
  } from "@/components/kakeibo/offramp/formatters";
  import OfframpBatchesPanel from "@/components/kakeibo/offramp/offramp-batches-panel.svelte";
  import OfframpCostPanel from "@/components/kakeibo/offramp/offramp-cost-panel.svelte";
  import OfframpOverviewPanel from "@/components/kakeibo/offramp/offramp-overview-panel.svelte";
  import OfframpReconciliationsPanel from "@/components/kakeibo/offramp/offramp-reconciliations-panel.svelte";
  import OfframpUsagesPanel from "@/components/kakeibo/offramp/offramp-usages-panel.svelte";
  import { Button } from "@/components/ui/button";
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
  import {
    deleteOfframpBatch,
    deleteOfframpCostPeriod,
    deleteOfframpHKDUsage,
    deleteOfframpReconciliation,
    deleteOfframpUSDTUsage,
    fetchOfframpWorkspace
  } from "@/lib/api";
  import { emitToast } from "@/lib/toast";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import { getCachedOfframp, setCachedOfframp } from "@/lib/view-cache";
  import type {
    Account,
    ComputedBatch,
    ComputedCostPeriod,
    ComputedHKDUsage,
    ComputedReconciliation,
    ComputedUSDTUsage,
    OfframpTab,
    OfframpWorkspace
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const TABS = [
    { id: "overview", label: "总览", icon: LayoutDashboard },
    { id: "cost", label: "成本池", icon: Coins },
    { id: "batches", label: "出金批次", icon: Layers },
    { id: "usages", label: "资金去向", icon: ArrowLeftRight },
    { id: "reconciliations", label: "返现核对", icon: ClipboardCheck }
  ] as const;

  let {
    activeTab = $bindable<OfframpTab>("overview"),
    accounts = [],
    refreshSignal = 0
  }: {
    activeTab?: OfframpTab;
    accounts: Account[];
    refreshSignal?: number;
  } = $props();

  const initialWs = getCachedOfframp();
  let loading = $state(initialWs === null);
  let error = $state<string | null>(null);
  let workspace = $state<OfframpWorkspace | null>(initialWs);
  let usagesSubView = $state<"usdt" | "hkd">("usdt");
  let requestSeq = 0;
  let tablistEl: HTMLDivElement;

  // Links at the end of the overview should open the new panel at its start.
  function jumpToTab(tab: OfframpTab) {
    activeTab = tab;
    document.getElementById(`offramp-tab-${tab}`)?.focus({ preventScroll: true });
    tablistEl.scrollIntoView({ block: "nearest" });
  }

  // Dialog states
  let costDialogOpen = $state(false);
  let editingCost = $state<ComputedCostPeriod | null>(null);
  let costPresetZero = $state(false);

  let batchDialogOpen = $state(false);
  let editingBatch = $state<ComputedBatch | null>(null);

  let hkdDialogOpen = $state(false);
  let editingHKD = $state<ComputedHKDUsage | null>(null);

  let usdtDialogOpen = $state(false);
  let editingUSDT = $state<ComputedUSDTUsage | null>(null);

  let monthlySyncDialogOpen = $state(false);

  let reconDialogOpen = $state(false);
  let editingRecon = $state<ComputedReconciliation | null>(null);

  // Unified Delete Confirm Dialog state
  let confirmOpen = $state(false);
  let confirmBusy = $state(false);
  let confirmTitle = $state("");
  let confirmDesc = $state("");
  let confirmAction = $state<(() => Promise<void>) | null>(null);

  async function loadWorkspace(silent = false) {
    const seq = ++requestSeq;
    if (!silent && !workspace) {
      loading = true;
    }
    error = null;
    try {
      const next = await fetchOfframpWorkspace();
      if (seq !== requestSeq) return;
      setCachedOfframp(next);
      workspace = next;
    } catch (err) {
      if (seq !== requestSeq) return;
      error = err instanceof Error ? err.message : "加载出金资金池失败";
    } finally {
      if (seq === requestSeq) {
        loading = false;
      }
    }
  }

  $effect(() => {
    void refreshSignal;
    untrack(() => {
      void loadWorkspace(Boolean(workspace));
    });
  });

  function requestConfirm(title: string, desc: string, fn: () => Promise<void>) {
    confirmTitle = title;
    confirmDesc = desc;
    confirmAction = fn;
    confirmOpen = true;
  }

  async function runConfirm() {
    if (!confirmAction) return;
    confirmBusy = true;
    try {
      await confirmAction();
      confirmOpen = false;
      confirmAction = null;
      await loadWorkspace(true);
    } catch (err) {
      emitToast({ level: "error", message: err instanceof Error ? err.message : "删除失败" });
    } finally {
      confirmBusy = false;
    }
  }

  function openAddCost(zeroMonth = false) {
    editingCost = null;
    costPresetZero = zeroMonth;
    costDialogOpen = true;
  }

  function openEditCost(p: ComputedCostPeriod) {
    editingCost = p;
    costPresetZero = false;
    costDialogOpen = true;
  }

  function openAddBatch() {
    editingBatch = null;
    batchDialogOpen = true;
  }

  function openEditBatch(b: ComputedBatch) {
    editingBatch = b;
    batchDialogOpen = true;
  }

  function openAddHKD() {
    editingHKD = null;
    hkdDialogOpen = true;
  }

  function openEditHKD(u: ComputedHKDUsage) {
    editingHKD = u;
    hkdDialogOpen = true;
  }

  function openAddUSDT() {
    editingUSDT = null;
    usdtDialogOpen = true;
  }

  function openEditUSDT(u: ComputedUSDTUsage) {
    editingUSDT = u;
    usdtDialogOpen = true;
  }

  function openAddRecon() {
    editingRecon = null;
    reconDialogOpen = true;
  }

  function openEditRecon(rec: ComputedReconciliation) {
    editingRecon = rec;
    reconDialogOpen = true;
  }

  const alertCountByTab = $derived.by(() => {
    const counts: Record<OfframpTab, number> = {
      overview: 0,
      cost: 0,
      batches: 0,
      usages: 0,
      reconciliations: 0
    };
    for (const al of workspace?.overview.alerts ?? []) {
      switch (al.source) {
        case "cost_period":
          counts.cost += 1;
          break;
        case "batch":
          counts.batches += 1;
          break;
        case "hkd_usage":
        case "usdt_usage":
          counts.usages += 1;
          break;
        default:
          break;
      }
    }
    return counts;
  });

  function handleTabKeydown(event: KeyboardEvent, index: number) {
    let nextIndex: number | null = null;
    if (event.key === "ArrowRight") nextIndex = (index + 1) % TABS.length;
    else if (event.key === "ArrowLeft") nextIndex = (index - 1 + TABS.length) % TABS.length;
    else if (event.key === "Home") nextIndex = 0;
    else if (event.key === "End") nextIndex = TABS.length - 1;
    if (nextIndex === null) return;
    event.preventDefault();
    const nextTab = TABS[nextIndex];
    activeTab = nextTab.id;
    document.getElementById(`offramp-tab-${nextTab.id}`)?.focus();
  }

  const showSync = $derived(activeTab === "overview" || activeTab === "usages");
  const emptyOverview = $derived(workspace && !workspace.costPeriods.length && !workspace.batches.length &&
    !workspace.hkdUsages.length && !workspace.usdtUsages.length && !workspace.reconciliations.length &&
    !workspace.overview.alerts.length);

  const addAction = $derived.by(() => {
    switch (activeTab) {
      case "cost":
        return { label: "新增成本期次", open: () => openAddCost() };
      case "overview":
      case "batches":
        return { label: "新增出金批次", open: openAddBatch };
      case "usages":
        return usagesSubView === "usdt"
          ? { label: "新增 USDT 去向", open: openAddUSDT }
          : { label: "新增 HKD 去向", open: openAddHKD };
      case "reconciliations":
        return { label: "新增核对快照", open: openAddRecon };
    }
  });
</script>

<section class="space-y-4 sm:space-y-5">
  <h1 class="sr-only">出金资金池</h1>

  <div class="flex flex-wrap items-center justify-between gap-2 sm:gap-3">
    <!-- Segmented Sub-Tabs matching Ledger views -->
    <div class="w-full min-w-0 md:w-auto">
      <div
        bind:this={tablistEl}
        {@attach slidingIndicator()}
        role="tablist"
        aria-label="出金模块分页"
        class="relative grid grid-cols-5 overflow-hidden rounded-pill border border-input bg-sheet md:flex"
      >
        <span
          aria-hidden="true"
          class="almanac-indicator pointer-events-none absolute top-0 left-0 z-0 h-full bg-foreground"
        ></span>
        {#each TABS as tab, idx (tab.id)}
          <button
            id={`offramp-tab-${tab.id}`}
            type="button"
            role="tab"
            aria-selected={activeTab === tab.id}
            aria-controls={`offramp-panel-${tab.id}`}
            tabindex={activeTab === tab.id ? 0 : -1}
            onclick={() => (activeTab = tab.id)}
            onkeydown={(e) => handleTabKeydown(e, idx)}
            class={cn(
              "surface-transition focus-ring-inset relative z-10 inline-flex min-h-14 min-w-0 flex-col items-center justify-center gap-1 font-display text-xs font-semibold min-[360px]:text-sm sm:min-h-11 sm:flex-row sm:gap-1.5 md:min-h-9 md:px-3 lg:min-h-10 lg:px-4 pointer-coarse:md:min-h-11",
              idx > 0 && "border-l border-border",
              activeTab === tab.id
                ? "text-background"
                : "text-muted-foreground hover:bg-surface-hover/60 hover:text-foreground"
            )}
          >
            <span class="inline-flex items-center gap-1 md:contents">
              <tab.icon class="size-4 shrink-0" aria-hidden="true" />
              {#if alertCountByTab[tab.id] > 0}
                <span
                  class={cn(
                    "num rounded-pill px-1 py-0.5 text-[11px] leading-none md:order-last",
                    activeTab === tab.id ? "bg-background/20 text-background" : "bg-warning-soft text-warning-muted"
                  )}
                >
                  {alertCountByTab[tab.id]}
                </span>
              {/if}
            </span>
            <span>{tab.label}</span>
          </button>
        {/each}
      </div>
    </div>

    <div class={["grid w-full gap-2 md:ml-auto md:flex md:w-auto md:items-center", { "grid-cols-2": showSync }]}>
      <Button type="button" variant={showSync ? "outline" : "default"} size="sm" onclick={addAction.open}
        class="max-[360px]:gap-1 max-[360px]:px-1 lg:h-10">
        <Plus class="size-3.5" aria-hidden="true" />
        <span>{addAction.label}</span>
      </Button>
      {#if showSync}
        <Button type="button" size="sm" onclick={() => (monthlySyncDialogOpen = true)}
          class="max-[360px]:gap-1 max-[360px]:px-1 lg:h-10">
          <RefreshCw class="size-3.5" aria-hidden="true" />
          <span>同步当月去向</span>
        </Button>
      {/if}
    </div>
  </div>

  <!-- Tab Body -->
  <div
    role="tabpanel"
    id={`offramp-panel-${activeTab}`}
    aria-labelledby={`offramp-tab-${activeTab}`}
  >
  {#if loading && !workspace}
    <div role="status" aria-label="正在加载出金资金池" class="space-y-4">
      <div class="almanac-sheet grid grid-cols-2 gap-4 p-6 lg:grid-cols-4">
        {#each [1, 2, 3, 4] as i (i)}
          <div class="space-y-2">
            <div class="almanac-skeleton h-4 w-24"></div>
            <div class="almanac-skeleton h-8 w-36"></div>
          </div>
        {/each}
      </div>
      <div class="almanac-sheet h-64 p-6">
        <div class="almanac-skeleton h-full w-full"></div>
      </div>
    </div>
  {:else if error && !workspace}
    <ErrorPanel {error} title="加载出金资金池失败" reset={() => loadWorkspace(false)} />
  {:else if workspace}
    {#key activeTab}
      <div class="almanac-enter">
        {#if activeTab === "overview" && emptyOverview}
          <section class="almanac-sheet flex flex-col items-center gap-3 px-5 py-12 text-center sm:py-16">
            <Coins class="size-7 text-muted-foreground" aria-hidden="true" />
            <h2 class="text-base">还没有出金记录</h2>
            <p class="max-w-sm text-sm leading-relaxed text-balance text-muted-foreground">
              先录入买入成本，再记录出金批次和资金去向。这里会汇总持仓和已实现的成本差。
            </p>
            <Button type="button" variant="outline" size="sm" class="mt-1" onclick={() => openAddCost(false)}>
              <Plus class="size-3.5" aria-hidden="true" />新增成本期次
            </Button>
          </section>
        {:else if activeTab === "overview"}
          <OfframpOverviewPanel
            {workspace}
            onJumpTab={jumpToTab}
            onEditBatch={openEditBatch}
          />
        {:else if activeTab === "cost"}
          <OfframpCostPanel
            periods={workspace.costPeriods}
            onAddZeroMonth={() => openAddCost(true)}
            onEdit={openEditCost}
            onDelete={(p) => {
              const label = formatCostPeriodLabel(p.periodCode);
              requestConfirm(
                `删除成本期次「${label}」？`,
                "删除后将自动重算后续各期持仓均价；若已有出金批次引用此期次，对应批次将提示「请核成本期次」。",
                async () => {
                  await deleteOfframpCostPeriod(p.id);
                  emitToast({ level: "success", message: `已删除期次 ${label}` });
                }
              );
            }}
          />
        {:else if activeTab === "batches"}
          <OfframpBatchesPanel
            batches={workspace.batches}
            onEdit={openEditBatch}
            onDelete={(b) => {
              const label = formatBatchLabel(b);
              requestConfirm(
                `删除出金批次「${label}」？`,
                "删除后将重新计算成本池结转与 HKD FIFO 资金分摊。",
                async () => {
                  await deleteOfframpBatch(b.id);
                  emitToast({ level: "success", message: `已删除批次 ${label}` });
                }
              );
            }}
          />
        {:else if activeTab === "usages"}
          <OfframpUsagesPanel
            bind:subView={usagesSubView}
            channels={workspace.channels}
            batches={workspace.batches}
            hkdUsages={workspace.hkdUsages}
            usdtUsages={workspace.usdtUsages}
            allocations={workspace.allocations}
            onEditHKD={openEditHKD}
            onDeleteHKD={(u) => {
              const label = formatHKDUsageLabel(u);
              requestConfirm(
                `删除 HKD 去向「${label}」？`,
                "删除后将自动重新计算 HKD 池 FIFO 分摊。",
                async () => {
                  await deleteOfframpHKDUsage(u.id);
                  emitToast({ level: "success", message: `已删除 HKD 去向 ${label}` });
                }
              );
            }}
            onEditUSDT={openEditUSDT}
            onDeleteUSDT={(u) => {
              const label = formatUSDTUsageLabel(u);
              requestConfirm(
                `删除 USDT 去向「${label}」？`,
                "删除后将自动重新结转成本池库存与均价。",
                async () => {
                  await deleteOfframpUSDTUsage(u.id);
                  emitToast({ level: "success", message: `已删除 USDT 去向 ${label}` });
                }
              );
            }}
          />
        {:else}
          <OfframpReconciliationsPanel
            reconciliations={workspace.reconciliations}
            onEdit={openEditRecon}
            onDelete={(rec) =>
              requestConfirm(
                `删除 ${rec.reconcileDate} 的返现核对快照？`,
                "此操作仅影响独立核对台账，不改变原池库存。",
                async () => {
                  await deleteOfframpReconciliation(rec.id);
                  emitToast({ level: "success", message: "已删除返现核对快照" });
                }
              )}
          />
        {/if}
      </div>
    {/key}
  {/if}
  </div>
</section>

<!-- Dialogs -->
<CostPeriodDialog
  bind:open={costDialogOpen}
  editing={editingCost}
  presetZeroMonth={costPresetZero}
  onSaved={() => void loadWorkspace(true)}
/>

<BatchDialog
  bind:open={batchDialogOpen}
  editing={editingBatch}
  costPeriods={workspace?.costPeriods ?? []}
  batches={workspace?.batches ?? []}
  onSaved={() => void loadWorkspace(true)}
/>

<HKDUsageDialog
  bind:open={hkdDialogOpen}
  editing={editingHKD}
  existingUsages={workspace?.hkdUsages ?? []}
  cashbackRules={workspace?.cashbackRules ?? []}
  channels={workspace?.channels ?? []}
  {accounts}
  batches={workspace?.batches ?? []}
  onSaved={() => void loadWorkspace(true)}
/>

<USDTUsageDialog
  bind:open={usdtDialogOpen}
  editing={editingUSDT}
  existingUsages={workspace?.usdtUsages ?? []}
  cashbackRules={workspace?.cashbackRules ?? []}
  channels={workspace?.channels ?? []}
  {accounts}
  onSaved={() => void loadWorkspace(true)}
/>

<MonthlySyncDialog
  bind:open={monthlySyncDialogOpen}
  channels={workspace?.channels ?? []}
  costPeriods={workspace?.costPeriods ?? []}
  cashbackRules={workspace?.cashbackRules ?? []}
  usdtUsages={workspace?.usdtUsages ?? []}
  hkdUsages={workspace?.hkdUsages ?? []}
  onSaved={() => void loadWorkspace(true)}
/>

<ReconciliationDialog
  bind:open={reconDialogOpen}
  editing={editingRecon}
  channels={workspace?.channels ?? []}
  onSaved={() => void loadWorkspace(true)}
/>

<ConfirmDialog
  bind:open={confirmOpen}
  title={confirmTitle}
  description={confirmDesc}
  confirmLabel="确认删除"
  busy={confirmBusy}
  onConfirm={runConfirm}
/>
