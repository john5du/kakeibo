<script lang="ts">
  import type { Snippet } from "svelte";
  import { Dialog as DialogPrimitive } from "bits-ui";

  let {
    open = $bindable(false),
    children
  }: { open?: boolean; children?: Snippet } = $props();
</script>

<DialogPrimitive.Root bind:open>
  {@render children?.()}
</DialogPrimitive.Root>
