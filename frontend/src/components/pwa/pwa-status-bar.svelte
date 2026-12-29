<script lang="ts">
  import { RefreshCw, WifiOff, X } from "@lucide/svelte";

  import { Button } from "@/components/ui/button";
  import { usePWA } from "@/lib/pwa";

  const pwa = usePWA();
</script>

{#if !pwa.online}
  <div
    role="status"
    aria-live="polite"
    class="mb-4 flex flex-wrap items-center justify-between gap-3 border border-warning-border border-l-2 border-l-warning bg-warning-soft px-4 py-2.5 text-sm text-foreground"
  >
    <div class="flex min-w-0 items-center gap-2.5">
      <WifiOff class="size-4 shrink-0 text-warning-muted" aria-hidden="true" />
      <p class="font-body leading-snug">
        当前处于离线状态，账目读取与保存需恢复网络连接。
      </p>
    </div>
    <Button
      type="button"
      variant="outline"
      size="sm"
      onclick={() => window.location.reload()}
      class="h-8 shrink-0 bg-sheet px-3 text-xs"
    >
      重试连接
    </Button>
  </div>
{/if}

{#if pwa.updateAvailable && !pwa.updateDismissed}
  <div
    role="status"
    aria-live="polite"
    class="mb-4 flex flex-wrap items-center justify-between gap-3 border border-info-border border-l-2 border-l-info bg-info-soft px-4 py-2.5 text-sm text-foreground"
  >
    <div class="flex min-w-0 items-center gap-2.5">
      <RefreshCw class="size-4 shrink-0 text-info-muted" aria-hidden="true" />
      <p class="font-body leading-snug">
        已下载新版本应用资源，刷新后立即生效。
      </p>
    </div>
    <div class="flex shrink-0 items-center gap-1.5">
      <Button
        type="button"
        variant="outline"
        size="sm"
        disabled={pwa.applyingUpdate}
        onclick={pwa.applyUpdate}
        class="h-8 bg-sheet px-3 text-xs"
      >
        {pwa.applyingUpdate ? "正在更新…" : "立即更新"}
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        onclick={pwa.dismissUpdate}
        aria-label="稍后提醒更新"
        class="h-8 w-8 text-muted-foreground hover:text-foreground"
      >
        <X class="size-4" aria-hidden="true" />
      </Button>
    </div>
  </div>
{/if}
