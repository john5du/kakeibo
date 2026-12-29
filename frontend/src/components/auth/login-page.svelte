<script lang="ts">
  import { CircleAlert, Eye, EyeOff, KeyRound, Monitor, Moon, Sun } from "@lucide/svelte";
  import { untrack } from "svelte";

  import { APP_VERSION } from "@/lib/app-version";
  import { useTheme, type ThemePreference } from "@/lib/theme";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import Spinner from "@/components/ui/spinner.svelte";

  const THEME_CYCLE: ThemePreference[] = ["system", "light", "dark"];

  let {
    onSubmitToken,
    initialError = ""
  }: {
    onSubmitToken: (token: string) => Promise<void>;
    initialError?: string;
  } = $props();

  const theme = useTheme();

  let token = $state("");
  let showToken = $state(false);
  let submitting = $state(false);
  let error = $state(untrack(() => initialError));

  const currentThemeLabel = $derived(
    theme.theme === "light" ? "浅色" : theme.theme === "dark" ? "深色" : "跟随系统"
  );
  const nextTheme = $derived(
    THEME_CYCLE[(THEME_CYCLE.indexOf(theme.theme) + 1) % THEME_CYCLE.length]
  );

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    const value = token.trim();
    if (!value) {
      error = "请输入管理密钥（ADMIN_TOKEN）";
      return;
    }
    submitting = true;
    error = "";
    try {
      await onSubmitToken(value);
    } catch (submitError) {
      error = submitError instanceof Error ? submitError.message : "密钥校验失败，请检查后重试";
    } finally {
      submitting = false;
    }
  }
</script>

<div class="flex min-h-dvh flex-col overflow-y-auto bg-background text-foreground">
  <header class="border-b-2 border-rule-strong bg-sheet pt-[env(safe-area-inset-top)]">
    <div class="mx-auto flex h-14 w-full max-w-[1320px] items-center justify-between page-gutter">
      <div class="flex items-center gap-2.5">
        <img
          src="/icon.svg"
          alt=""
          width={24}
          height={24}
          class="size-6 shrink-0"
        />
        <span class="font-display text-sm font-semibold text-foreground">家计簿</span>
      </div>

      <Button
        type="button"
        variant="ghost"
        size="sm"
        class="h-9 gap-1.5 px-2.5 text-sm text-muted-foreground hover:text-foreground"
        onclick={() => theme.setTheme(nextTheme)}
        aria-label={`切换主题：当前${currentThemeLabel}`}
        title={`当前主题：${currentThemeLabel}`}
      >
        {#if theme.theme === "light"}
          <Sun class="h-4 w-4" aria-hidden="true" />
        {:else if theme.theme === "dark"}
          <Moon class="h-4 w-4" aria-hidden="true" />
        {:else}
          <Monitor class="h-4 w-4" aria-hidden="true" />
        {/if}
        <span class="hidden sm:inline">{currentThemeLabel}</span>
      </Button>
    </div>
  </header>

  <div class="flex flex-1 items-center justify-center page-gutter py-6 sm:py-10">
    <div class="grid w-full max-w-md grid-cols-1 items-start gap-6 md:max-w-4xl md:grid-cols-[minmax(0,1fr)_minmax(0,25rem)] md:items-center md:gap-14">
      <!-- Almanac Folio Title Column -->
      <div class="space-y-4">
        <div class="border-t-2 border-rule-strong pt-4">
          <h1 class="min-w-0 break-words font-display text-3xl font-semibold text-foreground md:text-4xl">
            家计簿
          </h1>
          <p class="mt-2 font-body text-base text-muted-foreground">
            记录日常收支，按月和年度回顾账目。旅行消费可单独记账，结账后计入主账。
          </p>
        </div>

        <dl class="grid grid-cols-2 gap-x-6 gap-y-2 border-t border-border pt-3 text-sm">
          <div>
            <dt class="font-body font-medium text-muted-foreground">部署方式</dt>
            <dd class="mt-0.5 font-body text-foreground">自托管</dd>
          </div>
          <div>
            <dt class="font-body font-medium text-muted-foreground">当前版本</dt>
            <dd class="num mt-0.5 font-mono text-foreground">{`v${APP_VERSION}`}</dd>
          </div>
        </dl>
      </div>

      <!-- Almanac Printed Sheet Sign-in Form -->
      <form class="almanac-sheet w-full p-5 sm:p-7" onsubmit={handleSubmit}>
        <div class="almanac-rule-firm pb-3">
          <h2 class="font-display text-base font-semibold text-foreground">登录账本</h2>
          <p class="mt-1 font-body text-sm text-muted-foreground">
            使用服务端配置的管理密钥（ADMIN_TOKEN）。
          </p>
        </div>

        <div class="mt-5 space-y-2">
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
              aria-invalid={Boolean(error)}
              aria-describedby={error ? "login-error" : undefined}
              placeholder="输入管理密钥"
              class="h-10 bg-sheet pl-9 pr-11 font-mono text-sm placeholder:font-body"
              oninput={() => {
                if (error) {
                  error = "";
                }
              }}
            />
            <button
              type="button"
              disabled={submitting}
              aria-label={showToken ? "隐藏密钥" : "显示密钥"}
              title={showToken ? "隐藏密钥" : "显示密钥"}
              onclick={() => (showToken = !showToken)}
              class="surface-transition focus-ring-inset absolute top-1/2 right-1 flex h-8 w-8 -translate-y-1/2 items-center justify-center whitespace-nowrap rounded-pill text-muted-foreground hover:bg-surface-subtle hover:text-foreground disabled:cursor-not-allowed disabled:opacity-55"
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
                class="surface-status-destructive animate-fade-in-fast mt-1 flex items-start gap-2 border px-3 py-2 font-body text-sm leading-relaxed"
              >
                <CircleAlert class="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{error}</span>
              </div>
            {/if}
          </div>
        </div>

        <Button type="submit" disabled={submitting} class="mt-5 h-10 w-full">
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
