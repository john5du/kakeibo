<script lang="ts">
  import { AlertDialog, Dialog } from "bits-ui";
  import { X } from "@lucide/svelte";

  let { alert = false, disabled = false }: { alert?: boolean; disabled?: boolean } = $props();
  const Close = $derived(alert ? AlertDialog.Cancel : Dialog.Close);
</script>

<Close
  type="button"
  aria-label="关闭"
  {disabled}
  class="ui-control surface-transition focus-ring-inset group absolute top-1.5 right-2 z-20 flex size-11 items-center justify-center rounded-full text-muted-foreground hover:text-foreground disabled:opacity-50 sm:right-3 short-screen:top-0"
>
  <span class="flex size-8 items-center justify-center rounded-full bg-surface-subtle group-hover:bg-surface-hover">
    <X class="size-[18px]" aria-hidden="true" />
  </span>
</Close>
