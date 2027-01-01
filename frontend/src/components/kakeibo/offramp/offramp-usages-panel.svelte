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
  import SegmentedFilter from "@/components/ui/segmented-filter.svelte";
  import type {
    ComputedAllocation,
    ComputedBatch,
    ComputedHKDUsage,
    ComputedUSDTUsage,
    OfframpChannel
  } from "@/lib/types";

  let {
    subView = $bindable<"usdt" | "hkd">("usdt"),
    channels = [],
    batches = [],
    hkdUsages = [],
    usdtUsages = [],
    allocations = [],
    onEditHKD,
    onDeleteHKD,
    onEditUSDT,
    onDeleteUSDT
  }: {
    subView?: "usdt" | "hkd";
    channels?: OfframpChannel[];
    batches?: ComputedBatch[];
    hkdUsages: ComputedHKDUsage[];
    usdtUsages: ComputedUSDTUsage[];
    allocations: ComputedAllocation[];
    onEditHKD: (u: ComputedHKDUsage) => void;
    onDeleteHKD: (u: ComputedHKDUsage) => void;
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
  <div class="flex flex-wrap items-center justify-between gap-2">
    <SegmentedFilter
      label="去向币种"
      class="text-sm max-md:flex-1"
      value={subView}
      onSelect={(id) => (subView = id)}
      options={[
        { id: "usdt", label: "USDT", count: usdtUsages.length },
        { id: "hkd", label: "HKD", count: hkdUsages.length }
      ]}
    />

    {#if subView === "hkd"}
      <div class="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          class="max-[360px]:gap-1 max-[360px]:px-2"
          onclick={() => (auditDialogOpen = true)}
        >
          <FileSpreadsheet class="size-3.5" aria-hidden="true" />
          <span>FIFO 审计 <span class="num ml-0.5 opacity-75 max-[360px]:sr-only">({allocations.length})</span></span>
        </Button>
      </div>
    {/if}
  </div>

  {#key subView}
    <div class="almanac-enter">
      {#if subView === "hkd"}
        <OfframpHkdUsagesList
          {hkdUsages}
          bind:showExFeeCompare
          onOpenAllocations={openHkdAllocations}
          onEdit={onEditHKD}
          onDelete={onDeleteHKD}
        />
      {:else}
        <OfframpUsdtUsagesList
          {channels}
          {usdtUsages}
          bind:showExFeeCompare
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
