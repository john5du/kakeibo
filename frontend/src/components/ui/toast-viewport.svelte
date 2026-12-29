<script lang="ts">
  import { onMount } from "svelte";
  import { CircleAlert, CircleCheckBig, Info, X } from "@lucide/svelte";
  import { APP_TOAST_EVENT, type AppToastEventDetail, type ToastLevel } from "@/lib/toast";
  import { cn } from "@/lib/utils";

  const DURATION_MS = 3600;

  let toasts = $state<AppToastEventDetail[]>([]);

  function toneBackground(level: ToastLevel) {
    switch (level) {
      case "success":
        return "bg-success";
      case "info":
        return "bg-info";
      default:
        return "bg-destructive";
    }
  }

  function dismiss(id: string) {
    toasts = toasts.filter((item) => item.id !== id);
  }

  onMount(() => {
    const onToast = (event: Event) => {
      const custom = event as CustomEvent<AppToastEventDetail>;
      const detail = custom.detail;
      if (!detail?.message?.trim()) return;
      toasts = [...toasts, detail];
      window.setTimeout(() => dismiss(detail.id), DURATION_MS);
    };
    window.addEventListener(APP_TOAST_EVENT, onToast as EventListener);
    return () => window.removeEventListener(APP_TOAST_EVENT, onToast as EventListener);
  });
</script>

{#if toasts.length > 0}
  <div class="pointer-events-none fixed top-[calc(3.75rem+max(0.75rem,env(safe-area-inset-top)))] right-[max(1rem,env(safe-area-inset-right))] left-[max(1rem,env(safe-area-inset-left))] z-[500] flex flex-col gap-2 sm:left-auto sm:w-[360px] md:top-16">
    {#each toasts as toast (toast.id)}
      <div
        role="status"
        aria-live="polite"
        class="animate-scale-in pointer-events-auto overflow-hidden rounded-none border-2 border-rule-strong bg-popover text-popover-foreground"
      >
        <div class="flex">
          <div class={cn("w-1 shrink-0", toneBackground(toast.level))}></div>
          <div class="min-w-0 flex-1 px-3 py-2.5">
            <div class="flex items-center gap-2.5">
              <div class="shrink-0">
                {#if toast.level === "success"}
                  <CircleCheckBig class="h-4 w-4 text-success" aria-hidden="true" />
                {:else if toast.level === "info"}
                  <Info class="h-4 w-4 text-info" aria-hidden="true" />
                {:else}
                  <CircleAlert class="h-4 w-4 text-destructive" aria-hidden="true" />
                {/if}
              </div>
              <p class="min-w-0 flex-1 break-words font-display text-sm font-medium leading-snug text-foreground">{toast.message}</p>
              <button
                type="button"
                onclick={() => dismiss(toast.id)}
                class="ui-control surface-transition focus-ring-inset -my-1 flex h-8 w-8 shrink-0 items-center justify-center whitespace-nowrap rounded-pill text-muted-foreground hover:bg-surface-subtle hover:text-foreground"
                aria-label="关闭通知"
              >
                <X class="h-3.5 w-3.5" aria-hidden="true" />
              </button>
            </div>
            <div class="mt-2 h-0.5 overflow-hidden bg-border motion-reduce:hidden">
              <div
                class={cn("toast-progress h-full origin-left opacity-80", toneBackground(toast.level))}
                style={`animation-duration: ${DURATION_MS}ms`}
              ></div>
            </div>
          </div>
        </div>
      </div>
    {/each}
  </div>
{/if}
