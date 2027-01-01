<script lang="ts">
  import { AlertDialog, Dialog } from "bits-ui";
  import { X } from "@lucide/svelte";

  let { alert = false, disabled = false, inline = false }: { alert?: boolean; disabled?: boolean; inline?: boolean } = $props();
  const Close = $derived(alert ? AlertDialog.Cancel : Dialog.Close);
</script>

<Close
  type="button"
  aria-label="关闭"
  {disabled}
  class={["ui-control surface-transition focus-ring-inset group flex size-11 shrink-0 items-center justify-center rounded-full text-muted-foreground hover:text-foreground disabled:opacity-50",
    !inline && "absolute top-0.5 right-2 z-20 sm:right-3 md:top-1.5 short-screen:top-0"]}
>
  <span class="flex size-8 items-center justify-center rounded-full bg-surface-subtle group-hover:bg-surface-hover">
    <X class="size-[18px]" aria-hidden="true" />
  </span>
</Close>
