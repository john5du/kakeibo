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

<div class="flex h-full flex-col overflow-y-auto bg-background text-foreground">
  <header class="flex w-full items-center justify-end gap-1.5 px-4 pt-[max(1rem,env(safe-area-inset-top))] sm:px-6 sm:pt-5">
    <Button
      type="button"
      variant="ghost"
      size="sm"
      class="h-8 gap-1.5 px-3 text-xs text-muted-foreground hover:bg-surface-subtle hover:text-foreground"
      onclick={() => theme.setTheme(nextTheme)}
      aria-label={`切换主题：当前${currentThemeLabel}`}
      title={`当前主题：${currentThemeLabel}`}
    >
      {#if theme.theme === "light"}
        <Sun class="h-3.5 w-3.5" aria-hidden="true" />
      {:else if theme.theme === "dark"}
        <Moon class="h-3.5 w-3.5" aria-hidden="true" />
      {:else}
        <Monitor class="h-3.5 w-3.5" aria-hidden="true" />
      {/if}
      <span class="hidden sm:inline">{currentThemeLabel}</span>
    </Button>
  </header>

  <div class="flex flex-1 items-center justify-center px-4 py-6 sm:px-6 sm:py-10">
    <div class="grid w-full max-w-sm grid-cols-1 items-center gap-6 md:max-w-3xl md:grid-cols-[minmax(0,1fr)_minmax(0,24rem)] md:gap-12">
      <div class="flex items-center gap-3 md:flex-col md:items-start md:gap-4">
        <img
          src="/icon.svg"
          alt=""
          width={48}
          height={48}
          class="size-10 shrink-0 rounded-xl border border-border bg-card md:size-12"
        />

        <div class="min-w-0 space-y-2">
          <h1 class="min-w-0 break-words font-display text-2xl font-semibold text-foreground md:text-4xl">
            家计簿
          </h1>
          <p class="hidden text-sm text-muted-foreground md:block">
            Kakeibo · 个人自用账本
          </p>
          <div class="hidden h-px w-14 bg-border md:block" aria-hidden="true"></div>
        </div>

        <footer class="ml-auto md:ml-0 md:pt-1">
          <span class="font-mono text-xs text-muted-foreground">{`v${APP_VERSION}`}</span>
        </footer>
      </div>

      <form class="surface-panel w-full p-6 sm:p-7" onsubmit={handleSubmit}>
        <div class="space-y-2">
          <label for="admin-token" class="block text-sm font-medium text-foreground">
            管理密钥
          </label>

          <div class="relative">
            <KeyRound
              class="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-muted-foreground"
              aria-hidden="true"
            />
            <Input
              id="admin-token"
              type={showToken ? "text" : "password"}
              autocomplete="current-password"
              value={token}
              disabled={submitting}
              aria-label="管理密钥"
              aria-invalid={Boolean(error)}
              aria-describedby={error ? "login-error" : undefined}
              placeholder="输入后端配置的 ADMIN_TOKEN"
              class="h-10 bg-background pl-10 pr-12 font-mono text-sm placeholder:font-sans lg:h-11"
              oninput={(event) => {
                token = event.currentTarget.value;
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
              class="surface-transition focus-ring-inset absolute top-1/2 right-1.5 flex h-8 w-8 -translate-y-1/2 items-center justify-center whitespace-nowrap rounded-full text-muted-foreground hover:bg-surface-subtle hover:text-foreground disabled:cursor-not-allowed disabled:opacity-55"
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
                class="surface-status-destructive animate-fade-in-fast mt-1 flex items-start gap-2 rounded-lg border px-3 py-2 text-xs leading-relaxed"
              >
                <CircleAlert class="mt-0.5 h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                <span>{error}</span>
              </div>
            {/if}
          </div>
        </div>

        <Button type="submit" disabled={submitting} class="mt-5 h-10 w-full lg:h-11">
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
