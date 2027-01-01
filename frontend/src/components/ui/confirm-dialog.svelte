<script lang="ts">
  import { AlertDialog as AlertDialogPrimitive } from "bits-ui";
  import DialogFooter from "@/components/ui/dialog-footer.svelte";
  import { Button } from "@/components/ui/button";
  import Spinner from "@/components/ui/spinner.svelte";

  let {
    open = $bindable(false),
    title,
    description,
    confirmLabel = "确认",
    busy = false,
    onConfirm
  }: {
    open?: boolean;
    title: string;
    description: string;
    confirmLabel?: string;
    busy?: boolean;
    onConfirm: () => void | Promise<void>;
  } = $props();

  async function handleConfirm() {
    if (busy) return;
    await onConfirm();
  }

  function handleOpenChange(next: boolean) {
    if (!next && busy) return;
    open = next;
  }
</script>

<AlertDialogPrimitive.Root bind:open={() => open, handleOpenChange}>
  <AlertDialogPrimitive.Portal>
    <AlertDialogPrimitive.Overlay
      class="overlay-scrim-strong fixed inset-0 z-[420] data-[state=open]:animate-fade-in-fast data-[state=closed]:animate-fade-out-fast"
    />
    <AlertDialogPrimitive.Content
      class="fixed inset-x-0 bottom-0 z-[420] flex max-h-[92dvh] w-full flex-col overflow-hidden rounded-t-card sm:rounded-card border-x-0 border-t-2 border-b-0 border-rule-strong border-t-destructive bg-card text-foreground data-[state=open]:animate-slide-in-up data-[state=closed]:animate-slide-out-down sm:inset-x-auto sm:top-[50%] sm:bottom-auto sm:left-[50%] sm:w-[min(28rem,94vw)] sm:max-w-[28rem] sm:translate-x-[-50%] sm:translate-y-[-50%] sm:border-2 sm:border-t-destructive sm:data-[state=open]:animate-dialog-in sm:data-[state=closed]:animate-dialog-out"
    >
      <div class="min-h-0 overflow-y-auto px-4 pt-5 pb-4 [overflow-wrap:anywhere] sm:px-6">
        <AlertDialogPrimitive.Title class="font-display text-base font-semibold text-foreground">
          {title}
        </AlertDialogPrimitive.Title>
        <AlertDialogPrimitive.Description class="mt-2 font-body text-sm leading-relaxed text-muted-foreground">
          {description}
        </AlertDialogPrimitive.Description>
      </div>
      <DialogFooter>
        <Button
          type="button"
          variant="outline"
          disabled={busy}
          onclick={() => handleOpenChange(false)}
        >
          取消
        </Button>
        <Button type="button" variant="destructive" disabled={busy} onclick={handleConfirm}>
          {#if busy}
            <Spinner class="size-4" />
          {/if}
          <span>{confirmLabel}</span>
        </Button>
      </DialogFooter>
    </AlertDialogPrimitive.Content>
  </AlertDialogPrimitive.Portal>
</AlertDialogPrimitive.Root>
