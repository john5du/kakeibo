<script lang="ts">
  import { onMount, tick } from "svelte";
  import { Check } from "@lucide/svelte";
  import { cn } from "@/lib/utils";

  const HOURS = Array.from({ length: 24 }, (_, i) => i);
  const MINUTES = Array.from({ length: 60 }, (_, i) => i);

  let {
    hour,
    minute,
    onHourChange,
    onMinuteChange
  }: {
    hour: number;
    minute: number;
    onHourChange: (hour: number) => void;
    onMinuteChange: (minute: number) => void;
  } = $props();

  let hourListEl = $state<HTMLDivElement | null>(null);
  let minuteListEl = $state<HTMLDivElement | null>(null);

  function centerActiveOption(container: HTMLDivElement | null, selector: string) {
    if (!container) return;
    const active = container.querySelector<HTMLElement>(selector);
    if (!active) return;
    container.scrollTop = Math.max(0, active.offsetTop - (container.clientHeight - active.clientHeight) / 2);
  }

  export async function centerSelected() {
    await tick();
    centerActiveOption(hourListEl, `[data-hour="${hour}"]`);
    centerActiveOption(minuteListEl, `[data-minute="${minute}"]`);
  }

  onMount(() => {
    void centerSelected();
  });
</script>

<div class="grid grid-cols-2 divide-x divide-border overflow-hidden rounded-pill border border-border bg-card">
  <div class="min-w-0">
    <div class="border-b border-border bg-surface-subtle/60 py-1 text-center font-body text-xs font-medium text-muted-foreground">
      时
    </div>
    <div
      bind:this={hourListEl}
      role="group"
      aria-label="选择小时"
      class="relative h-[11.75rem] snap-y snap-proximity touch-pan-y overflow-y-auto overscroll-contain p-1 pointer-coarse:h-[8.75rem]"
    >
      {#each HOURS as item (item)}
        {const selected = $derived(hour === item)}
        <button
          type="button"
          data-hour={item}
          aria-pressed={selected}
          onclick={() => onHourChange(item)}
          class={cn(
            "num surface-transition focus-ring-inset relative flex min-h-9 w-full min-w-0 snap-center items-center justify-center rounded-pill border border-transparent font-mono text-sm pointer-coarse:min-h-11",
            selected
              ? "border-primary-signal bg-selection font-semibold text-selection-foreground"
              : "text-foreground hover:bg-surface-subtle"
          )}
        >
          <span>{String(item).padStart(2, "0")}</span>
          {#if selected}
            <Check class="absolute right-2 size-3.5 text-primary-signal" aria-hidden="true" />
          {/if}
        </button>
      {/each}
    </div>
  </div>

  <div class="min-w-0">
    <div class="border-b border-border bg-surface-subtle/60 py-1 text-center font-body text-xs font-medium text-muted-foreground">
      分
    </div>
    <div
      bind:this={minuteListEl}
      role="group"
      aria-label="选择分钟"
      class="relative h-[11.75rem] snap-y snap-proximity touch-pan-y overflow-y-auto overscroll-contain p-1 pointer-coarse:h-[8.75rem]"
    >
      {#each MINUTES as item (item)}
        {const selected = $derived(minute === item)}
        <button
          type="button"
          data-minute={item}
          aria-pressed={selected}
          onclick={() => onMinuteChange(item)}
          class={cn(
            "num surface-transition focus-ring-inset relative flex min-h-9 w-full min-w-0 snap-center items-center justify-center rounded-pill border border-transparent font-mono text-sm pointer-coarse:min-h-11",
            selected
              ? "border-primary-signal bg-selection font-semibold text-selection-foreground"
              : "text-foreground hover:bg-surface-subtle"
          )}
        >
          <span>{String(item).padStart(2, "0")}</span>
          {#if selected}
            <Check class="absolute right-2 size-3.5 text-primary-signal" aria-hidden="true" />
          {/if}
        </button>
      {/each}
    </div>
  </div>
</div>
