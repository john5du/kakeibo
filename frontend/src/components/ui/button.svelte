<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLButtonAttributes } from "svelte/elements";
  import { cn } from "@/lib/utils";
  import { buttonVariants, type ButtonVariantProps } from "./button-variants.ts";

  let {
    variant = "default",
    size = "default",
    class: className,
    children,
    ...rest
  }: HTMLButtonAttributes & ButtonVariantProps & { children?: Snippet } = $props();
</script>

<button {...rest} class={cn(buttonVariants({ variant, size }), className)}>
  {@render children?.()}
</button>
