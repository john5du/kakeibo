<script lang="ts">
  import type { Snippet } from "svelte";
  import type { DialogDescriptionProps } from "bits-ui";
  import { Dialog as DialogPrimitive } from "bits-ui";
  import { cn } from "@/lib/utils";

  let {
    class: className,
    children,
    ...rest
  }: DialogDescriptionProps & { class?: string; children?: Snippet } = $props();
</script>

<DialogPrimitive.Description {...rest} class={cn("mt-1 text-xs text-muted-foreground max-md:text-balance short-screen:line-clamp-1", className)}>
  {@render children?.()}
</DialogPrimitive.Description>
