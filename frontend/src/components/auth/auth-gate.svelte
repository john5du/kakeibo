<script lang="ts">
  import type { Snippet } from "svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import LoginPage from "@/components/auth/login-page.svelte";
  import Spinner from "@/components/ui/spinner.svelte";
  import { clearAdminToken, getAdminToken, setAdminToken } from "@/lib/admin-token";
  import { probeAPIAuth, setUnauthorizedHandler, validateAdminToken } from "@/lib/api";
  import { clearViewCache } from "@/lib/view-cache";
  import type { AuthVerifyResponse } from "@/lib/types";

  type GateState =
    | { status: "loading" }
    | { status: "error"; message: string }
    | { status: "login"; error?: string }
    | { status: "ready"; authRequired: boolean; meta: AuthVerifyResponse };

  let {
    children
  }: {
    children?: Snippet<[{ authRequired: boolean; meta: AuthVerifyResponse; onSignOut: () => void }]>;
  } = $props();

  let state = $state<GateState>({ status: "loading" });
  let bootstrapSeq = 0;

  async function bootstrap() {
    const seq = ++bootstrapSeq;
    state = { status: "loading" };

    const stored = getAdminToken();
    if (stored) {
      // The probe below distinguishes an unavailable service from a login prompt.
      const meta = await validateAdminToken(stored).catch(() => null);
      if (seq !== bootstrapSeq) return;
      if (meta) {
        state = { status: "ready", authRequired: meta.authRequired, meta };
        return;
      }
    }

    const result = await probeAPIAuth();
    if (seq !== bootstrapSeq) return;

    if (result.mode === "error") {
      state = { status: "error", message: result.message };
      return;
    }
    if (result.mode === "open") {
      state = { status: "ready", authRequired: false, meta: result.meta };
      return;
    }

    if (stored) {
      clearAdminToken();
      clearViewCache();
      state = { status: "login", error: "已保存的管理密钥无效或已更改，请重新登录" };
      return;
    }
    state = { status: "login" };
  }

  $effect(() => {
    setUnauthorizedHandler(() => {
      clearAdminToken();
      clearViewCache();
      state = { status: "login", error: "登录凭证已失效或管理密钥已更改，请重新登录" };
    });
    return () => setUnauthorizedHandler(null);
  });

  $effect(() => {
    void bootstrap();
  });

  async function handleSubmitToken(token: string) {
    const meta = await validateAdminToken(token);
    if (!meta) {
      clearAdminToken();
      return false;
    }
    setAdminToken(token);
    state = { status: "ready", authRequired: true, meta };
    return true;
  }

  function handleSignOut() {
    clearAdminToken();
    clearViewCache();
    state = { status: "login" };
  }
</script>

{#if state.status === "loading"}
  <div role="status" class="flex min-h-dvh items-center justify-center gap-2 p-6 text-sm text-muted-foreground">
    <Spinner class="h-4 w-4" />
    <span>正在连接家计簿服务…</span>
  </div>
{:else if state.status === "error"}
  <div class="grid min-h-dvh place-items-center p-4">
    <ErrorPanel error={state.message} title="无法连接后端服务" reset={bootstrap} />
  </div>
{:else if state.status === "login"}
  <LoginPage onSubmitToken={handleSubmitToken} initialError={state.error ?? ""} />
{:else}
  {@render children?.({ authRequired: state.authRequired, meta: state.meta, onSignOut: handleSignOut })}
{/if}
