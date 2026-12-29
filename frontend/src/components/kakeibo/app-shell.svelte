<script lang="ts">
  import { onMount, untrack } from "svelte";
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
  import { fetchBootstrapData, fetchTrips, fetchYearlyAnalytics } from "@/lib/api";
  import { ledgerToday, setLedgerTimezone } from "@/lib/format";
  import { APP_VERSION } from "@/lib/app-version";
  import { useTheme, type ThemePreference } from "@/lib/theme";
  import { setCachedTrips, setCachedYearly } from "@/lib/view-cache";
  import type {
    AuthVerifyResponse,
    BootstrapData,
    NavSection,
    SettingsTab,
    TransactionDrilldown
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const THEME_CYCLE: ThemePreference[] = ["system", "light", "dark"];
  const VALID_SECTIONS: NavSection[] = ["yearly", "monthly", "transactions", "trips", "settings"];
  const VALID_SETTINGS_TABS: SettingsTab[] = ["general", "categories", "accounts", "recurring", "shortcuts", "logs", "export"];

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
  setLedgerTimezone(untrack(() => meta.timezone));
  const now = ledgerToday();

  function readUrlState() {
    if (typeof window === "undefined") {
      return {
        section: "yearly" as NavSection,
        year: now.year,
        month: now.month,
        tripId: null as number | null,
        settingsTab: "general" as SettingsTab
      };
    }
    const params = new URLSearchParams(window.location.search);
    const rawView = params.get("view") as NavSection | null;
    const section: NavSection = rawView && VALID_SECTIONS.includes(rawView) ? rawView : "yearly";
    const parsedYear = Number(params.get("year"));
    const year = Number.isInteger(parsedYear) && parsedYear >= 1970 && parsedYear <= 2100
      ? parsedYear
      : now.year;
    const parsedMonth = Number(params.get("month"));
    const month = Number.isInteger(parsedMonth) && parsedMonth >= 1 && parsedMonth <= 12
      ? parsedMonth
      : now.month;
    const parsedTrip = Number(params.get("trip"));
    const tripId = Number.isInteger(parsedTrip) && parsedTrip > 0 ? parsedTrip : null;
    const rawTab = params.get("tab") as SettingsTab | null;
    const settingsTab: SettingsTab = rawTab && VALID_SETTINGS_TABS.includes(rawTab) ? rawTab : "general";
    return { section, year, month, tripId, settingsTab };
  }

  const initialUrl = readUrlState();

  let activeSection = $state<NavSection>(initialUrl.section);
  let loading = $state(true);
  let loadError = $state<string | null>(null);
  let bootstrap = $state<BootstrapData | null>(null);
  let availableYears = $state<number[]>([now.year]);

  // Cross-view shared navigation state
  let yearlyYear = $state<number>(initialUrl.year);
  let monthlyYear = $state<number>(initialUrl.year);
  let monthlyMonth = $state<number>(initialUrl.month);
  let txDrilldown = $state<TransactionDrilldown | null>(null);
  let selectedTripId = $state<number | null>(initialUrl.section === "trips" ? initialUrl.tripId : null);
  let settingsTab = $state<SettingsTab>(initialUrl.settingsTab);
  let refreshSignal = $state<number>(0);

  // Global quick-add modal
  let quickAddOpen = $state(false);

  // Track navigation vs in-place URL updates so browser Back/Forward works cleanly
  let pendingHistoryPush = false;
  let applyingPopState = false;
  let lastTripForHistory: number | null = initialUrl.section === "trips" ? initialUrl.tripId : null;

  const currentThemeLabel = $derived(
    theme.theme === "light" ? "浅色" : theme.theme === "dark" ? "深色" : "跟随系统"
  );
  const nextTheme = $derived(
    THEME_CYCLE[(THEME_CYCLE.indexOf(theme.theme) + 1) % THEME_CYCLE.length]
  );

  // Context-aware masthead CTA: filled primary on main-ledger views, quiet ink outline when view owns a different primary action
  const mastheadQuickAddVariant = $derived(
    activeSection === "trips" || activeSection === "settings" ? "outline" : "default"
  );

  function syncUrl(mode: "push" | "replace") {
    if (typeof window === "undefined") return;
    // Transactions view owns its own extended filter query parameters once active
    const params = activeSection === "transactions"
      ? new URLSearchParams(window.location.search)
      : new URLSearchParams();
    params.set("view", activeSection);
    if (activeSection === "yearly") {
      params.set("year", String(yearlyYear));
    } else if (activeSection === "monthly") {
      params.set("year", String(monthlyYear));
      params.set("month", String(monthlyMonth));
    } else if (activeSection === "trips") {
      if (selectedTripId !== null) params.set("trip", String(selectedTripId));
    } else if (activeSection === "settings") {
      params.set("tab", settingsTab);
    }
    const nextSearch = `?${params.toString()}`;
    if (window.location.search !== nextSearch) {
      const url = `${window.location.pathname}${nextSearch}`;
      if (mode === "push") {
        window.history.pushState(null, "", url);
      } else {
        window.history.replaceState(null, "", url);
      }
    }
  }

  $effect(() => {
    const _sec = activeSection;
    const _yy = yearlyYear;
    const _my = monthlyYear;
    const _mm = monthlyMonth;
    const _trip = selectedTripId;
    const _tab = settingsTab;
    void _sec;
    void _yy;
    void _my;
    void _mm;
    void _tab;

    if (applyingPopState) {
      applyingPopState = false;
      lastTripForHistory = _trip;
      pendingHistoryPush = false;
      return;
    }

    const tripChanged = _trip !== lastTripForHistory;
    lastTripForHistory = _trip;
    const shouldPush = pendingHistoryPush || tripChanged;
    pendingHistoryPush = false;
    syncUrl(shouldPush ? "push" : "replace");
  });

  onMount(() => {
    const onPopState = () => {
      applyingPopState = true;
      const next = readUrlState();
      // The history entry contains the user’s latest filters, including searches after a drilldown.
      txDrilldown = null;
      activeSection = next.section;
      if (next.section === "yearly") yearlyYear = next.year;
      if (next.section === "monthly") {
        monthlyYear = next.year;
        monthlyMonth = next.month;
      }
      selectedTripId = next.section === "trips" ? next.tripId : null;
      if (next.section === "settings") settingsTab = next.settingsTab;
    };
    window.addEventListener("popstate", onPopState);
    return () => window.removeEventListener("popstate", onPopState);
  });

  async function loadBootstrap() {
    loading = true;
    loadError = null;
    try {
      const [data, yearlyProbe, tripsProbe] = await Promise.all([
        fetchBootstrapData(meta),
        fetchYearlyAnalytics(now.year).catch(() => null),
        fetchTrips().catch(() => null)
      ]);
      bootstrap = data;
      if (yearlyProbe) {
        setCachedYearly(now.year, yearlyProbe);
        if (yearlyProbe.availableYears?.length) {
          availableYears = yearlyProbe.availableYears;
        }
      }
      if (tripsProbe) {
        setCachedTrips(tripsProbe);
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
    const year = yearlyYear;
    void fetchYearlyAnalytics(year)
      .then((res) => {
        setCachedYearly(year, res);
        if (res.availableYears?.length) {
          availableYears = res.availableYears;
        }
        if (bootstrap) {
          bootstrap = {
            ...bootstrap,
            settings: {
              ...bootstrap.settings,
              trackingStartDate: res.trackingStartDate
            }
          };
        }
      })
      .catch(() => {});
    void fetchTrips()
      .then((list) => setCachedTrips(list))
      .catch(() => {});
  }

  function handleDrilldownTransactions(filter: TransactionDrilldown) {
    pendingHistoryPush = true;
    txDrilldown = { ...filter };
    activeSection = "transactions";
    window.scrollTo({ top: 0, behavior: "instant" });
  }

  function handleSelectMonth(year: number, month: number) {
    pendingHistoryPush = true;
    monthlyYear = year;
    monthlyMonth = month;
    activeSection = "monthly";
    window.scrollTo({ top: 0, behavior: "instant" });
  }

  function handleOpenTrip(tripId: number) {
    pendingHistoryPush = true;
    selectedTripId = tripId;
    activeSection = "trips";
    window.scrollTo({ top: 0, behavior: "instant" });
  }

  function navigateSection(section: NavSection) {
    if (section === "trips" && activeSection === "trips") {
      if (selectedTripId !== null) {
        pendingHistoryPush = true;
        selectedTripId = null;
        window.scrollTo({ top: 0, behavior: "instant" });
      }
      return;
    }
    if (section !== activeSection) {
      txDrilldown = null;
      pendingHistoryPush = true;
      window.scrollTo({ top: 0, behavior: "instant" });
    }
    activeSection = section;
  }
</script>

<div class="flex min-h-dvh flex-col bg-background text-foreground">
  <a class="skip-link" href="#main-workspace">跳至正文</a>

  <!-- Almanac sticky masthead: crisp sheet bar with firm 2px bottom ink rule -->
  <header class="sticky top-0 z-[300] border-b-2 border-rule-strong bg-sheet pt-[env(safe-area-inset-top)]">
    <div class="mx-auto flex h-14 max-w-[1320px] items-center gap-2 page-gutter sm:gap-4">
      <button
        type="button"
        onclick={() => navigateSection("yearly")}
        aria-label="返回年度记账本首页"
        title={bootstrap?.settings.bookName}
        class="focus-ring-inset flex h-11 min-w-0 items-center gap-2 whitespace-nowrap rounded-pill text-left"
      >
        <img
          src="/icon.svg"
          alt=""
          width={26}
          height={26}
          class="size-6 shrink-0 sm:size-[26px]"
        />
        <span class="truncate font-display text-base font-semibold tracking-tight text-foreground">
          {bootstrap?.settings.bookName ?? "我的账本"}
        </span>
      </button>

      <!-- Desktop primary navigation: typographic Almanac underline tabs -->
      <nav aria-label="主导航" class="hidden h-full shrink-0 items-stretch gap-1 md:flex lg:ml-4">
        {#each NAV_ITEMS as item (item.id)}
          <button
            type="button"
            data-nav-tab
            onclick={() => navigateSection(item.id)}
            aria-current={activeSection === item.id ? "page" : undefined}
            class={cn(
              "ui-control surface-transition focus-ring-inset relative flex h-full items-center gap-1.5 whitespace-nowrap border-b-2 px-2 lg:px-3.5 font-display text-sm font-medium",
              activeSection === item.id
                ? "border-primary-signal text-primary-signal"
                : "border-transparent text-muted-foreground hover:bg-surface-subtle/60 hover:text-foreground"
            )}
          >
            {#if item.id === "yearly"}
              <CalendarRange class="size-3.5 shrink-0" aria-hidden="true" />
            {:else if item.id === "monthly"}
              <CalendarDays class="size-3.5 shrink-0" aria-hidden="true" />
            {:else if item.id === "transactions"}
              <ReceiptText class="size-3.5 shrink-0" aria-hidden="true" />
            {:else if item.id === "trips"}
              <Compass class="size-3.5 shrink-0" aria-hidden="true" />
            {:else}
              <Settings class="size-3.5 shrink-0" aria-hidden="true" />
            {/if}
            <span>{item.label}</span>
          </button>
        {/each}
      </nav>

      <div class="ml-auto flex shrink-0 items-center sm:gap-1.5">
        {#if bootstrap}
          <Button
            type="button"
            variant={mastheadQuickAddVariant}
            size="sm"
            onclick={() => (quickAddOpen = true)}
            class="gap-1 px-2.5 text-sm sm:gap-2 sm:px-3.5 lg:h-10"
          >
            <Plus class="size-3.5 shrink-0" aria-hidden="true" />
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

  <!-- Main workspace on cool slate stock -->
  <div
    id="main-workspace"
    tabindex="-1"
    class="mx-auto w-full min-w-0 max-w-[1320px] flex-1 page-gutter pt-4 pb-[calc(4.5rem+env(safe-area-inset-bottom))] outline-none sm:pt-6 md:pb-10"
  >
    {#if loading}
      <div role="status" aria-label="正在读取账本配置" class="space-y-6">
        <div class="almanac-sheet p-6">
          <div class="flex flex-wrap items-center justify-between gap-4 pb-5">
            <div class="space-y-2">
              <div class="almanac-skeleton h-7 w-44"></div>
              <div class="almanac-skeleton h-4 w-64"></div>
            </div>
            <div class="almanac-skeleton h-9 w-40"></div>
          </div>
          <div class="grid grid-cols-1 gap-4 border-t border-border pt-5 sm:grid-cols-3">
            <div class="space-y-2">
              <div class="almanac-skeleton h-4 w-20"></div>
              <div class="almanac-skeleton h-8 w-36"></div>
            </div>
            <div class="space-y-2">
              <div class="almanac-skeleton h-4 w-20"></div>
              <div class="almanac-skeleton h-8 w-36"></div>
            </div>
            <div class="space-y-2">
              <div class="almanac-skeleton h-4 w-20"></div>
              <div class="almanac-skeleton h-8 w-36"></div>
            </div>
          </div>
        </div>
        <div class="almanac-sheet h-64 p-6">
          <div class="almanac-skeleton h-full w-full"></div>
        </div>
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
        />
      {:else if activeSection === "monthly"}
        <MonthlyView
          bind:selectedYear={monthlyYear}
          bind:selectedMonth={monthlyMonth}
          {availableYears}
          {refreshSignal}
          onDrilldownTransactions={handleDrilldownTransactions}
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
          bind:activeTab={settingsTab}
          settings={bootstrap.settings}
          categories={bootstrap.categories}
          accounts={bootstrap.accounts}
          {availableYears}
          {refreshSignal}
          onBootstrapChanged={refreshBootstrapQuietly}
        />
      {/if}
    {/if}
  </div>

  <!-- Quiet Almanac Colophon (desktop) -->
  <footer class="hidden border-t border-border bg-paper-2 md:block">
    <div class="mx-auto flex max-w-[1320px] items-center justify-between page-gutter py-3 text-sm text-muted-foreground">
      <span class="mr-4 truncate font-body">{bootstrap?.settings.bookName ?? "家计簿"}，个人单账本</span>
      <span class="num font-mono text-xs">{`v${meta.version ?? APP_VERSION}`}</span>
    </div>
  </footer>

  <!-- Mobile bottom tab bar: square Almanac bar with 2px top ink rule -->
  <nav
    aria-label="移动端主导航"
    class="fixed right-0 bottom-0 left-0 z-[300] border-t-2 border-rule-strong bg-sheet pb-[env(safe-area-inset-bottom)] md:hidden"
  >
    <div class="grid grid-cols-5 pr-[env(safe-area-inset-right)] pl-[env(safe-area-inset-left)]">
      {#each NAV_ITEMS as item (item.id)}
        <button
          type="button"
          data-nav-tab
          onclick={() => navigateSection(item.id)}
          aria-current={activeSection === item.id ? "page" : undefined}
          class={cn(
            "surface-transition focus-ring-inset relative flex min-h-14 flex-col items-center justify-center gap-1 whitespace-nowrap border-t-2 py-1.5 font-display text-xs font-medium",
            activeSection === item.id
              ? "border-primary-signal text-primary-signal"
              : "border-transparent text-muted-foreground"
          )}
        >
          {#if item.id === "yearly"}
            <CalendarRange class="size-[18px] shrink-0" aria-hidden="true" />
          {:else if item.id === "monthly"}
            <CalendarDays class="size-[18px] shrink-0" aria-hidden="true" />
          {:else if item.id === "transactions"}
            <ReceiptText class="size-[18px] shrink-0" aria-hidden="true" />
          {:else if item.id === "trips"}
            <Compass class="size-[18px] shrink-0" aria-hidden="true" />
          {:else}
            <Settings class="size-[18px] shrink-0" aria-hidden="true" />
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
