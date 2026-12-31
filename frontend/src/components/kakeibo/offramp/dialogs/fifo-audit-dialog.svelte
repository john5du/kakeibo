<script lang="ts">
  import AllocationList from "@/components/kakeibo/offramp/allocation-list.svelte";
  import { Button } from "@/components/ui/button";
  import {
    Dialog,
    DialogBody,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle
  } from "@/components/ui/dialog";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import type { ComputedAllocation } from "@/lib/types";
  import { cn } from "@/lib/utils";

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
    <DialogBody class="space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div
          {@attach slidingIndicator()}
          class="relative inline-flex max-w-full overflow-x-auto rounded-pill border border-border bg-surface-subtle p-0.5 text-xs"
        >
          <span
            aria-hidden="true"
            class="almanac-indicator-pill pointer-events-none absolute z-0 rounded-pill bg-card ring-1 ring-border"
          ></span>
          {#each [
            { id: "all", label: `全部 (${reversedAllocs.length})` },
            { id: "auto", label: "自动 FIFO" },
            { id: "pinned", label: "原批次" }
          ] as f (f.id)}
            <button
              type="button"
              aria-pressed={auditModeFilter === f.id}
              onclick={() => (auditModeFilter = f.id as typeof auditModeFilter)}
              class={cn(
                "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 shrink-0 items-center rounded-pill px-2.5 py-1 font-display pointer-coarse:min-h-11",
                auditModeFilter === f.id
                  ? "font-semibold text-foreground"
                  : "font-medium text-muted-foreground hover:text-foreground"
              )}
            >
              {f.label}
            </button>
          {/each}
        </div>
      </div>

      {#if filteredAuditAllocs.length === 0}
        <p class="py-10 text-center font-body text-sm text-muted-foreground">暂无分摊记录</p>
      {:else}
        <AllocationList allocations={filteredAuditAllocs} {resolveBatchDisplay} showUsage />
      {/if}
    </DialogBody>
    <DialogFooter>
      <Button type="button" variant="outline" onclick={() => (open = false)}>关闭</Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
