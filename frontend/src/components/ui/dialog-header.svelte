<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";
  import { cn } from "@/lib/utils";

  let { class: className, children, ...rest }: HTMLAttributes<HTMLDivElement> & { children?: Snippet } =
    $props();
</script>

<div {...rest} class={cn("almanac-rule-firm shrink-0 px-5 py-4 pr-12 sm:px-6", className)}>
  {@render children?.()}
</div>
