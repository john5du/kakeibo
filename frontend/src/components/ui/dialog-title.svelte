<script lang="ts">
  import type { Snippet } from "svelte";
  import type { DialogTitleProps } from "bits-ui";
  import { Dialog as DialogPrimitive } from "bits-ui";
  import { cn } from "@/lib/utils";

  let { class: className, children, ...rest }: DialogTitleProps & { class?: string; children?: Snippet } =
    $props();
</script>

<DialogPrimitive.Title {...rest} class={cn("font-display text-base font-semibold text-foreground", className)}>
  {@render children?.()}
</DialogPrimitive.Title>
