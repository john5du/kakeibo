<script lang="ts">
  import {
    CalendarDays,
    CalendarRange,
    Compass,
    Database,
    LogOut,
    Monitor,
    Moon,
    ReceiptText,
    Settings,
    Sun
  } from "@lucide/svelte";

  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import Spinner from "@/components/ui/spinner.svelte";
  import ErrorPanel from "@/components/error-panel.svelte";
  import { fetchBootstrapData } from "@/lib/api";
  import { APP_VERSION } from "@/lib/app-version";
  import { calculateTrackedDays, formatCNY } from "@/lib/format";
  import { useTheme, type ThemePreference } from "@/lib/theme";
  import type { AuthVerifyResponse, BootstrapData, NavSection } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const THEME_CYCLE: ThemePreference[] = ["system", "light", "dark"];

  interface NavItem {
    id: NavSection;
    label: string;
    description: string;
  }

  const NAV_ITEMS: NavItem[] = [
    { id: "yearly", label: "年度", description: "年度收支 KPI、分类占比双环形图与 1–12 月趋势折线图" },
    { id: "monthly", label: "月度", description: "月度翻页看板、当月收支分类汇总表与柱状对比" },
    { id: "transactions", label: "流水", description: "按月分组主账明细、多维筛选、备注联想与记一笔" },
    { id: "trips", label: "旅行", description: "专项旅行子账本、外币合计、同行分摊试算与一键结账入主账" },
    { id: "settings", label: "设置", description: "分类/账户维护、账本配置、快捷指令只写 Token 与数据导出" }
  ];

  let {
    authRequired,
    meta,
    onSignOut
  }: {
    authRequired: boolean;
    meta: AuthVerifyResponse;
    onSignOut: () => void;
  } = $props();

  const theme = useTheme();
  let activeSection = $state<NavSection>("yearly");
  let loading = $state(true);
  let loadError = $state<string | null>(null);
  let bootstrap = $state<BootstrapData | null>(null);

  const currentThemeLabel = $derived(
    theme.theme === "light" ? "浅色" : theme.theme === "dark" ? "深色" : "跟随系统"
  );
  const nextTheme = $derived(
    THEME_CYCLE[(THEME_CYCLE.indexOf(theme.theme) + 1) % THEME_CYCLE.length]
  );

  const expenseCategories = $derived(
    (bootstrap?.categories ?? []).filter((item) => item.direction === "expense")
  );
  const incomeCategories = $derived(
    (bootstrap?.categories ?? []).filter((item) => item.direction === "income")
  );
  const trackedDays = $derived(
    bootstrap ? calculateTrackedDays(bootstrap.settings.trackingStartDate) : 0
  );
  const defaultTripCategory = $derived(
    bootstrap?.categories.find((item) => item.id === bootstrap?.settings.defaultTripCategoryId) ?? null
  );
  const activeNav = $derived(
    NAV_ITEMS.find((item) => item.id === activeSection) ?? NAV_ITEMS[0]
  );

  async function loadBootstrap() {
    loading = true;
    loadError = null;
    try {
      bootstrap = await fetchBootstrapData(meta);
    } catch (error) {
      loadError = error instanceof Error ? error.message : "加载基础配置失败";
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    void loadBootstrap();
  });
</script>

<div class="flex min-h-dvh flex-col bg-background text-foreground">
  <!-- Desktop fused top bar + mobile compact header -->
  <header class="sticky top-0 z-[200] border-b border-border bg-card/95 backdrop-blur-sm">
    <div class="mx-auto flex h-14 max-w-[1280px] items-center gap-4 px-4 sm:px-6">
      <div class="flex min-w-0 items-center gap-2.5">
        <img
          src="/icon.svg"
          alt=""
          width={28}
          height={28}
          class="size-7 shrink-0 rounded-lg border border-border"
        />
        <div class="flex min-w-0 items-baseline gap-2">
          <span class="truncate font-display text-base font-semibold tracking-tight text-foreground">
            {bootstrap?.settings.bookName ?? "我的账本"}
          </span>
          <span class="hidden font-mono text-xs text-muted-foreground sm:inline">
            {`v${meta.version ?? APP_VERSION}`}
          </span>
        </div>
      </div>

      <!-- Desktop primary navigation -->
      <nav aria-label="主导航" class="mx-auto hidden items-center gap-1 md:flex">
        {#each NAV_ITEMS as item (item.id)}
          <button
            type="button"
            onclick={() => (activeSection = item.id)}
            aria-current={activeSection === item.id ? "page" : undefined}
            class={cn(
              "ui-control surface-transition focus-ring flex h-9 items-center gap-1.5 rounded-full px-4 text-sm font-medium",
              activeSection === item.id
                ? "bg-primary text-primary-foreground"
                : "text-muted-foreground hover:bg-surface-subtle hover:text-foreground"
            )}
          >
            {#if item.id === "yearly"}
              <CalendarRange class="size-4" aria-hidden="true" />
            {:else if item.id === "monthly"}
              <CalendarDays class="size-4" aria-hidden="true" />
            {:else if item.id === "transactions"}
              <ReceiptText class="size-4" aria-hidden="true" />
            {:else if item.id === "trips"}
              <Compass class="size-4" aria-hidden="true" />
            {:else}
              <Settings class="size-4" aria-hidden="true" />
            {/if}
            <span>{item.label}</span>
          </button>
        {/each}
      </nav>

      <div class="ml-auto flex items-center gap-1.5 md:ml-0">
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          onclick={() => theme.setTheme(nextTheme)}
          aria-label={`切换主题：当前${currentThemeLabel}`}
          title={`当前主题：${currentThemeLabel}`}
          class="text-muted-foreground hover:text-foreground"
        >
          {#if theme.theme === "light"}
            <Sun class="size-4" aria-hidden="true" />
          {:else if theme.theme === "dark"}
            <Moon class="size-4" aria-hidden="true" />
          {:else}
            <Monitor class="size-4" aria-hidden="true" />
          {/if}
        </Button>

        {#if authRequired}
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            onclick={onSignOut}
            aria-label="退出登录"
            title="退出登录"
            class="text-muted-foreground hover:text-foreground"
          >
            <LogOut class="size-4" aria-hidden="true" />
          </Button>
        {/if}
      </div>
    </div>
  </header>

  <!-- Main workspace -->
  <div class="mx-auto w-full max-w-[1280px] flex-1 px-4 pt-6 pb-24 sm:px-6 md:pb-10">
    {#if loading}
      <div role="status" class="flex min-h-[40vh] items-center justify-center gap-2 text-sm text-muted-foreground">
        <Spinner class="size-4" />
        <span>正在读取账本基础配置…</span>
      </div>
    {:else if loadError}
      <ErrorPanel error={loadError} title="加载基础数据失败" reset={loadBootstrap} />
    {:else if bootstrap}
      <section class="space-y-6">
        <div class="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
          <div class="space-y-1">
            <div class="flex flex-wrap items-center gap-2">
              <h1 class="font-display text-2xl font-semibold text-foreground">{activeNav.label}</h1>
              <Badge variant="success">阶段一已就绪</Badge>
              <Badge variant="secondary" class="font-mono">
                {meta.timezone ?? "Asia/Shanghai"}
              </Badge>
            </div>
            <p class="text-sm text-muted-foreground">{activeNav.description}</p>
          </div>

          <div class="flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
            <span class="inline-flex items-center gap-1.5">
              <Database class="size-3.5" aria-hidden="true" />
              PostgreSQL 19 已连接
            </span>
            <span class="num font-mono">
              起始日 {bootstrap.settings.trackingStartDate} · 已记账 {trackedDays} 天
            </span>
          </div>
        </div>

        <!-- KPI Preview Strip -->
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div class="surface-panel p-4">
            <div class="text-xs text-muted-foreground">年度收入（占位）</div>
            <div class="num mt-1 font-mono text-2xl font-semibold text-success-muted">
              {formatCNY("0")}
            </div>
          </div>
          <div class="surface-panel p-4">
            <div class="text-xs text-muted-foreground">年度支出（占位）</div>
            <div class="num mt-1 font-mono text-2xl font-semibold text-destructive-muted">
              {formatCNY("0")}
            </div>
          </div>
          <div class="surface-panel p-4">
            <div class="text-xs text-muted-foreground">年度结余（占位）</div>
            <div class="num mt-1 font-mono text-2xl font-semibold text-foreground">
              {formatCNY("0")}
            </div>
          </div>
        </div>

        <!-- Live Seeded Database Verification Cards -->
        <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <div class="surface-panel p-5">
            <div class="mb-3 flex items-center justify-between">
              <h2 class="text-sm font-semibold text-foreground">预置支出分类</h2>
              <Badge variant="secondary" class="num font-mono">{expenseCategories.length} 类</Badge>
            </div>
            <div class="flex flex-wrap gap-2">
              {#each expenseCategories as cat (cat.id)}
                <span class="inline-flex items-center gap-1.5 rounded-full border border-border bg-surface-subtle px-3 py-1 text-xs text-foreground">
                  <span aria-hidden="true">{cat.emoji}</span>
                  <span>{cat.name}</span>
                </span>
              {/each}
            </div>
            {#if defaultTripCategory}
              <p class="mt-3 text-xs text-muted-foreground">
                默认旅行结账归类：{defaultTripCategory.emoji}{defaultTripCategory.name}
              </p>
            {/if}
          </div>

          <div class="surface-panel flex flex-col justify-between gap-4 p-5">
            <div>
              <div class="mb-3 flex items-center justify-between">
                <h2 class="text-sm font-semibold text-foreground">预置收入分类</h2>
                <Badge variant="secondary" class="num font-mono">{incomeCategories.length} 类</Badge>
              </div>
              <div class="flex flex-wrap gap-2">
                {#each incomeCategories as cat (cat.id)}
                  <span class="inline-flex items-center gap-1.5 rounded-full border border-border bg-surface-subtle px-3 py-1 text-xs text-foreground">
                    <span aria-hidden="true">{cat.emoji}</span>
                    <span>{cat.name}</span>
                  </span>
                {/each}
              </div>
            </div>

            <div class="border-t border-border pt-4">
              <div class="mb-2.5 flex items-center justify-between">
                <h2 class="text-sm font-semibold text-foreground">预置账户</h2>
                <Badge variant="secondary" class="num font-mono">{bootstrap.accounts.length} 个</Badge>
              </div>
              <div class="flex flex-wrap gap-2">
                {#each bootstrap.accounts as acc (acc.id)}
                  <span class="inline-flex items-center gap-1.5 rounded-full border border-border bg-background px-3 py-1 text-xs text-foreground">
                    <span>{acc.name}</span>
                    <span class="font-mono text-muted-foreground">{acc.defaultCurrency}</span>
                  </span>
                {/each}
              </div>
            </div>
          </div>
        </div>
      </section>
    {/if}
  </div>

  <!-- Mobile bottom tab bar -->
  <nav
    aria-label="移动端主导航"
    class="fixed right-0 bottom-0 left-0 z-[200] border-t border-border bg-card/95 pb-[env(safe-area-inset-bottom)] backdrop-blur-sm md:hidden"
  >
    <div class="grid grid-cols-5">
      {#each NAV_ITEMS as item (item.id)}
        <button
          type="button"
          onclick={() => (activeSection = item.id)}
          aria-current={activeSection === item.id ? "page" : undefined}
          class={cn(
            "surface-transition focus-ring-inset flex min-h-12 flex-col items-center justify-center gap-0.5 py-1.5 text-[11px] font-medium",
            activeSection === item.id
              ? "text-foreground"
              : "text-muted-foreground"
          )}
        >
          {#if item.id === "yearly"}
            <CalendarRange class="size-4" aria-hidden="true" />
          {:else if item.id === "monthly"}
            <CalendarDays class="size-4" aria-hidden="true" />
          {:else if item.id === "transactions"}
            <ReceiptText class="size-4" aria-hidden="true" />
          {:else if item.id === "trips"}
            <Compass class="size-4" aria-hidden="true" />
          {:else}
            <Settings class="size-4" aria-hidden="true" />
          {/if}
          <span>{item.label}</span>
        </button>
      {/each}
    </div>
  </nav>
</div>
