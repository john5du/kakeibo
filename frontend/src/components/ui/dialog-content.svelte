<script lang="ts">
  import type { Snippet } from "svelte";
  import type { DialogContentProps as BitsDialogContentProps } from "bits-ui";
  import { Dialog as DialogPrimitive } from "bits-ui";
  import { X } from "@lucide/svelte";
  import { cn } from "@/lib/utils";

  export type DialogSize = "sm" | "md" | "lg";

  const dialogSizeClassName: Record<DialogSize, string> = {
    sm: "sm:h-auto sm:w-[min(32rem,94vw)] sm:max-w-[32rem] sm:max-h-[min(90dvh,100%)]",
    md: "sm:h-auto sm:w-[min(40rem,94vw)] sm:max-w-[40rem] sm:max-h-[min(90dvh,100%)]",
    lg: "sm:h-auto sm:w-[min(50rem,94vw)] sm:max-w-[50rem] sm:max-h-[min(90dvh,100%)]"
  };

  const dialogContentBaseClassName =
    "fixed z-[400] flex w-full flex-col gap-0 overflow-hidden border border-border bg-card text-foreground shadow-[var(--shadow-dialog)] " +
    "inset-x-0 bottom-0 max-h-[min(92dvh,100%)] rounded-t-card border-b-0 p-0 " +
    "data-[state=open]:animate-slide-in-up data-[state=closed]:animate-slide-out-down " +
    "sm:inset-x-auto sm:bottom-auto sm:left-[50%] sm:top-[50%] sm:translate-x-[-50%] sm:translate-y-[-50%] sm:rounded-card sm:border-b sm:p-0 " +
    "sm:data-[state=open]:animate-dialog-in sm:data-[state=closed]:animate-dialog-out";

  const dialogCloseClassName =
    "ui-control surface-transition focus-ring-inset absolute right-3 top-3 z-20 flex h-8 w-8 items-center justify-center rounded-full bg-transparent p-0 text-muted-foreground hover:bg-surface-subtle hover:text-foreground sm:right-5 sm:top-4";

  type Props = BitsDialogContentProps & {
    size?: DialogSize;
    class?: string;
    children?: Snippet;
  };

  let { class: className, children, size = "sm", ...rest }: Props = $props();
</script>

<DialogPrimitive.Portal>
  <DialogPrimitive.Overlay
    class="overlay-scrim-strong fixed inset-0 z-[400] data-[state=open]:animate-fade-in-fast data-[state=closed]:animate-fade-out-fast"
  />
  <DialogPrimitive.Content
    data-dialog-content="true"
    data-dialog-size={size}
    class={cn(dialogContentBaseClassName, dialogSizeClassName[size], className)}
    {...rest}
  >
    {@render children?.()}
    <DialogPrimitive.Close data-slot="close" class={dialogCloseClassName}>
      <X class="h-4 w-4" aria-hidden="true" />
      <span class="sr-only">关闭</span>
    </DialogPrimitive.Close>
  </DialogPrimitive.Content>
</DialogPrimitive.Portal>
