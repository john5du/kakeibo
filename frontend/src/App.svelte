<script lang="ts">
  import ToastViewport from "@/components/ui/toast-viewport.svelte";
  import AuthGate from "@/components/auth/auth-gate.svelte";
  import ErrorPanel from "@/components/error-panel.svelte";
  import { isDevEnvironment, syncDocumentDevOffset, syncDocumentFavicon } from "@/lib/environment";
  import { usePWA } from "@/lib/pwa";

  // Initialise PWA lifecycle store (Service Worker, install prompt, online status).
  usePWA();

  $effect(() => {
    const isDev = isDevEnvironment();
    syncDocumentFavicon(isDev);
    syncDocumentDevOffset(isDev);
  });
</script>

<div class="flex min-h-dvh flex-col">
  <ToastViewport />
  <main class="min-h-0 flex-1">
    <svelte:boundary>
      <AuthGate>
        {#snippet children({ authRequired, meta, onSignOut })}
          {#await import("@/components/kakeibo/app-shell.svelte")}
            <div role="status" aria-label="正在加载账本" class="almanac-skeleton mx-auto mt-6 h-40 max-w-[1320px]"></div>
          {:then { default: AppShell }}
            <AppShell {authRequired} {meta} {onSignOut} />
          {:catch error}
            <ErrorPanel {error} title="加载账本失败" reset={() => window.location.reload()} />
          {/await}
        {/snippet}
      </AuthGate>
      {#snippet failed(error, reset)}
        <ErrorPanel {error} {reset} />
      {/snippet}
    </svelte:boundary>
  </main>
</div>
