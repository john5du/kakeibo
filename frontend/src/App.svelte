<script lang="ts">
  import ToastViewport from "@/components/ui/toast-viewport.svelte";
  import AuthGate from "@/components/auth/auth-gate.svelte";
  import ErrorPanel from "@/components/error-panel.svelte";
  import AppShell from "@/components/kakeibo/app-shell.svelte";
  import { useTheme } from "@/lib/theme";

  // Initialise theme store (hydrates persisted preference and OS listener).
  useTheme();
</script>

<div class="flex min-h-dvh flex-col">
  <ToastViewport />
  <main class="min-h-0 flex-1">
    <svelte:boundary>
      <AuthGate>
        {#snippet children({ authRequired, meta, onSignOut })}
          <AppShell {authRequired} {meta} {onSignOut} />
        {/snippet}
      </AuthGate>
      {#snippet failed(error, reset)}
        <ErrorPanel {error} {reset} />
      {/snippet}
    </svelte:boundary>
  </main>
</div>
