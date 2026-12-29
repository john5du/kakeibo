<script lang="ts">
  import {
    CalendarDays,
    CalendarRange,
    Compass,
    LogOut,
    Monitor,
    Moon,
    Plus,
    ReceiptText,
    Settings,
    Sun
  } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import TransactionDialog from "@/components/kakeibo/dialogs/transaction-dialog.svelte";
  import MonthlyView from "@/components/kakeibo/views/monthly-view.svelte";
  import SettingsView from "@/components/kakeibo/views/settings-view.svelte";
  import TransactionsView from "@/components/kakeibo/views/transactions-view.svelte";
  import TripsView from "@/components/kakeibo/views/trips-view.svelte";
  import YearlyView from "@/components/kakeibo/views/yearly-view.svelte";
  import { Button } from "@/components/ui/button";
  import Spinner from "@/components/ui/spinner.svelte";
  import { fetchBootstrapData, fetchYearlyAnalytics } from "@/lib/api";
  import { APP_VERSION } from "@/lib/app-version";
  import { useTheme, type ThemePreference } from "@/lib/theme";
  import type {
    AuthVerifyResponse,
    BootstrapData,
    NavSection,
    TransactionDrilldown
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const THEME_CYCLE: ThemePreference[] = ["system", "light", "dark"];

  interface NavItem {
    id: NavSection;
    label: string;
  }

  const NAV_ITEMS: NavItem[] = [
    { id: "yearly", label: "年度" },
    { id: "monthly", label: "月度" },
    { id: "transactions", label: "流水" },
    { id: "trips", label: "旅行" },
    { id: "settings", label: "设置" }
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
  const now = new Date();

  let activeSection = $state<NavSection>("yearly");
  let loading = $state(true);
  let loadError = $state<string | null>(null);
  let bootstrap = $state<BootstrapData | null>(null);
  let availableYears = $state<number[]>([now.getFullYear()]);

  // Cross-view shared navigation state
  let yearlyYear = $state<number>(now.getFullYear());
  let monthlyYear = $state<number>(now.getFullYear());
  let monthlyMonth = $state<number>(now.getMonth() + 1);
  let txDrilldown = $state<TransactionDrilldown | null>(null);
  let selectedTripId = $state<number | null>(null);
  let refreshSignal = $state<number>(0);

  // Global quick-add modal
  let quickAddOpen = $state(false);

  const currentThemeLabel = $derived(
    theme.theme === "light" ? "浅色" : theme.theme === "dark" ? "深色" : "跟随系统"
  );
  const nextTheme = $derived(
    THEME_CYCLE[(THEME_CYCLE.indexOf(theme.theme) + 1) % THEME_CYCLE.length]
  );

  async function loadBootstrap() {
    loading = true;
    loadError = null;
    try {
      const [data, yearlyProbe] = await Promise.all([
        fetchBootstrapData(meta),
        fetchYearlyAnalytics(now.getFullYear()).catch(() => null)
      ]);
      bootstrap = data;
      if (yearlyProbe?.availableYears?.length) {
        availableYears = yearlyProbe.availableYears;
      }
    } catch (error) {
      loadError = error instanceof Error ? error.message : "加载基础配置失败";
    } finally {
      loading = false;
    }
  }

  async function refreshBootstrapQuietly() {
    try {
      bootstrap = await fetchBootstrapData(meta);
      refreshSignal += 1;
    } catch {
      // keep existing state on transient error
    }
  }

  $effect(() => {
    void loadBootstrap();
  });

  function handleDataChanged() {
    refreshSignal += 1;
    // Also refresh available years quietly in case a transaction was logged in a new year
    void fetchYearlyAnalytics(yearlyYear)
      .then((res) => {
        if (res.availableYears?.length) {
          availableYears = res.availableYears;
        }
      })
      .catch(() => {});
  }

  function handleDrilldownTransactions(filter: TransactionDrilldown) {
    txDrilldown = { ...filter };
    activeSection = "transactions";
    window.scrollTo({ top: 0, behavior: "instant" });
  }

  function handleSelectMonth(year: number, month: number) {
    monthlyYear = year;
    monthlyMonth = month;
    activeSection = "monthly";
    window.scrollTo({ top: 0, behavior: "instant" });
  }

  function handleOpenTrip(tripId: number) {
    selectedTripId = tripId;
    activeSection = "trips";
    window.scrollTo({ top: 0, behavior: "instant" });
  }

  function navigateSection(section: NavSection) {
    if (section === "trips" && activeSection === "trips") {
      // Tapping Trips tab again returns to list
      selectedTripId = null;
    }
    activeSection = section;
  }
</script>

<div class="flex min-h-dvh flex-col bg-background text-foreground">
  <!-- Desktop fused top bar + mobile compact header -->
  <header class="sticky top-0 z-[200] border-b border-border bg-card/95 backdrop-blur-sm">
    <div class="mx-auto flex h-14 max-w-[1280px] items-center gap-3 px-4 sm:px-6">
      <button
        type="button"
        onclick={() => navigateSection("yearly")}
        class="focus-ring flex min-w-0 items-center gap-2.5 rounded-lg text-left"
      >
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
          <span class="hidden font-mono text-xs text-muted-foreground lg:inline">
            {`v${meta.version ?? APP_VERSION}`}
          </span>
        </div>
      </button>

      <!-- Desktop primary navigation -->
      <nav aria-label="主导航" class="mx-auto hidden items-center gap-1 md:flex">
        {#each NAV_ITEMS as item (item.id)}
          <button
            type="button"
            onclick={() => navigateSection(item.id)}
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

      <!-- Right Actions -->
      <div class="ml-auto flex items-center gap-1.5 md:ml-0">
        {#if bootstrap}
          <Button
            type="button"
            size="sm"
            onclick={() => (quickAddOpen = true)}
            class="h-8 px-3 text-xs sm:h-9 sm:px-3.5 sm:text-sm"
          >
            <Plus class="size-4" aria-hidden="true" />
            <span>记一笔</span>
          </Button>
        {/if}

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
  <div class="mx-auto w-full max-w-[1280px] flex-1 px-4 pt-6 pb-24 sm:px-6 md:pb-12">
    {#if loading}
      <div role="status" class="flex min-h-[40vh] items-center justify-center gap-2 text-sm text-muted-foreground">
        <Spinner class="size-4" />
        <span>正在读取账本配置…</span>
      </div>
    {:else if loadError}
      <ErrorPanel error={loadError} title="加载基础数据失败" reset={loadBootstrap} />
    {:else if bootstrap}
      {#if activeSection === "yearly"}
        <YearlyView
          bind:selectedYear={yearlyYear}
          {refreshSignal}
          onDrilldownTransactions={handleDrilldownTransactions}
          onSelectMonth={handleSelectMonth}
          onQuickAdd={() => (quickAddOpen = true)}
        />
      {:else if activeSection === "monthly"}
        <MonthlyView
          bind:selectedYear={monthlyYear}
          bind:selectedMonth={monthlyMonth}
          {availableYears}
          {refreshSignal}
          onDrilldownTransactions={handleDrilldownTransactions}
          onQuickAdd={() => (quickAddOpen = true)}
        />
      {:else if activeSection === "transactions"}
        <TransactionsView
          categories={bootstrap.categories}
          accounts={bootstrap.accounts}
          {availableYears}
          drilldown={txDrilldown}
          {refreshSignal}
          onDataChanged={handleDataChanged}
          onOpenTrip={handleOpenTrip}
        />
      {:else if activeSection === "trips"}
        <TripsView
          bind:selectedTripId
          categories={bootstrap.categories}
          accounts={bootstrap.accounts}
          defaultTripCategoryId={bootstrap.settings.defaultTripCategoryId}
          {refreshSignal}
          onDataChanged={handleDataChanged}
        />
      {:else}
        <SettingsView
          settings={bootstrap.settings}
          categories={bootstrap.categories}
          accounts={bootstrap.accounts}
          {availableYears}
          onBootstrapChanged={refreshBootstrapQuietly}
        />
      {/if}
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
          onclick={() => navigateSection(item.id)}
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

{#if bootstrap}
  <TransactionDialog
    bind:open={quickAddOpen}
    categories={bootstrap.categories}
    accounts={bootstrap.accounts}
    onSaved={handleDataChanged}
  />
{/if}
