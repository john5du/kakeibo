<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";
  import { cn } from "@/lib/utils";

  let { class: className, children, ...rest }: HTMLAttributes<HTMLDivElement> & { children?: Snippet } =
    $props();
</script>

<div {...rest} class={cn("almanac-rule-firm shrink-0 py-3.5 pr-14 pl-4 [overflow-wrap:anywhere] sm:py-4 sm:pr-16 sm:pl-6 short-screen:py-2.5", className)}>
  {@render children?.()}
</div>
