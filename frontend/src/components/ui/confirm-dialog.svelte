<script lang="ts">
  import { AlertDialog as AlertDialogPrimitive } from "bits-ui";
  import { Button } from "@/components/ui/button";
  import Spinner from "@/components/ui/spinner.svelte";

  let {
    open = $bindable(false),
    title,
    description,
    confirmLabel = "确认",
    cancelLabel = "取消",
    variant = "destructive",
    busy = false,
    onConfirm,
    onCancel
  }: {
    open?: boolean;
    title: string;
    description: string;
    confirmLabel?: string;
    cancelLabel?: string;
    variant?: "destructive" | "default";
    busy?: boolean;
    onConfirm: () => void | Promise<void>;
    onCancel?: () => void;
  } = $props();

  async function handleConfirm() {
    if (busy) return;
    await onConfirm();
  }

  function handleOpenChange(next: boolean) {
    if (!next && busy) return;
    open = next;
    if (!next) {
      onCancel?.();
    }
  }
</script>

<AlertDialogPrimitive.Root bind:open={() => open, handleOpenChange}>
  <AlertDialogPrimitive.Portal>
    <AlertDialogPrimitive.Overlay
      class="overlay-scrim-strong fixed inset-0 z-[420] data-[state=open]:animate-fade-in-fast data-[state=closed]:animate-fade-out-fast"
    />
    <AlertDialogPrimitive.Content
      class="fixed inset-x-0 bottom-0 z-[420] flex w-full flex-col overflow-hidden rounded-none border-2 border-b-0 border-rule-strong border-t-destructive bg-card text-foreground data-[state=open]:animate-slide-in-up data-[state=closed]:animate-slide-out-down sm:inset-x-auto sm:top-[50%] sm:bottom-auto sm:left-[50%] sm:w-[min(28rem,94vw)] sm:max-w-[28rem] sm:translate-x-[-50%] sm:translate-y-[-50%] sm:border-b-2 sm:data-[state=open]:animate-dialog-in sm:data-[state=closed]:animate-dialog-out"
    >
      <div class="px-5 pt-5 pb-4 sm:px-6">
        <AlertDialogPrimitive.Title class="font-display text-base font-semibold text-foreground">
          {title}
        </AlertDialogPrimitive.Title>
        <AlertDialogPrimitive.Description class="mt-2 font-body text-sm leading-relaxed text-muted-foreground">
          {description}
        </AlertDialogPrimitive.Description>
      </div>
      <div
        class="flex flex-col-reverse gap-2 border-t border-border bg-surface-subtle/60 px-5 py-3.5 pb-[max(0.875rem,env(safe-area-inset-bottom))] sm:flex-row sm:justify-end sm:px-6 sm:pb-3.5"
      >
        <Button
          type="button"
          variant="outline"
          disabled={busy}
          onclick={() => handleOpenChange(false)}
        >
          {cancelLabel}
        </Button>
        <Button type="button" {variant} disabled={busy} onclick={handleConfirm}>
          {#if busy}
            <Spinner class="size-4" />
          {/if}
          <span>{confirmLabel}</span>
        </Button>
      </div>
    </AlertDialogPrimitive.Content>
  </AlertDialogPrimitive.Portal>
</AlertDialogPrimitive.Root>
