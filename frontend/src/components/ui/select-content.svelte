<script lang="ts">
  import type { Snippet } from "svelte";
  import type { SelectContentProps } from "bits-ui";
  import { Select as SelectPrimitive } from "bits-ui";
  import { ChevronDown, ChevronUp } from "@lucide/svelte";
  import { cn } from "@/lib/utils";

  let {
    class: className,
    children,
    sideOffset = 5,
    collisionPadding = 12,
    ...rest
  }: SelectContentProps & { class?: string; children?: Snippet; sideOffset?: number; collisionPadding?: number } = $props();
</script>

<SelectPrimitive.Portal>
  <SelectPrimitive.Content
    {sideOffset}
    {collisionPadding}
    class={cn(
      "select-menu relative z-[460] overflow-hidden rounded-card border border-rule-strong/65 bg-popover text-popover-foreground data-[state=open]:animate-fade-in-fast data-[state=closed]:pointer-events-none data-[state=closed]:animate-fade-out-fast",
      className
    )}
    {...rest}
  >
    <SelectPrimitive.ScrollUpButton class="select-edge top-0 flex cursor-default items-center justify-center py-1">
      <ChevronUp class="h-4 w-4" aria-hidden="true" />
    </SelectPrimitive.ScrollUpButton>
    <SelectPrimitive.Viewport class="min-h-0 w-full overscroll-contain p-1">
      {@render children?.()}
    </SelectPrimitive.Viewport>
    <SelectPrimitive.ScrollDownButton class="select-edge bottom-0 flex cursor-default items-center justify-center py-1">
      <ChevronDown class="h-4 w-4" aria-hidden="true" />
    </SelectPrimitive.ScrollDownButton>
  </SelectPrimitive.Content>
</SelectPrimitive.Portal>

<style>
  :global(.select-menu) {
    --menu-width: var(--bits-floating-available-width, calc(100vw - 24px));
    --trigger-width: var(--bits-floating-anchor-width, 8rem);
    min-width: min(var(--menu-width), var(--trigger-width));
    max-width: min(var(--menu-width), max(24rem, var(--trigger-width)));
    max-height: min(22rem, var(--bits-floating-available-height, 22rem));
  }

  @media (width < 48rem), (pointer: coarse) {
    :global(.select-menu) {
      --menu-surface: light-dark(color-mix(in oklab, var(--popover) 40%, white), var(--surface-strong));
      background: var(--menu-surface);
      max-height: min(calc(6 * 2.75rem + 0.5rem + 2px), 48dvh, var(--bits-floating-available-height, 48dvh));
    }

    /* Keep the list still when a scroll affordance appears at either edge. */
    :global(.select-menu .select-edge) {
      position: absolute;
      inset-inline: 0;
      z-index: 1;
      height: 1rem;
      pointer-events: none;
      color: var(--muted-foreground);
      padding: 0;
      background: linear-gradient(to bottom, var(--menu-surface), transparent);
    }
    :global(.select-menu .select-edge:last-child) {
      background: linear-gradient(to top, var(--menu-surface), transparent);
    }
    :global(.select-menu .select-edge svg) { height: 0.875rem; }
  }
</style>
