<script lang="ts">
  import { CircleAlert, Eye, EyeOff, KeyRound } from "@lucide/svelte";
  import { untrack } from "svelte";

  import { APP_VERSION } from "@/lib/app-version";
  import {
    formatBaseDocumentTitle,
    isDevEnvironment,
    syncDocumentDevOffset,
    syncDocumentFavicon
  } from "@/lib/environment";
  import { cn } from "@/lib/utils";
  import DevBanner from "@/components/dev-banner.svelte";
  import ThemeToggle from "@/components/theme-toggle.svelte";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import Spinner from "@/components/ui/spinner.svelte";

  let {
    onSubmitToken,
    initialError = ""
  }: {
    onSubmitToken: (token: string) => Promise<boolean>;
    initialError?: string;
  } = $props();

  const isDev = isDevEnvironment();

  let token = $state("");
  let showToken = $state(false);
  let submitting = $state(false);
  let error = $state(untrack(() => initialError));
  let invalidToken = $state(untrack(() => Boolean(initialError)));

  $effect(() => {
    document.title = formatBaseDocumentTitle(isDev);
    syncDocumentFavicon(isDev);
    syncDocumentDevOffset(isDev);
  });

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    const value = token.trim();
    if (!value) {
      invalidToken = true;
      error = "请输入管理密钥（ADMIN_TOKEN）";
      return;
    }
    submitting = true;
    error = "";
    invalidToken = false;
    try {
      if (!(await onSubmitToken(value))) {
        invalidToken = true;
        error = "管理密钥无效，请核对后端 ADMIN_TOKEN 配置";
      }
    } catch (submitError) {
      error = submitError instanceof Error ? submitError.message : "密钥校验失败，请检查后重试";
    } finally {
      submitting = false;
    }
  }
</script>

<div class="flex min-h-dvh flex-col overflow-y-auto bg-background text-foreground">
  <header
    class={cn(
      "bg-background md:border-b-2 md:border-rule-strong md:bg-sheet",
      isDev ? "border-t-[3px] border-t-warning" : "pt-[env(safe-area-inset-top)]"
    )}
  >
    {#if isDev}
      <DevBanner />
    {/if}
    <div class="mx-auto flex h-14 w-full max-w-[1320px] items-center justify-between page-gutter">
      <div class="hidden items-center gap-2.5 md:flex short-screen:flex">
        <img
          src="/icon.svg"
          alt=""
          width={26}
          height={26}
          class="size-6 shrink-0 sm:size-[26px]"
        />
        <span class="font-display text-base font-semibold tracking-tight text-foreground">家计簿</span>
        {#if isDev}
          <span
            title="当前为开发环境"
            class="inline-flex shrink-0 items-center rounded-pill border border-warning-border bg-warning-soft px-1.5 py-0.5 font-mono text-[11px] font-medium leading-none tracking-wider text-warning-muted"
          >
            DEV
          </span>
        {/if}
      </div>

      <div class="ml-auto"><ThemeToggle showLabel /></div>
    </div>
  </header>

  <div class="flex flex-1 items-center justify-center page-gutter pt-4 pb-[max(2rem,env(safe-area-inset-bottom))] sm:py-10 short-screen:py-2">
    <div class="grid w-full max-w-md grid-cols-1 items-start gap-4 short-screen:gap-2 md:max-w-4xl md:gap-6 md:grid-cols-[minmax(0,1fr)_minmax(0,25rem)] md:items-center lg:gap-14">
      <!-- Almanac Folio Title Column -->
      <div class="contents md:block md:space-y-4">
        <div class="border-rule-strong max-md:text-center max-md:short-screen:sr-only md:border-t-2 md:pt-4">
          <img src="/icon.svg" alt="" width={60} height={60} class="mx-auto mb-3 md:hidden" />
          <h1 class="min-w-0 break-words font-display text-2xl font-semibold text-foreground md:text-4xl">
            家计簿
          </h1>
          <p class="mt-2 font-body text-sm leading-relaxed text-muted-foreground md:text-base">
            记录日常收支，按月和年度回顾账目。<br class="md:hidden" />旅行消费可单独记账，结账后计入主账。
          </p>
        </div>

        <dl class="order-last flex flex-wrap justify-between gap-x-3 gap-y-2 text-xs md:grid md:grid-cols-2 md:gap-x-6 md:border-t md:border-border md:pt-3 md:text-sm">
          <div class="flex items-baseline gap-2 md:block">
            <dt class="font-body font-medium text-muted-foreground">部署方式</dt>
            <dd class="mt-0.5 font-body text-foreground">
              {#if isDev}
                <span class="text-warning-muted">本地开发 (DEV)</span>
              {:else}
                自托管
              {/if}
            </dd>
          </div>
          <div class="flex items-baseline gap-2 md:block">
            <dt class="font-body font-medium text-muted-foreground">当前版本</dt>
            <dd class="num mt-0.5 font-mono text-foreground">{`v${APP_VERSION}`}</dd>
          </div>
        </dl>
      </div>

      <!-- Almanac Printed Sheet Sign-in Form -->
      <form class="almanac-sheet w-full p-4 sm:p-7 short-screen:p-4" onsubmit={handleSubmit}>
        <div class="almanac-rule-firm pb-3">
          <h2 class="font-display text-base font-semibold text-foreground">登录账本</h2>
          <p class="mt-1 font-body text-sm text-muted-foreground">
            请输入服务端配置的 <span class="num">ADMIN_TOKEN</span>。
          </p>
        </div>

        <div class="mt-4 space-y-2 sm:mt-5">
          <label for="admin-token" class="block font-body text-sm font-medium text-foreground">
            管理密钥
          </label>

          <div class="relative">
            <KeyRound
              class="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground"
              aria-hidden="true"
            />
            <Input
              id="admin-token"
              type={showToken ? "text" : "password"}
              autocomplete="current-password"
              bind:value={token}
              disabled={submitting}
              aria-label="管理密钥"
              aria-invalid={invalidToken}
              aria-describedby={error ? "login-error" : undefined}
              placeholder="输入管理密钥"
              class="h-10 bg-sheet pl-9 pr-12 font-mono text-sm placeholder:font-body"
              oninput={() => {
                error = "";
                invalidToken = false;
              }}
            />
            <button
              type="button"
              disabled={submitting}
              aria-label={showToken ? "隐藏密钥" : "显示密钥"}
              title={showToken ? "隐藏密钥" : "显示密钥"}
              onclick={() => (showToken = !showToken)}
              class="surface-transition focus-ring-inset absolute top-1/2 right-1 pointer-coarse:right-0 flex h-8 w-8 -translate-y-1/2 items-center justify-center whitespace-nowrap rounded-pill text-muted-foreground hover:bg-surface-subtle hover:text-foreground disabled:cursor-not-allowed disabled:opacity-55"
            >
              {#if showToken}
                <EyeOff class="h-4 w-4" aria-hidden="true" />
              {:else}
                <Eye class="h-4 w-4" aria-hidden="true" />
              {/if}
            </button>
          </div>

          <div class="empty:hidden">
            {#if error}
              <div
                id="login-error"
                role="alert"
                class="surface-status-destructive animate-fade-in-fast mt-1 flex items-start gap-2 rounded-card border px-3 py-2 font-body text-sm leading-relaxed"
              >
                <CircleAlert class="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{error}</span>
              </div>
            {/if}
          </div>
        </div>

        <Button type="submit" disabled={submitting} class="mt-4 h-10 w-full sm:mt-5">
          {#if submitting}
            <Spinner class="h-4 w-4" />
            <span>验证中…</span>
          {:else}
            <span>进入账本</span>
          {/if}
        </Button>
      </form>
    </div>
  </div>
</div>
