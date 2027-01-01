<script lang="ts">
  import { ChevronLeft, ChevronRight } from "@lucide/svelte";
  import type { Snippet } from "svelte";
  import { Button } from "@/components/ui/button";

  let {
    children,
    width = $bindable(0),
    contentWidth,
    label,
    hint,
    snap = false
  }: {
    children: Snippet;
    width?: number;
    contentWidth: number;
    label: string;
    hint: string;
    snap?: boolean;
  } = $props();

  let viewport: HTMLDivElement;
  let offset = $state(0);
  const end = $derived(contentWidth - width);

  function move(direction: -1 | 1) {
    // Keep part of the previous section visible when tracing a continuous flow.
    viewport.scrollBy({ left: direction * width * (snap ? 1 : 0.8) });
  }
</script>

<div
  bind:this={viewport}
  bind:clientWidth={width}
  onscroll={() => (offset = viewport.scrollLeft)}
  class={["relative mx-2 flex min-w-0 flex-1 flex-col overflow-x-auto overscroll-x-contain scroll-smooth py-3 motion-reduce:scroll-auto sm:mx-4",
    snap && "snap-x snap-mandatory"]}
>
  {@render children()}
</div>
{#if width && end > 1}
  <div class="flex items-center justify-between gap-2 border-t border-border bg-surface-subtle/25 px-1 text-muted-foreground">
    <Button type="button" variant="ghost" size="icon-sm" aria-label={`向左查看${label}`}
      disabled={offset <= 1} onclick={() => move(-1)}>
      <ChevronLeft class="size-4" aria-hidden="true" />
    </Button>
    <span class="text-center font-body text-xs text-balance">{hint}</span>
    <Button type="button" variant="ghost" size="icon-sm" aria-label={`向右查看${label}`}
      disabled={offset >= end - 1} onclick={() => move(1)}>
      <ChevronRight class="size-4" aria-hidden="true" />
    </Button>
  </div>
{/if}
