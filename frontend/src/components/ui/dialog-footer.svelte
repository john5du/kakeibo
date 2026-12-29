<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";
  import { cn } from "@/lib/utils";

  let { class: className, children, ...rest }: HTMLAttributes<HTMLDivElement> & { children?: Snippet } =
    $props();
</script>

<div
  {...rest}
  class={cn(
    "shrink-0 flex flex-col-reverse gap-2 border-t border-border bg-surface-subtle/60 px-5 py-3.5 pb-[max(0.875rem,env(safe-area-inset-bottom))] sm:flex-row sm:items-center sm:justify-end sm:px-6 sm:pb-3.5",
    className
  )}
>
  {@render children?.()}
</div>
