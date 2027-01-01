<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";
  import { cn } from "@/lib/utils";

  let { class: className, children, ...rest }: HTMLAttributes<HTMLDivElement> & { children?: Snippet } =
    $props();
</script>

<div {...rest} class={cn("border-b border-border sm:border-b-2 sm:border-rule-2 flex min-h-14 shrink-0 flex-col justify-center py-3 pr-16 pl-4 [overflow-wrap:anywhere] sm:block sm:min-h-0 sm:py-4 sm:pr-16 sm:pl-6 short-screen:py-2.5", className)}>
  {@render children?.()}
</div>
