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
  let tablistEl = $state<HTMLDivElement | null>(null);
  let tabFadeLeft = $state(false);
  let tabFadeRight = $state(false);

  function updateTabFades() {
    if (!tablistEl) return;
    tabFadeLeft = tablistEl.scrollLeft > 2;
    tabFadeRight = tablistEl.scrollLeft + tablistEl.clientWidth < tablistEl.scrollWidth - 2;
  }

  $effect(() => {
    const id = `offramp-tab-${activeTab}`;
    if (typeof window === "undefined") return;
    document.getElementById(id)?.scrollIntoView({ inline: "center", block: "nearest", behavior: "smooth" });
    updateTabFades();
  });

  $effect(() => {
    if (!tablistEl || typeof ResizeObserver === "undefined") return;
    updateTabFades();
    const ro = new ResizeObserver(updateTabFades);
    ro.observe(tablistEl);
    return () => ro.disconnect();
  });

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

  function handlePrimaryCTA() {
    switch (activeTab) {
      case "cost":
        openAddCost(false);
        break;
      case "batches":
        openAddBatch();
        break;
      case "usages":
        if (usagesSubView === "usdt") {
          openAddUSDT();
        } else {
          openAddHKD();
        }
        break;
      case "reconciliations":
        openAddRecon();
        break;
      default:
        monthlySyncDialogOpen = true;
        break;
    }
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

  const primaryCTALabel = $derived.by(() => {
    switch (activeTab) {
      case "cost":
        return "新增成本期次";
      case "batches":
        return "新增出金批次";
      case "usages":
        return usagesSubView === "usdt" ? "新增 USDT 去向" : "新增 HKD 去向";
      case "reconciliations":
        return "新增核对快照";
      default:
        return "同步当月去向";
    }
  });
</script>

<section class="space-y-4 sm:space-y-5">
  <h1 class="sr-only">出金资金池</h1>

  <div class="flex flex-wrap items-center justify-between gap-2 sm:gap-3">
    <!-- Segmented Sub-Tabs matching Ledger views -->
    <div class="relative w-full min-w-0 sm:w-auto">
      <div
        bind:this={tablistEl}
        onscroll={updateTabFades}
        {@attach slidingIndicator()}
        role="tablist"
        aria-label="出金模块分页"
        class="relative flex max-w-full overflow-x-auto rounded-pill border border-input bg-sheet [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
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
              "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 shrink-0 items-center justify-center gap-1.5 whitespace-nowrap px-3 font-display text-sm font-semibold sm:px-4 lg:min-h-10 pointer-coarse:min-h-11",
              idx > 0 && "border-l border-border",
              activeTab === tab.id
                ? "text-background"
                : "text-muted-foreground hover:bg-surface-hover/60 hover:text-foreground"
            )}
          >
            <tab.icon class="size-4 shrink-0" aria-hidden="true" />
            <span>{tab.label}</span>
            {#if alertCountByTab[tab.id] > 0}
              <span
                class={cn(
                  "num rounded-pill px-1.5 py-0.5 font-mono text-[11px] leading-none",
                  activeTab === tab.id
                    ? "bg-background/20 text-background"
                    : "bg-warning-soft text-warning-muted"
                )}
              >
                {alertCountByTab[tab.id]}
              </span>
            {/if}
          </button>
        {/each}
      </div>
      {#if tabFadeLeft}
        <span
          aria-hidden="true"
          class="pointer-events-none absolute inset-y-[1px] left-[1px] w-6 bg-gradient-to-r from-sheet to-transparent md:hidden"
        ></span>
      {/if}
      {#if tabFadeRight}
        <span
          aria-hidden="true"
          class="pointer-events-none absolute inset-y-[1px] right-[1px] w-6 bg-gradient-to-l from-sheet to-transparent md:hidden"
        ></span>
      {/if}
    </div>

    <div class={cn(
      activeTab === "overview" || activeTab === "usages"
        ? "grid w-full grid-cols-2 gap-2 sm:ml-auto sm:flex sm:w-auto sm:flex-wrap sm:items-center"
        : "w-full sm:ml-auto sm:flex sm:w-auto sm:items-center sm:gap-2"
    )}>
      {#if activeTab === "overview"}
        <Button type="button" variant="outline" size="sm" onclick={openAddBatch} class="w-full sm:w-auto">
          <Plus class="size-3.5" aria-hidden="true" />
          <span>新增出金批次</span>
        </Button>
        <Button type="button" size="sm" onclick={() => (monthlySyncDialogOpen = true)} class="w-full sm:w-auto">
          <RefreshCw class="size-3.5" aria-hidden="true" />
          <span>同步当月去向</span>
        </Button>
      {:else if activeTab === "usages"}
        <Button type="button" variant="outline" size="sm" onclick={handlePrimaryCTA} class="w-full sm:w-auto">
          <Plus class="size-3.5" aria-hidden="true" />
          <span>{primaryCTALabel}</span>
        </Button>
        <Button type="button" size="sm" onclick={() => (monthlySyncDialogOpen = true)} class="w-full sm:w-auto">
          <RefreshCw class="size-3.5" aria-hidden="true" />
          <span>同步当月去向</span>
        </Button>
      {:else}
        <Button type="button" size="sm" onclick={handlePrimaryCTA} class="w-full sm:w-auto">
          <Plus class="size-3.5" aria-hidden="true" />
          <span>{primaryCTALabel}</span>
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
        {#if activeTab === "overview"}
          <OfframpOverviewPanel
            {workspace}
            onJumpTab={(tab) => (activeTab = tab)}
            onEditBatch={openEditBatch}
          />
        {:else if activeTab === "cost"}
          <OfframpCostPanel
            periods={workspace.costPeriods}
            onAdd={() => openAddCost(false)}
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
            onAdd={openAddBatch}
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
            onAddHKD={openAddHKD}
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
            onAddUSDT={openAddUSDT}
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
            onAdd={openAddRecon}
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
