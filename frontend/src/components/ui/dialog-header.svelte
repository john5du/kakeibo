<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";
  import { cn } from "@/lib/utils";

  let { class: className, children, ...rest }: HTMLAttributes<HTMLDivElement> & { children?: Snippet } =
    $props();
</script>

<div {...rest} class={cn("border-b border-border md:border-b-2 md:border-rule-2 flex min-h-12 shrink-0 flex-col justify-center py-2.5 pr-16 pl-4 [overflow-wrap:anywhere] sm:pl-6 md:block md:min-h-0 md:py-4 short-screen:py-2.5", className)}>
  {@render children?.()}
</div>
