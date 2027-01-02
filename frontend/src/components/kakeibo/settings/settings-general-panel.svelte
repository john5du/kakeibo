<script lang="ts">
  import {
    CalendarDays,
    Database,
    Globe,
    LogOut,
    Monitor,
    Moon,
    RefreshCw,
    Smartphone,
    Sun,
    Tag
  } from "@lucide/svelte";

  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import { updateSettings } from "@/lib/api";
  import { APP_VERSION } from "@/lib/app-version";
  import { isDevEnvironment } from "@/lib/environment";
  import { usePWA } from "@/lib/pwa";
  import { THEME_LABELS, useTheme, type ThemePreference } from "@/lib/theme";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import { emitToast } from "@/lib/toast";
  import type { Account, AuthVerifyResponse, Category, LedgerSettings } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const THEME_OPTIONS = [
    { value: "system" as ThemePreference, icon: Monitor },
    { value: "light" as ThemePreference, icon: Sun },
    { value: "dark" as ThemePreference, icon: Moon }
  ] as const;

  let {
    settings,
    categories,
    accounts,
    meta,
    authRequired = false,
    onSignOut,
    onBootstrapChanged
  }: {
    settings: LedgerSettings;
    categories: Category[];
    accounts: Account[];
    meta?: AuthVerifyResponse;
    authRequired?: boolean;
    onSignOut?: () => void;
    onBootstrapChanged: () => Promise<void> | void;
  } = $props();

  const pwa = usePWA();
  const theme = useTheme();
  let bookName = $state("");
  let defaultTripCategoryId = $state<string>("none");
  let savingGeneral = $state(false);
  let installingPwa = $state(false);

  const expenseCategories = $derived(
    categories.filter((c) => c.direction === "expense").sort((a, b) => a.sortOrder - b.sortOrder)
  );
  const incomeCategories = $derived(
    categories.filter((c) => c.direction === "income").sort((a, b) => a.sortOrder - b.sortOrder)
  );
  const activeExpenseCategories = $derived(expenseCategories.filter((c) => c.isActive));
  const activeIncomeCount = $derived(incomeCategories.filter((c) => c.isActive).length);
  const activeAccountCount = $derived(accounts.filter((a) => a.isActive).length);

  const initialTripCategoryId = $derived(
    settings.defaultTripCategoryId ? String(settings.defaultTripCategoryId) : "none"
  );

  const generalDirty = $derived(
    bookName.trim() !== settings.bookName || defaultTripCategoryId !== initialTripCategoryId
  );

  const pwaSwStatusLabel = $derived.by(() => {
    switch (pwa.swStatus) {
      case "ready":
        return "已启用";
      case "registering":
        return "注册中";
      case "dev":
        return "开发模式";
      case "insecure":
        return "需 HTTPS";
      case "error":
        return "注册失败";
      default:
        return "不支持";
    }
  });

  const pwaModeDescription = $derived.by(() => {
    if (pwa.standalone) {
      return "";
    }
    if (pwa.canInstall) {
      return "可安装到设备主屏幕或桌面。";
    }
    if (pwa.isIOS) {
      return "在 Safari 点「分享」→「添加到主屏幕」。";
    }
    if (!pwa.secureContext) {
      return "需通过 HTTPS 或 localhost 访问以启用安装。";
    }
    return "可在浏览器地址栏或菜单中安装应用。";
  });

  const databaseTypeLabel = $derived.by(() => {
    const raw = meta?.databaseType?.trim();
    if (!raw || raw.toLowerCase() === "postgres" || raw.toLowerCase() === "postgresql") {
      return "PostgreSQL";
    }
    return raw;
  });

  const timezoneLabel = $derived(meta?.timezone?.trim() || "Asia/Shanghai");
  const appVersionLabel = $derived(`v${meta?.version ?? APP_VERSION}`);

  const selectedDefaultTripCatLabel = $derived.by(() => {
    if (defaultTripCategoryId === "none") return "不设置默认分类";
    const found = expenseCategories.find((c) => String(c.id) === defaultTripCategoryId);
    return found ? `${found.emoji}${found.name}${found.isActive ? "" : "（已停用）"}` : "请选择分类";
  });

  $effect(() => {
    bookName = settings.bookName;
    defaultTripCategoryId = settings.defaultTripCategoryId
      ? String(settings.defaultTripCategoryId)
      : "none";
  });

  function resetGeneral() {
    bookName = settings.bookName;
    defaultTripCategoryId = initialTripCategoryId;
  }

  async function handleInstallPwa() {
    installingPwa = true;
    try {
      const outcome = await pwa.promptInstall();
      if (outcome === "accepted") {
        emitToast({ level: "success", message: "正在将家计簿安装到设备" });
      }
    } finally {
      installingPwa = false;
    }
  }

  async function handleCheckPwaUpdate() {
    const found = await pwa.checkForUpdate();
    if (found) {
      emitToast({ level: "info", message: "发现新版本，可点击「立即更新」" });
    } else {
      emitToast({ level: "success", message: "当前已是最新版本" });
    }
  }

  async function handleSaveGeneral(event: SubmitEvent) {
    event.preventDefault();
    if (!bookName.trim()) {
      emitToast({ level: "error", message: "账本名称不能为空" });
      return;
    }
    savingGeneral = true;
    try {
      await updateSettings({
        bookName: bookName.trim(),
        baseCurrency: settings.baseCurrency || "CNY",
        defaultTripCategoryId: defaultTripCategoryId === "none" ? null : Number(defaultTripCategoryId)
      });
      await onBootstrapChanged();
      emitToast({ level: "success", message: "配置已保存" });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "保存失败"
      });
    } finally {
      savingGeneral = false;
    }
  }
</script>

<div class="space-y-6 sm:space-y-7">
  <!-- Section: Ledger Config -->
  <section class="space-y-2.5">
    <h2 class="font-display text-base font-semibold text-foreground">账本</h2>
    <form onsubmit={handleSaveGeneral} class="almanac-sheet divide-y divide-border">
      <div class="flex flex-col gap-2.5 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:px-5 sm:py-4">
        <label for="setting-book-name" class="min-w-0 font-display text-sm font-medium text-foreground">
          账本名称
        </label>
        <div class="w-full shrink-0 sm:w-60">
          <Input id="setting-book-name" bind:value={bookName} placeholder="我的账本" required />
        </div>
      </div>

      <div class="flex flex-col gap-2.5 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:px-5 sm:py-4">
        <div class="min-w-0 space-y-0.5">
          <span class="block font-display text-sm font-medium text-foreground">旅行结账默认分类</span>
          <p class="font-body text-xs text-muted-foreground">
            结账时默认选中，可临时更改。
          </p>
        </div>
        <div class="w-full shrink-0 sm:w-60">
          <Select value={defaultTripCategoryId} onValueChange={(v) => (defaultTripCategoryId = v)}>
            <SelectTrigger aria-label="选择旅行默认结账分类">
              <span>{selectedDefaultTripCatLabel}</span>
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="none" label="不设置默认分类">不设置默认分类</SelectItem>
              {#each activeExpenseCategories as cat (cat.id)}
                <SelectItem value={String(cat.id)} label={`${cat.emoji}${cat.name}`}>
                  <span class="inline-flex items-center gap-1.5">
                    <span aria-hidden="true">{cat.emoji}</span>
                    <span>{cat.name}</span>
                  </span>
                </SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>
      </div>

      <div class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-3 gap-y-1.5 px-4 py-3.5 sm:grid-cols-[minmax(0,1fr)_auto] sm:gap-x-6 sm:gap-y-0.5 sm:px-5 sm:py-4">
        <span class="min-w-0 font-display text-sm font-medium text-foreground">记账起始</span>
        <div class="flex shrink-0 flex-wrap items-center justify-end gap-2 sm:row-span-2">
          <span class="inline-flex items-center gap-1.5 rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-mono text-xs text-muted-foreground">
            <CalendarDays class="size-3.5 shrink-0" aria-hidden="true" />
            <span class="num">{settings.trackingStartDate || "—"}</span>
          </span>
          <span class="inline-flex items-center rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-mono text-xs text-muted-foreground">
            {settings.baseCurrency || "CNY"}
          </span>
        </div>
        <p class="col-span-2 font-body text-xs text-muted-foreground sm:col-span-1">
          取最早一笔记录的日期。
        </p>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-3 bg-surface-subtle/50 px-4 py-3 sm:px-5">
        <p class="font-body text-xs text-muted-foreground">
          {#if generalDirty}
            <span class="font-medium text-primary-signal">有未保存更改</span>
          {:else}
            分类 <span class="num text-foreground">{activeExpenseCategories.length + activeIncomeCount}</span>/<span class="num">{categories.length}</span> · 账户 <span class="num text-foreground">{activeAccountCount}</span>/<span class="num">{accounts.length}</span>
          {/if}
        </p>
        <div class="flex items-center gap-2">
          {#if generalDirty}
            <Button type="button" variant="ghost" size="sm" disabled={savingGeneral} onclick={resetGeneral}>
              重置
            </Button>
          {/if}
          <Button type="submit" size="sm" disabled={savingGeneral || !generalDirty}>
            {#if savingGeneral}
              <Spinner class="size-3.5" />
            {/if}
            <span>保存</span>
          </Button>
        </div>
      </div>
    </form>
  </section>

  <!-- Section: Appearance -->
  <section class="space-y-2.5">
    <h2 class="font-display text-base font-semibold text-foreground">外观<span class="sm:hidden">主题</span></h2>
    <div class="almanac-sheet max-sm:contents">
      <div class="contents sm:flex sm:items-center sm:justify-between sm:gap-6 sm:px-5 sm:py-4">
        <span class="hidden min-w-0 font-display text-sm font-medium text-foreground sm:block">主题</span>
        <div
          role="group"
          aria-label="选择外观主题"
          {@attach slidingIndicator()}
          class="relative grid w-full shrink-0 grid-cols-3 overflow-hidden rounded-pill border border-input bg-sheet sm:w-72"
        >
          <span
            aria-hidden="true"
            class="almanac-indicator pointer-events-none absolute top-0 left-0 z-0 h-full bg-foreground"
          ></span>
          {#each THEME_OPTIONS as opt, index (opt.value)}
            {const active = $derived(theme.theme === opt.value)}
            <button
              type="button"
              aria-pressed={active}
              onclick={() => theme.setTheme(opt.value)}
              class={cn(
                "surface-transition focus-ring-inset relative z-10 inline-flex min-h-9 items-center justify-center gap-1.5 whitespace-nowrap px-1 font-display text-sm max-sm:min-h-12 sm:px-2 pointer-coarse:min-h-11",
                index > 0 && "border-l border-border",
                active
                  ? "font-semibold text-background"
                  : "font-medium text-muted-foreground hover:bg-surface-hover/60 hover:text-foreground"
              )}
            >
              <opt.icon class="size-3.5 shrink-0" aria-hidden="true" />
              <span>{THEME_LABELS[opt.value]}</span>
            </button>
          {/each}
        </div>
      </div>
    </div>
  </section>

  <!-- Section: PWA -->
  <section class="space-y-2.5">
    <h2 class="font-display text-base font-semibold text-foreground">应用</h2>
    <div class="almanac-sheet divide-y divide-border">
      <div class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-3 gap-y-1.5 px-4 py-3.5 sm:grid-cols-[minmax(0,1fr)_auto] sm:gap-x-6 sm:gap-y-0.5 sm:px-5 sm:py-4">
        <span class="min-w-0 font-display text-sm font-medium text-foreground">运行模式</span>
        <div class={cn("flex shrink-0 flex-wrap items-center justify-end gap-2", pwaModeDescription && "sm:row-span-2")}>
          <Badge variant={pwa.standalone ? "success" : "secondary"} class="px-2.5 py-1">
            {pwa.standalone ? "独立应用" : "浏览器标签页"}
          </Badge>
          {#if pwa.canInstall && !pwa.standalone}
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={installingPwa}
              onclick={handleInstallPwa}
            >
              <Smartphone class="size-3.5 shrink-0" aria-hidden="true" />
              <span>{installingPwa ? "安装中…" : "安装应用"}</span>
            </Button>
          {/if}
        </div>
        {#if pwaModeDescription}
          <p class="col-span-2 font-body text-xs leading-relaxed text-muted-foreground sm:col-span-1">
            {pwaModeDescription}
          </p>
        {/if}
      </div>

      <div class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-3 gap-y-1.5 px-4 py-3.5 sm:grid-cols-[minmax(0,1fr)_auto] sm:gap-x-6 sm:gap-y-0.5 sm:px-5 sm:py-4">
        <span class="min-w-0 font-display text-sm font-medium text-foreground">离线缓存</span>
        <div class="flex shrink-0 flex-wrap items-center justify-end gap-2 sm:row-span-2">
          <Badge variant={pwa.swStatus === "ready" ? "success" : "secondary"} class="px-2.5 py-1">
            {pwaSwStatusLabel}
          </Badge>
          {#if pwa.updateAvailable}
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={pwa.applyingUpdate}
              onclick={pwa.applyUpdate}
            >
              <RefreshCw class="size-3.5 shrink-0" aria-hidden="true" />
              <span>{pwa.applyingUpdate ? "更新中…" : "立即更新"}</span>
            </Button>
          {:else if pwa.swStatus === "ready"}
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={pwa.checkingUpdate}
              onclick={handleCheckPwaUpdate}
            >
              <RefreshCw class={cn("size-3.5 shrink-0", pwa.checkingUpdate && "animate-spin")} aria-hidden="true" />
              <span>{pwa.checkingUpdate ? "检查中…" : "检查更新"}</span>
            </Button>
          {/if}
        </div>
        <p class="col-span-2 font-body text-xs text-muted-foreground sm:col-span-1">
          仅缓存静态资源，账目数据直连服务端。
        </p>
      </div>

      <div class="flex items-center justify-between gap-4 px-4 py-3.5 sm:px-5 sm:py-4">
        <span class="min-w-0 font-display text-sm font-medium text-foreground">网络连接</span>
        <Badge variant={pwa.online ? "success" : "warning"} class="shrink-0 px-2.5 py-1">
          {pwa.online ? "在线" : "离线"}
        </Badge>
      </div>
    </div>
  </section>

  <!-- Section: System -->
  <section class="space-y-2.5">
    <h2 class="font-display text-base font-semibold text-foreground">系统</h2>
    <div class="almanac-sheet divide-y divide-border">
      {#if isDevEnvironment(meta)}
        <div class="flex items-center justify-between gap-4 px-4 py-3.5 sm:px-5 sm:py-4">
          <span class="min-w-0 font-display text-sm font-medium text-foreground">运行环境</span>
          <Badge variant="warning" class="shrink-0 px-2.5 py-1 font-mono text-xs">开发环境</Badge>
        </div>
      {/if}

      <div class="flex items-center justify-between gap-4 px-4 py-3.5 sm:px-5 sm:py-4">
        <span class="min-w-0 font-display text-sm font-medium text-foreground">数据库</span>
        <span class="inline-flex shrink-0 items-center gap-1.5 rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-mono text-xs text-muted-foreground">
          <Database class="size-3.5 shrink-0" aria-hidden="true" />
          <span>{databaseTypeLabel}</span>
        </span>
      </div>

      <div class="flex items-center justify-between gap-4 px-4 py-3.5 sm:px-5 sm:py-4">
        <span class="min-w-0 font-display text-sm font-medium text-foreground">时区</span>
        <span class="inline-flex shrink-0 items-center gap-1.5 rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-mono text-xs text-muted-foreground">
          <Globe class="size-3.5 shrink-0" aria-hidden="true" />
          <span>{timezoneLabel}</span>
        </span>
      </div>

      <div class="flex items-center justify-between gap-4 px-4 py-3.5 sm:px-5 sm:py-4">
        <span class="min-w-0 font-display text-sm font-medium text-foreground">Kakeibo</span>
        <span class="inline-flex shrink-0 items-center gap-1.5 rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-mono text-xs text-muted-foreground">
          <Tag class="size-3.5 shrink-0" aria-hidden="true" />
          <span class="num">{appVersionLabel}</span>
        </span>
      </div>

      {#if authRequired && onSignOut}
        <div class="flex items-center justify-between gap-4 px-4 py-3.5 sm:px-5 sm:py-4">
          <span class="min-w-0 font-display text-sm font-medium text-foreground">会话</span>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onclick={onSignOut}
            class="shrink-0 border-destructive-border text-destructive-muted hover:bg-destructive-soft hover:text-destructive-muted"
          >
            <LogOut class="size-3.5 shrink-0" aria-hidden="true" />
            <span>退出登录</span>
          </Button>
        </div>
      {/if}
    </div>
  </section>
</div>
