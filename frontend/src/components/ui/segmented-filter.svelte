<script lang="ts" generics="T extends string">
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import { cn } from "@/lib/utils";

  let { label, options, value, onSelect, class: className }: {
    label: string;
    options: { id: T; label: string; count?: number }[];
    value: T;
    onSelect: (value: T) => void;
    class?: string;
  } = $props();
</script>

<div
  {@attach slidingIndicator()}
  role="group"
  aria-label={label}
  class={cn(
    "relative inline-flex w-full min-w-0 max-w-full overflow-x-auto rounded-pill border border-border bg-surface-subtle p-0.5 text-xs md:w-auto",
    className
  )}
>
  <span aria-hidden="true" class="almanac-indicator-pill pointer-events-none absolute rounded-pill bg-card ring-1 ring-border"></span>
  {#each options as option (option.id)}
    <button
      type="button"
      aria-pressed={value === option.id}
      onclick={() => onSelect(option.id)}
      class={cn(
        "surface-transition focus-ring-inset relative inline-flex min-h-11 min-w-11 grow shrink-0 items-center justify-center gap-1 rounded-pill px-1.5 py-1 whitespace-nowrap font-display min-[375px]:px-2.5 md:min-h-9 md:flex-none pointer-coarse:min-h-11",
        value === option.id
          ? "font-semibold text-foreground"
          : "font-medium text-muted-foreground hover:text-foreground"
      )}
    >
      {option.label}
      {#if option.count !== undefined}
        <span class="num text-xs text-muted-foreground">{option.count}</span>
      {/if}
    </button>
  {/each}
</div>
