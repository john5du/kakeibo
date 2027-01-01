<script lang="ts">
  import AllocationList from "@/components/kakeibo/offramp/allocation-list.svelte";
  import {
    Dialog,
    DialogBody,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle
  } from "@/components/ui/dialog";
  import SegmentedFilter from "@/components/ui/segmented-filter.svelte";
  import type { ComputedAllocation } from "@/lib/types";

  let {
    open = $bindable(false),
    allocations = [],
    resolveBatchDisplay
  }: {
    open?: boolean;
    allocations: ComputedAllocation[];
    resolveBatchDisplay: (batchId: number, batchCode: string) => string;
  } = $props();

  let auditModeFilter = $state<"all" | "auto" | "pinned">("all");

  const reversedAllocs = $derived([...allocations].reverse());
  const filteredAuditAllocs = $derived(
    auditModeFilter === "all" ? reversedAllocs : reversedAllocs.filter((a) => a.mode === auditModeFilter)
  );
</script>

<Dialog bind:open>
  <DialogContent size="md" class="sm:w-[min(64rem,94vw)] sm:max-w-[64rem]">
    <DialogHeader>
      <DialogTitle>HKD 分摊审计</DialogTitle>
      <DialogDescription>
        共 <span class="num font-mono text-foreground">{allocations.length}</span> 条，展示 HKD 去向与出金批次的匹配明细。
      </DialogDescription>
    </DialogHeader>
    <DialogBody class="space-y-3 pb-[max(1rem,env(safe-area-inset-bottom))]">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <SegmentedFilter
          label="分摊方式"
          value={auditModeFilter}
          onSelect={(id) => (auditModeFilter = id)}
          options={[
            { id: "all", label: "全部", count: reversedAllocs.length },
            { id: "auto", label: "自动 FIFO" },
            { id: "pinned", label: "原批次" }
          ]}
        />
      </div>

      {#if filteredAuditAllocs.length === 0}
        <p class="empty-state py-10 text-center font-body text-sm text-muted-foreground">暂无分摊记录</p>
      {:else}
        <AllocationList allocations={filteredAuditAllocs} {resolveBatchDisplay} showUsage />
      {/if}
    </DialogBody>
  </DialogContent>
</Dialog>
