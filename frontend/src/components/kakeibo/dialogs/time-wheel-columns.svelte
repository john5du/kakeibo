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

  const columns = $derived([
    { title: "时", label: "选择小时", items: HOURS, value: hour, onChange: onHourChange },
    { title: "分", label: "选择分钟", items: MINUTES, value: minute, onChange: onMinuteChange }
  ]);
  let lists = $state<HTMLDivElement[]>([]);

  export async function centerSelected() {
    await tick();
    for (const list of lists) {
      const active = list?.querySelector<HTMLElement>('[aria-pressed="true"]');
      if (!active) continue;
      list.scrollTop = Math.max(0, active.offsetTop - (list.clientHeight - active.clientHeight) / 2);
    }
  }

  onMount(() => {
    void centerSelected();
  });
</script>

<div class="grid grid-cols-2 divide-x divide-border overflow-hidden rounded-pill border border-border bg-card">
  {#each columns as column, index (column.title)}
    <div class="min-w-0">
      <div class="border-b border-border bg-surface-subtle/60 py-1 text-center font-body text-xs font-medium text-muted-foreground">
        {column.title}
      </div>
      <div
        bind:this={lists[index]}
        role="group"
        aria-label={column.label}
        class="relative h-[11.75rem] snap-y snap-proximity touch-pan-y overflow-y-auto overscroll-contain p-1 pointer-coarse:h-[8.75rem]"
      >
        {#each column.items as item (item)}
          {const selected = $derived(column.value === item)}
          <button
            type="button"
            aria-pressed={selected}
            onclick={() => column.onChange(item)}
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
  {/each}
</div>
