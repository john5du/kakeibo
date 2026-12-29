<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";
  import { cn } from "@/lib/utils";

  let { class: className, children, ...rest }: HTMLAttributes<HTMLDivElement> & { children?: Snippet } =
    $props();
</script>

<div {...rest} class={cn("min-h-0 min-w-0 flex-1 overflow-y-auto overscroll-contain scroll-py-3 px-4 py-4 sm:px-6 short-screen:py-2.5", className)}>
  {@render children?.()}
</div>
