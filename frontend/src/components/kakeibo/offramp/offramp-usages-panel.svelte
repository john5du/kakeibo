<script lang="ts">
  import { FileSpreadsheet } from "@lucide/svelte";
  import { Button } from "@/components/ui/button";
  import {
    buildDuplicateBatchDateRouteKeys,
    formatBatchRefLabel
  } from "@/components/kakeibo/offramp/formatters";
  import FifoAuditDialog from "@/components/kakeibo/offramp/dialogs/fifo-audit-dialog.svelte";
  import HkdAllocationsDialog from "@/components/kakeibo/offramp/dialogs/hkd-allocations-dialog.svelte";
  import OfframpHkdUsagesList from "@/components/kakeibo/offramp/offramp-hkd-usages-list.svelte";
  import OfframpUsdtUsagesList from "@/components/kakeibo/offramp/offramp-usdt-usages-list.svelte";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import type {
    ComputedAllocation,
    ComputedBatch,
    ComputedHKDUsage,
    ComputedUSDTUsage,
    OfframpChannel
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    subView = $bindable<"usdt" | "hkd">("usdt"),
    channels = [],
    batches = [],
    hkdUsages = [],
    usdtUsages = [],
    allocations = [],
    onAddHKD,
    onEditHKD,
    onDeleteHKD,
    onAddUSDT,
    onEditUSDT,
    onDeleteUSDT
  }: {
    subView?: "usdt" | "hkd";
    channels?: OfframpChannel[];
    batches?: ComputedBatch[];
    hkdUsages: ComputedHKDUsage[];
    usdtUsages: ComputedUSDTUsage[];
    allocations: ComputedAllocation[];
    onAddHKD: () => void;
    onEditHKD: (u: ComputedHKDUsage) => void;
    onDeleteHKD: (u: ComputedHKDUsage) => void;
    onAddUSDT: () => void;
    onEditUSDT: (u: ComputedUSDTUsage) => void;
    onDeleteUSDT: (u: ComputedUSDTUsage) => void;
  } = $props();

  let showExFeeCompare = $state(true);

  const batchById = $derived(new Map(batches.map((b) => [b.id, b])));
  const batchByCode = $derived(new Map(batches.map((b) => [b.batchCode, b])));
  const duplicateBatchKeys = $derived(buildDuplicateBatchDateRouteKeys(batches));

  function resolveBatchDisplay(batchId: number, batchCode: string): string {
    const batch = batchById.get(batchId) ?? batchByCode.get(batchCode);
    return formatBatchRefLabel(batch, batchCode, duplicateBatchKeys);
  }

  let allocDialogOpen = $state(false);
  let allocUsageId = $state<number | null>(null);
  const allocUsage = $derived(
    allocUsageId !== null ? hkdUsages.find((u) => u.id === allocUsageId) ?? null : null
  );

  let auditDialogOpen = $state(false);

  function openHkdAllocations(u: ComputedHKDUsage) {
    allocUsageId = u.id;
    allocDialogOpen = true;
  }
</script>

<div class="space-y-4">
  <!-- Sub-view Switcher -->
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div
      {@attach slidingIndicator()}
      class="relative inline-flex max-w-full overflow-x-auto rounded-pill border border-border bg-surface-subtle p-0.5 text-sm"
    >
      <span
        aria-hidden="true"
        class="almanac-indicator-pill pointer-events-none absolute z-0 rounded-pill bg-sheet ring-1 ring-border"
      ></span>
      <button
        type="button"
        aria-pressed={subView === "usdt"}
        onclick={() => (subView = "usdt")}
        class={cn(
          "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 items-center rounded-pill px-3 py-1 font-display text-xs sm:text-sm pointer-coarse:min-h-10",
          subView === "usdt"
            ? "font-semibold text-foreground"
            : "font-medium text-muted-foreground hover:text-foreground"
        )}
      >
        USDT <span class="num ml-1 opacity-75">{usdtUsages.length}</span>
      </button>
      <button
        type="button"
        aria-pressed={subView === "hkd"}
        onclick={() => (subView = "hkd")}
        class={cn(
          "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 items-center rounded-pill px-3 py-1 font-display text-xs sm:text-sm pointer-coarse:min-h-10",
          subView === "hkd"
            ? "font-semibold text-foreground"
            : "font-medium text-muted-foreground hover:text-foreground"
        )}
      >
        HKD <span class="num ml-1 opacity-75">{hkdUsages.length}</span>
      </button>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <Button
        type="button"
        variant="outline"
        size="sm"
        onclick={() => (auditDialogOpen = true)}
      >
        <FileSpreadsheet class="size-3.5" aria-hidden="true" />
        <span>FIFO 分摊审计 <span class="num ml-0.5 opacity-75">({allocations.length})</span></span>
      </Button>
    </div>
  </div>

  {#key subView}
    <div class="almanac-enter">
      {#if subView === "hkd"}
        <OfframpHkdUsagesList
          {hkdUsages}
          bind:showExFeeCompare
          onAdd={onAddHKD}
          onOpenAllocations={openHkdAllocations}
          onEdit={onEditHKD}
          onDelete={onDeleteHKD}
        />
      {:else}
        <OfframpUsdtUsagesList
          {channels}
          {usdtUsages}
          bind:showExFeeCompare
          onAdd={onAddUSDT}
          onEdit={onEditUSDT}
          onDelete={onDeleteUSDT}
        />
      {/if}
    </div>
  {/key}
</div>

<HkdAllocationsDialog
  bind:open={allocDialogOpen}
  usage={allocUsage}
  {resolveBatchDisplay}
/>

<FifoAuditDialog
  bind:open={auditDialogOpen}
  {allocations}
  {resolveBatchDisplay}
/>
