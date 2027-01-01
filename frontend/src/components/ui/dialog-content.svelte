<script lang="ts">
  import type { Snippet } from "svelte";
  import type { DialogContentProps as BitsDialogContentProps } from "bits-ui";
  import { Dialog as DialogPrimitive } from "bits-ui";
  import DialogClose from "./dialog-close.svelte";
  import { cn } from "@/lib/utils";

  type DialogSize = "sm" | "md";

  const dialogSizeClassName: Record<DialogSize, string> = {
    sm: "sm:h-auto sm:w-[min(32rem,94vw)] sm:max-w-[32rem]",
    md: "sm:h-auto sm:w-[min(40rem,94vw)] sm:max-w-[40rem]"
  };

  const dialogContentBaseClassName =
    "fixed z-[400] flex w-full flex-col gap-0 overflow-hidden rounded-t-card sm:rounded-card border-x-0 border-t border-b-0 border-rule-strong bg-card text-foreground " +
    "inset-x-0 p-0 " +
    "data-[state=open]:animate-slide-in-up data-[state=closed]:animate-slide-out-down " +
    "sm:inset-x-auto sm:left-[50%] sm:translate-x-[-50%] sm:translate-y-[-50%] sm:border-2 sm:p-0 " +
    "sm:data-[state=open]:animate-dialog-in sm:data-[state=closed]:animate-dialog-out";

  type Props = BitsDialogContentProps & {
    size?: DialogSize;
    busy?: boolean;
    class?: string;
    children?: Snippet;
  };

  let { class: className, children, size = "sm", busy = false, ref = $bindable(null), ...rest }: Props = $props();

  // The on-screen keyboard can shrink the visual viewport without changing dvh.
  // Only follow the unobscured area while the form is open and the user isn't zooming.
  $effect(() => {
    const panel = ref;
    const viewport = window.visualViewport;
    if (!panel || !viewport || !window.matchMedia("(pointer: coarse)").matches) return;

    function fitViewport() {
      if (!panel || !viewport) return;
      const obscured = window.innerHeight - viewport.height;
      if (viewport.scale !== 1 || obscured < 1) {
        panel.style.removeProperty("--visible-height");
        panel.style.removeProperty("--visible-top");
        return;
      }
      panel.style.setProperty("--visible-height", `${viewport.height}px`);
      panel.style.setProperty("--visible-top", `${viewport.offsetTop}px`);
    }

    function revealField() {
      const field = document.activeElement;
      if (panel?.style.getPropertyValue("--visible-height") && field instanceof HTMLElement &&
          panel.contains(field) && field.matches("input, textarea")) {
        field.scrollIntoView({ block: "nearest", behavior: "instant" });
      }
    }

    // Wait for the new dialog size. Some browsers resize it a frame after the keyboard event.
    const observer = new ResizeObserver(revealField);
    observer.observe(panel);
    fitViewport();
    panel.addEventListener("focusin", revealField);
    viewport.addEventListener("resize", fitViewport);
    viewport.addEventListener("scroll", fitViewport);
    return () => {
      observer.disconnect();
      panel.removeEventListener("focusin", revealField);
      viewport.removeEventListener("resize", fitViewport);
      viewport.removeEventListener("scroll", fitViewport);
    };
  });
</script>

<DialogPrimitive.Portal>
  <DialogPrimitive.Overlay
    class="overlay-scrim-strong fixed inset-0 z-[400] data-[state=open]:animate-fade-in-fast data-[state=closed]:animate-fade-out-fast"
  />
  <DialogPrimitive.Content
    bind:ref
    escapeKeydownBehavior={busy ? "ignore" : "close"}
    interactOutsideBehavior={busy ? "ignore" : "close"}
    onOpenAutoFocus={(event) => {
      if (!ref || !window.matchMedia("(pointer: coarse)").matches) return;
      event.preventDefault();
      ref.focus({ preventScroll: true });
    }}
    class={cn(dialogContentBaseClassName, dialogSizeClassName[size], "form-dialog outline-none", className)}
    {...rest}
  >
    {@render children?.()}
    <DialogClose disabled={busy} />
  </DialogPrimitive.Content>
</DialogPrimitive.Portal>

<style>
  :global(.form-dialog) {
    max-height: min(94dvh, calc(var(--visible-height, 100dvh) - env(safe-area-inset-top)));
    bottom: max(0px, 100dvh - var(--visible-height, 100dvh) - var(--visible-top, 0px));
  }
  @media (width < 48rem), (pointer: coarse) {
    /* A tap outside a menu should dismiss it without submitting the form.
       Leave the scroll container and other select triggers interactive. */
    :global(.form-dialog:has([data-select-trigger][aria-expanded="true"]) :is(button:not([data-select-trigger]), input, textarea, label, a)) {
      pointer-events: none;
    }
    :global(.form-dialog:has([data-select-trigger][aria-expanded="true"]))::after {
      content: "";
      position: absolute;
      inset: 0;
      z-index: 21;
      pointer-events: none;
      background: color-mix(in oklab, var(--overlay-strong) 23%, transparent);
    }
    :global(.form-dialog [data-select-trigger][aria-expanded="true"]) {
      position: relative;
      z-index: 22;
    }
  }
  @media (width >= 40rem) {
    :global(.form-dialog) {
      top: calc(var(--visible-top, 0px) + var(--visible-height, 100dvh) / 2);
      bottom: auto;
      max-height: min(90dvh, var(--visible-height, 100dvh));
      max-width: min(94vw, calc(100% - env(safe-area-inset-left) - env(safe-area-inset-right)));
    }
  }
</style>
