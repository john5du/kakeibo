<script lang="ts">
  import type { Snippet } from "svelte";
  import type { SelectItemProps } from "bits-ui";
  import { Select as SelectPrimitive } from "bits-ui";
  import { Check } from "@lucide/svelte";
  import { cn } from "@/lib/utils";

  let {
    class: className,
    children,
    label,
    value,
    ...rest
  }: SelectItemProps & { class?: string; label?: string; children?: Snippet } = $props();
</script>

<SelectPrimitive.Item
  {value}
  label={label ?? value}
  {...rest}
  class={cn(
    "group/item relative flex min-h-9 w-full cursor-pointer select-none [overflow-wrap:anywhere] max-md:min-h-11 pointer-coarse:min-h-11 items-center rounded-pill py-1.5 pr-9 pl-2 font-body text-sm outline-none focus:bg-surface-hover data-[highlighted]:bg-surface-hover data-[selected]:bg-selection/80 data-[selected]:font-medium data-[selected]:text-selection-foreground data-[disabled]:pointer-events-none data-[disabled]:opacity-50",
    className
  )}
>
  {@render children?.()}
  <Check class="absolute right-2.5 hidden size-4 text-primary-signal group-data-[selected]/item:block" strokeWidth={2.5} aria-hidden="true" />
</SelectPrimitive.Item>
