<script lang="ts">
  import { onMount } from "svelte";
  import { flip } from "svelte/animate";
  import { cubicIn, cubicOut } from "svelte/easing";
  import { fly } from "svelte/transition";
  import { Check, CircleAlert, Info, X } from "@lucide/svelte";
  import { APP_TOAST_EVENT, type AppToastEventDetail, type ToastLevel } from "@/lib/toast";
  import { cn } from "@/lib/utils";

  const SUCCESS_INFO_DURATION_MS = 3000;
  const ERROR_DURATION_MS = 4800;
  const MAX_TOASTS = 3;

  type ToastTimer = {
    timerId: number | null;
    startedAt: number;
    remainingMs: number;
  };

  let toasts = $state<AppToastEventDetail[]>([]);
  const timers = new Map<string, ToastTimer>();

  function prefersReducedMotion(): boolean {
    if (typeof window === "undefined" || !window.matchMedia) return false;
    return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  }

  function durationFor(level: ToastLevel): number {
    return level === "error" ? ERROR_DURATION_MS : SUCCESS_INFO_DURATION_MS;
  }

  function iconChipClass(level: ToastLevel): string {
    switch (level) {
      case "success":
        return "bg-success-soft text-success";
      case "info":
        return "bg-info-soft text-info";
      default:
        return "bg-destructive-soft text-destructive";
    }
  }

  function clearTimer(id: string) {
    const entry = timers.get(id);
    if (!entry) return;
    if (entry.timerId !== null) {
      window.clearTimeout(entry.timerId);
    }
    timers.delete(id);
  }

  function scheduleDismiss(id: string, ms: number) {
    const existing = timers.get(id);
    if (existing?.timerId !== null && existing?.timerId !== undefined) {
      window.clearTimeout(existing.timerId);
    }
    const timerId = window.setTimeout(() => dismiss(id), ms);
    timers.set(id, {
      timerId,
      startedAt: Date.now(),
      remainingMs: ms
    });
  }

  function pauseToast(id: string) {
    const entry = timers.get(id);
    if (!entry || entry.timerId === null) return;
    window.clearTimeout(entry.timerId);
    const elapsed = Date.now() - entry.startedAt;
    entry.remainingMs = Math.max(400, entry.remainingMs - elapsed);
    entry.timerId = null;
  }

  function resumeToast(id: string) {
    const entry = timers.get(id);
    if (!entry || entry.timerId !== null) return;
    scheduleDismiss(id, entry.remainingMs);
  }

  function dismiss(id: string) {
    clearTimer(id);
    toasts = toasts.filter((item) => item.id !== id);
  }

  onMount(() => {
    const onToast = (event: Event) => {
      const custom = event as CustomEvent<AppToastEventDetail>;
      const detail = custom.detail;
      const trimmedMessage = detail?.message?.trim();
      if (!trimmedMessage) return;

      const duration = durationFor(detail.level);
      const duplicate = toasts.find(
        (item) => item.level === detail.level && item.message.trim() === trimmedMessage
      );
      if (duplicate) {
        scheduleDismiss(duplicate.id, duration);
        return;
      }

      const next = [...toasts, { ...detail, message: trimmedMessage }];
      while (next.length > MAX_TOASTS) {
        const oldest = next.shift();
        if (oldest) {
          clearTimer(oldest.id);
        }
      }
      toasts = next;
      scheduleDismiss(detail.id, duration);
    };

    window.addEventListener(APP_TOAST_EVENT, onToast as EventListener);
    return () => {
      window.removeEventListener(APP_TOAST_EVENT, onToast as EventListener);
      for (const id of Array.from(timers.keys())) {
        clearTimer(id);
      }
    };
  });
</script>

{#if toasts.length > 0}
  <div
    class="pointer-events-none fixed inset-x-3 top-[calc(3.625rem+0.75rem+var(--dev-banner-h,0px)+env(safe-area-inset-top))] z-[500] flex flex-col items-center gap-2 sm:inset-x-4"
  >
    {#each toasts as toast (toast.id)}
      <div
        role={toast.level === "error" ? "alert" : "status"}
        aria-live={toast.level === "error" ? "assertive" : "polite"}
        aria-atomic="true"
        in:fly={{ y: -8, duration: prefersReducedMotion() ? 0 : 200, easing: cubicOut }}
        out:fly={{ y: -6, duration: prefersReducedMotion() ? 0 : 150, easing: cubicIn }}
        animate:flip={{ duration: prefersReducedMotion() ? 0 : 180 }}
        onmouseenter={() => pauseToast(toast.id)}
        onmouseleave={() => resumeToast(toast.id)}
        onfocusin={() => pauseToast(toast.id)}
        onfocusout={(event) => {
          if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
            resumeToast(toast.id);
          }
        }}
        class={cn(
          "pointer-events-auto toast-surface w-fit max-w-[min(28rem,100%)] rounded-pill border text-foreground",
          toast.level === "error" ? "border-destructive-border" : "border-[var(--toast-border)]"
        )}
      >
        <div class="flex items-center gap-2.5 py-2 pr-2 pl-2.5">
          <div
            class={cn(
              "flex size-5 shrink-0 items-center justify-center rounded-pill",
              iconChipClass(toast.level)
            )}
          >
            {#if toast.level === "success"}
              <Check class="size-3.5" strokeWidth={2.5} aria-hidden="true" />
            {:else if toast.level === "info"}
              <Info class="size-3.5" strokeWidth={2.25} aria-hidden="true" />
            {:else}
              <CircleAlert class="size-3.5" strokeWidth={2.25} aria-hidden="true" />
            {/if}
          </div>
          <p
            class="min-w-0 flex-1 break-words [overflow-wrap:anywhere] font-display text-sm font-medium leading-snug text-foreground"
          >
            {toast.message}
          </p>
          <button
            type="button"
            onclick={() => dismiss(toast.id)}
            class="surface-transition focus-ring-inset -my-1 -mr-0.5 flex size-6 shrink-0 items-center justify-center rounded-pill text-muted-foreground/75 hover:bg-surface-subtle hover:text-foreground pointer-coarse:-my-2 pointer-coarse:-mr-2"
            aria-label="关闭通知"
          >
            <X class="size-3.5" aria-hidden="true" />
          </button>
        </div>
      </div>
    {/each}
  </div>
{/if}
