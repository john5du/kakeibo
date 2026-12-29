<script lang="ts">
  import type { Snippet } from "svelte";
  import type { SelectContentProps } from "bits-ui";
  import { Select as SelectPrimitive } from "bits-ui";
  import { ChevronDown, ChevronUp } from "@lucide/svelte";
  import { cn } from "@/lib/utils";

  let {
    class: className,
    children,
    sideOffset = 6,
    collisionPadding = 12,
    ...rest
  }: SelectContentProps & { class?: string; children?: Snippet; sideOffset?: number; collisionPadding?: number } = $props();
</script>

<SelectPrimitive.Portal>
  <SelectPrimitive.Content
    {sideOffset}
    {collisionPadding}
    class={cn(
      "relative z-[460] max-h-[min(22rem,var(--bits-floating-available-height,22rem))] min-w-[8rem] max-w-[min(var(--bits-floating-available-width),max(24rem,var(--bits-floating-anchor-width)))] overflow-hidden rounded-lg border border-border bg-popover text-popover-foreground shadow-[var(--shadow-menu)] data-[state=open]:animate-fade-in-fast data-[state=closed]:animate-fade-out-fast",
      className
    )}
    {...rest}
  >
    <SelectPrimitive.ScrollUpButton class="flex cursor-default items-center justify-center py-1">
      <ChevronUp class="h-4 w-4" aria-hidden="true" />
    </SelectPrimitive.ScrollUpButton>
    <SelectPrimitive.Viewport class="w-full min-w-[var(--bits-floating-anchor-width)] p-1">
      {@render children?.()}
    </SelectPrimitive.Viewport>
    <SelectPrimitive.ScrollDownButton class="flex cursor-default items-center justify-center py-1">
      <ChevronDown class="h-4 w-4" aria-hidden="true" />
    </SelectPrimitive.ScrollDownButton>
  </SelectPrimitive.Content>
</SelectPrimitive.Portal>
