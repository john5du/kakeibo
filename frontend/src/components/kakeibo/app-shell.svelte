<script lang="ts">
  import { onMount, untrack } from "svelte";
  import {
    ArrowLeft,
    ArrowLeftRight,
    BookOpen,
    CalendarDays,
    CalendarRange,
    Compass,
    LogOut,
    Plus,
    ReceiptText,
    Settings
  } from "@lucide/svelte";

  import DevBanner from "@/components/dev-banner.svelte";
  import ErrorPanel from "@/components/error-panel.svelte";
  import MobileHeaderMenu from "@/components/kakeibo/mobile-header-menu.svelte";
  import MobilePeriodPicker from "@/components/kakeibo/mobile-period-picker.svelte";
  import { SETTINGS_TABS } from "@/components/kakeibo/settings/settings-tabs";
  import PeriodView from "@/components/kakeibo/views/period-view.svelte";
  import PwaStatusBar from "@/components/pwa/pwa-status-bar.svelte";
  import { Button } from "@/components/ui/button";
  import { fetchBootstrapData, fetchLedgerSettings } from "@/lib/api";
  import { clampLedgerPeriod, clampRecordedLedgerYear } from "@/lib/analytics";
  import { ledgerToday, setLedgerTimezone } from "@/lib/format";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import { APP_VERSION, GITHUB_REPO_URL } from "@/lib/app-version";
  import {
    formatBaseDocumentTitle,
    formatDocumentTitle,
    isDevEnvironment,
    syncDocumentDevOffset,
    syncDocumentFavicon
  } from "@/lib/environment";
  import ThemeToggle from "@/components/theme-toggle.svelte";
  import { emitToast } from "@/lib/toast";
  import {
    defaultTransactionFilterState,
    readTransactionFiltersFromSearch,
    serializeTransactionFiltersToSearch,
    transactionDrilldownFilters
  } from "@/lib/transactions-filter";
  import { invalidateLedgerViewCache } from "@/lib/view-cache";
  import type {
    AuthVerifyResponse,
    BootstrapData,
    LedgerView,
    NavSection,
    OfframpTab,
    SettingsTab,
    TransactionDrilldown
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const VALID_OFFRAMP_TABS: OfframpTab[] = ["overview", "cost", "batches", "usages", "reconciliations"];

  const NAV_ITEMS = [
    { id: "ledger", label: "账本", icon: BookOpen },
    { id: "transactions", label: "流水", icon: ReceiptText },
    { id: "offramp", label: "出金", icon: ArrowLeftRight },
    { id: "settings", label: "设置", icon: Settings }
  ] as const;

  const MOBILE_NAV_ITEMS = NAV_ITEMS.filter((item) => item.id !== "settings");
  const LEDGER_VIEWS = [
    { id: "monthly", label: "月度", icon: CalendarDays },
    { id: "yearly", label: "年度", icon: CalendarRange },
    { id: "trips", label: "旅行", icon: Compass }
  ] as const;

  let {
    authRequired,
    meta,
    onSignOut
  }: {
    authRequired: boolean;
    meta: AuthVerifyResponse;
    onSignOut: () => void;
  } = $props();

  setLedgerTimezone(untrack(() => meta.timezone));
  const now = ledgerToday();

  function readUrlState() {
    if (typeof window === "undefined") {
      return {
        section: "ledger" as NavSection,
        ledgerView: "monthly" as LedgerView,
        year: now.year,
        month: now.month,
        tripId: null as number | null,
        offrampTab: "overview" as OfframpTab,
        settingsTab: "general" as SettingsTab,
        quickAdd: false
      };
    }
    const params = new URLSearchParams(window.location.search);
    const rawView = params.get("view");
    // Keep existing PWA shortcuts and bookmarks as the canonical view URLs.
    const section = NAV_ITEMS.find((item) => item.id === rawView)?.id ?? "ledger";
    const ledgerView = LEDGER_VIEWS.find((item) => item.id === rawView)?.id ?? "monthly";
    const parsedYear = Number(params.get("year"));
    const rawYear = Number.isInteger(parsedYear) && parsedYear >= 1970 && parsedYear <= 2100
      ? parsedYear
      : now.year;
    const parsedMonth = Number(params.get("month"));
    const rawMonth = Number.isInteger(parsedMonth) && parsedMonth >= 1 && parsedMonth <= 12
      ? parsedMonth
      : now.month;
    const { year, month } = clampLedgerPeriod(rawYear, rawMonth, now);
    const parsedTrip = Number(params.get("trip"));
    const tripId = Number.isInteger(parsedTrip) && parsedTrip > 0 ? parsedTrip : null;
    const rawTab = params.get("tab");
    const normalizedOfframpTab = rawTab === "rules" ? "reconciliations" : rawTab;
    const offrampTab: OfframpTab = normalizedOfframpTab && VALID_OFFRAMP_TABS.includes(normalizedOfframpTab as OfframpTab)
      ? (normalizedOfframpTab as OfframpTab)
      : "overview";
    const settingsTab = SETTINGS_TABS.find((tab) => tab.id === rawTab)?.id ?? "general";
    const quickAdd = params.get("action") === "quick-add";
    return { section, ledgerView, year, month, tripId, offrampTab, settingsTab, quickAdd };
  }

  const initialUrl = readUrlState();

  let activeSection = $state<NavSection>(initialUrl.section);
  let loading = $state(true);
  let loadError = $state<string | null>(null);
  let bootstrap = $state<BootstrapData | null>(null);
  const availableYears = $derived(bootstrap?.settings.availableYears ?? [now.year]);
  let metadataRequest: AbortController | null = null;
  let needsFullRefresh = false;

  // Cross-view shared navigation state
  let ledgerView = $state<LedgerView>(initialUrl.ledgerView);
  let selectedYear = $state(initialUrl.year);
  let selectedMonth = $state<number>(initialUrl.month);
  let selectedTripId = $state<number | null>(initialUrl.ledgerView === "trips" ? initialUrl.tripId : null);
  let offrampTab = $state<OfframpTab>(initialUrl.offrampTab);
  let settingsTab = $state<SettingsTab>(initialUrl.settingsTab);
  let drawerOpen = $state(false);
  let transactionFilters = $state.raw(readTransactionFiltersFromSearch(
    typeof window === "undefined" ? "" : window.location.search
  ));
  let refreshSignal = $state<number>(0);

  // Global quick-add modal (can be launched directly via PWA shortcut /?action=quick-add)
  let QuickAddDialog = $state.raw<typeof import("@/components/kakeibo/dialogs/transaction-dialog.svelte").default>();
  let quickAddLoading = $state(false);
  let quickAddOpen = $state(false);
  let pendingQuickAddFromShortcut = initialUrl.quickAdd;

  async function openQuickAdd() {
    if (quickAddLoading) return;
    quickAddLoading = true;
    try {
      QuickAddDialog ??= (await import("@/components/kakeibo/dialogs/transaction-dialog.svelte")).default;
      quickAddOpen = true;
    } catch {
      emitToast({ level: "error", message: "加载记账表单失败，请刷新页面后重试" });
    } finally {
      quickAddLoading = false;
    }
  }

  // Context-aware masthead CTA: filled primary on main-ledger views, quiet ink outline when view owns a different primary action
  const isDev = $derived(isDevEnvironment(meta));
  const currentView = $derived(activeSection === "ledger" ? ledgerView : activeSection);
  const mastheadQuickAddVariant = $derived(
    currentView === "trips" || activeSection === "offramp" || activeSection === "settings" ? "outline" : "default"
  );
  const tripDetail = $derived(currentView === "trips" && selectedTripId !== null);
  const pageTitle = $derived.by(() => {
    switch (currentView) {
      case "monthly":
        return `${selectedYear} 年 ${selectedMonth} 月`;
      case "yearly":
        return `${selectedYear} 年`;
      case "trips":
        return "旅行";
      case "transactions":
        return "流水";
      case "offramp":
        return "出金";
      case "settings":
        return SETTINGS_TABS.find((tab) => tab.id === settingsTab)?.label ?? "设置";
    }
  });

  $effect(() => {
    document.title = formatDocumentTitle(pageTitle, bootstrap?.settings.bookName, isDev);
  });

  $effect(() => {
    syncDocumentFavicon(isDev);
    syncDocumentDevOffset(isDev);
  });

  function currentSearch() {
    if (activeSection === "transactions") return serializeTransactionFiltersToSearch(transactionFilters);
    const params = new URLSearchParams();
    params.set("view", currentView);
    if (currentView === "yearly" || currentView === "monthly") {
      params.set("year", String(selectedYear));
      if (currentView === "monthly") params.set("month", String(selectedMonth));
    } else if (currentView === "trips") {
      if (selectedTripId !== null) params.set("trip", String(selectedTripId));
    } else if (currentView === "offramp") {
      params.set("tab", offrampTab);
    } else if (currentView === "settings") {
      params.set("tab", settingsTab);
    }
    return `?${params.toString()}`;
  }

  $effect(() => {
    // Picker changes update the current entry in place.
    const search = currentSearch();
    if (window.location.search !== search) {
      window.history.replaceState(null, "", search);
    }
  });

  onMount(() => {
    void loadBootstrap();
    const onPopState = () => {
      drawerOpen = false;
      const next = readUrlState();
      activeSection = next.section;
      if (next.section === "ledger") {
        ledgerView = next.ledgerView;
        if (ledgerView === "yearly") {
          selectedYear = clampRecordedLedgerYear(next.year, availableYears, ledgerToday());
        } else if (ledgerView === "monthly") {
          selectedYear = next.year;
          selectedMonth = next.month;
        }
        selectedTripId = ledgerView === "trips" ? next.tripId : null;
      }
      if (next.section === "transactions") transactionFilters = readTransactionFiltersFromSearch(window.location.search);
      if (next.section === "offramp") offrampTab = next.offrampTab;
      if (next.section === "settings") settingsTab = next.settingsTab;
    };
    window.addEventListener("popstate", onPopState);
    return () => {
      metadataRequest?.abort();
      window.removeEventListener("popstate", onPopState);
      document.title = formatBaseDocumentTitle(isDev);
    };
  });

  async function loadBootstrap(mode: "full" | "settings" = "full") {
    metadataRequest?.abort();
    metadataRequest = new AbortController();
    const { signal } = metadataRequest;
    // A ledger write during a category/account refresh must still pick up
    // those edits, even when it supersedes the earlier request.
    needsFullRefresh ||= mode === "full";
    const initial = !bootstrap;
    loading = initial;
    loadError = null;
    try {
      const data = bootstrap && !needsFullRefresh
        ? { ...bootstrap, settings: await fetchLedgerSettings(signal) }
        : await fetchBootstrapData(signal);
      if (signal.aborted) return;
      needsFullRefresh = false;
      bootstrap = data;
      if (initial && ledgerView === "yearly") {
        selectedYear = clampRecordedLedgerYear(selectedYear, availableYears, now);
      }
      if (pendingQuickAddFromShortcut) {
        pendingQuickAddFromShortcut = false;
        void openQuickAdd();
      }
    } catch (error) {
      if (signal.aborted) return;
      if (initial) {
        loadError = error instanceof Error ? error.message : "加载基础配置失败";
      } else {
        emitToast({ level: "error", message: "数据已保存，账本信息未能刷新，请稍后刷新页面" });
      }
    } finally {
      if (!signal.aborted) loading = false;
    }
  }

  async function refreshBootstrap() {
    invalidateLedgerViewCache();
    await loadBootstrap();
    refreshSignal += 1;
  }

  function handleDataChanged() {
    invalidateLedgerViewCache();
    refreshSignal += 1;
    void loadBootstrap("settings");
  }

  function navigateSection(section: NavSection, filter: TransactionDrilldown | null = null) {
    // Put drilldowns in history before mounting the destination. Reload,
    // back and forward then use the exact same path as a direct bookmark.
    if (section === "transactions") {
      if (!filter && (currentView === "yearly" || currentView === "monthly")) {
        filter = { year: selectedYear, month: currentView === "monthly" ? selectedMonth : undefined };
      }
      transactionFilters = filter ? transactionDrilldownFilters(filter) : defaultTransactionFilterState();
    }
    activeSection = section;
    const search = currentSearch();
    if (window.location.search !== search) window.history.pushState(null, "", search);
    window.scrollTo({ top: 0, behavior: "instant" });
  }

  function selectLedgerView(view: LedgerView, tripId: number | null = null) {
    if (view === "yearly") {
      const currentToday = ledgerToday();
      selectedYear = clampRecordedLedgerYear(selectedYear, availableYears, currentToday);
      selectedMonth = clampLedgerPeriod(selectedYear, selectedMonth, currentToday).month;
    } else if (view === "monthly") {
      const clamped = clampLedgerPeriod(selectedYear, selectedMonth, ledgerToday());
      selectedYear = clamped.year;
      selectedMonth = clamped.month;
    }
    ledgerView = view;
    selectedTripId = tripId;
    navigateSection("ledger");
  }

  function handleMobileNavClick(section: NavSection) {
    if (section === activeSection) {
      if (section === "ledger" && ledgerView === "trips" && selectedTripId !== null) {
        selectLedgerView("trips", null);
      } else {
        window.scrollTo({ top: 0, behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth" });
      }
      return;
    }
    navigateSection(section);
  }
</script>

{#snippet ledgerTabs()}
  <nav
    aria-label="账本视图"
    {@attach slidingIndicator({ persistKey: "ledger-tabs" })}
    class="view-tabs relative grid w-full grid-cols-3 overflow-hidden rounded-pill border border-input bg-sheet md:w-auto"
  >
    <span
      aria-hidden="true"
      class="almanac-indicator pointer-events-none absolute top-0 left-0 z-0 h-full bg-foreground"
    ></span>
    {#each LEDGER_VIEWS as item, index (item.id)}
      <button
        type="button"
        aria-current={ledgerView === item.id ? "page" : undefined}
        onclick={() => selectLedgerView(item.id)}
        class={cn(
          "surface-transition focus-ring-inset relative z-10 inline-flex min-h-11 items-center justify-center gap-2 px-2 font-display text-sm font-semibold md:min-h-9 md:px-5 lg:min-h-10 pointer-coarse:min-h-11",
          index > 0 && "border-l border-border",
          ledgerView === item.id ? "text-background" : "text-muted-foreground hover:bg-surface-hover/60 hover:text-foreground"
        )}
      >
        <item.icon class="size-4" aria-hidden="true" />
        {item.label}
      </button>
    {/each}
  </nav>
{/snippet}

<div class="app-shell flex min-h-dvh flex-col bg-background text-foreground" data-drawer-open={drawerOpen}>
  <a class="skip-link" href="#main-workspace">跳至正文</a>

  <header
    class={cn(
      "sticky top-0 z-[300] bg-background md:border-b-2 md:border-rule-strong md:bg-sheet",
      isDev ? "border-t-[3px] border-t-warning" : "pt-[env(safe-area-inset-top)]"
    )}
  >
    {#if isDev}
      <DevBanner />
    {/if}
    <div class="grid h-14 grid-cols-[2.75rem_minmax(0,1fr)_2.75rem] items-center gap-1 page-gutter md:hidden">
      {#if tripDetail}
        <Button
          type="button"
          variant="outline"
          size="icon-sm"
          aria-label="返回旅行列表"
          class="mobile-nav size-11 rounded-full"
          onclick={() => selectLedgerView("trips")}
        >
          <ArrowLeft class="size-[22px]" aria-hidden="true" />
        </Button>
      {:else}
        <MobileHeaderMenu
          bookName={bootstrap?.settings.bookName ?? "我的账本"}
          bind:open={drawerOpen}
          activeTab={activeSection === "settings" ? settingsTab : undefined}
          {authRequired}
          onHome={() => selectLedgerView("monthly")}
          onOpenSettings={(tab) => {
            settingsTab = tab;
            navigateSection("settings");
          }}
          {onSignOut}
        />
      {/if}

      {#if currentView === "monthly" || currentView === "yearly" || currentView === "transactions"}
        <MobilePeriodPicker
          view={currentView}
          bind:year={selectedYear}
          bind:month={selectedMonth}
          bind:filters={transactionFilters}
          {availableYears}
        />
      {:else}
        <button
          type="button"
          class="focus-ring-inset inline-flex h-11 min-w-0 items-center justify-center gap-2 justify-self-center rounded-pill font-display text-base font-semibold min-[360px]:text-[17px]"
          aria-label={`${tripDetail ? "旅行明细" : pageTitle}，返回月度账本`}
          onclick={() => selectLedgerView("monthly")}
        >
          <img src="/icon.svg" alt="" width={23} height={23} />
          {tripDetail ? "旅行明细" : pageTitle}
        </button>
      {/if}

      <Button
        type="button"
        size="icon-sm"
        aria-label="记一笔"
        class="size-11 rounded-full"
        onclick={openQuickAdd}
        disabled={!bootstrap || quickAddLoading}
      >
        <Plus class="size-[25px]" aria-hidden="true" />
      </Button>
    </div>

    <div class="mx-auto hidden h-14 max-w-[1320px] items-center gap-4 page-gutter md:flex">
      <div class="flex min-w-0 items-center gap-2">
        <button
          type="button"
          onclick={() => selectLedgerView("monthly")}
          aria-label="返回月度记账本首页"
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
        {#if isDev}
          <span
            title="当前为开发环境"
            class="inline-flex shrink-0 items-center rounded-pill border border-warning-border bg-warning-soft px-1.5 py-0.5 font-mono text-[11px] font-medium leading-none tracking-wider text-warning-muted"
          >
            DEV
          </span>
        {/if}
      </div>

      <!-- Desktop primary navigation: typographic Almanac underline tabs -->
      <nav
        aria-label="主导航"
        {@attach slidingIndicator()}
        class="relative hidden h-full shrink-0 items-stretch gap-1 md:flex lg:ml-4"
      >
        <span
          aria-hidden="true"
          class="almanac-indicator pointer-events-none absolute bottom-[-2px] left-0 h-[2px] bg-primary-signal"
        ></span>
        {#each NAV_ITEMS as item (item.id)}
          <button
            type="button"
            data-nav-tab
            onclick={() => handleMobileNavClick(item.id)}
            aria-current={activeSection === item.id ? "page" : undefined}
            class={cn(
              "ui-control surface-transition focus-ring-inset relative -mb-[2px] flex h-full items-center gap-1.5 whitespace-nowrap border-b-2 border-transparent px-2 lg:px-3.5 font-display text-sm font-medium",
              activeSection === item.id
                ? "text-primary-signal"
                : "text-muted-foreground hover:bg-surface-subtle/60 hover:text-foreground"
            )}
          >
            <item.icon class="size-3.5 shrink-0" aria-hidden="true" />
            <span>{item.label}</span>
          </button>
        {/each}
      </nav>

      <div class="ml-auto flex shrink-0 items-center gap-1.5">
        {#if bootstrap}
          <Button
            type="button"
            variant={mastheadQuickAddVariant}
            size="sm"
            onclick={openQuickAdd}
            disabled={quickAddLoading}
            class="gap-1 px-2.5 text-sm sm:gap-2 sm:px-3.5 lg:h-10"
          >
            <Plus class="size-3.5 shrink-0" aria-hidden="true" />
            <span>记一笔</span>
          </Button>
        {/if}

        <div class="hidden items-center gap-1.5 md:flex">
          <ThemeToggle />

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
    </div>
  </header>

  <!-- Main workspace on cool slate stock -->
  <div
    id="main-workspace"
    tabindex="-1"
    class="mx-auto w-full min-w-0 max-w-[1320px] flex-1 page-gutter pt-3 pb-[calc(5.25rem+var(--mobile-nav-bottom))] outline-none md:pt-6 md:pb-10"
  >
    <PwaStatusBar />
    {#if loading}
      <div role="status" aria-label="正在读取账本配置" class="space-y-6">
        <div class="almanac-sheet p-6">
          <div class="flex flex-wrap items-center justify-between gap-4 pb-5">
            <div class="min-w-0 space-y-2">
              <div class="almanac-skeleton h-7 w-44"></div>
              <div class="almanac-skeleton h-4 w-64"></div>
            </div>
            <div class="almanac-skeleton h-9 w-40"></div>
          </div>
          <div class="grid grid-cols-1 gap-4 border-t border-border pt-5 sm:grid-cols-3">
            {#each [1, 2, 3] as i (i)}
              <div class="space-y-2">
                <div class="almanac-skeleton h-4 w-20"></div>
                <div class="almanac-skeleton h-8 w-36"></div>
              </div>
            {/each}
          </div>
        </div>
        <div class="almanac-sheet h-64 p-6">
          <div class="almanac-skeleton h-full w-full"></div>
        </div>
      </div>
    {:else if loadError}
      <ErrorPanel error={loadError} title="加载基础数据失败" reset={() => void loadBootstrap()} />
    {:else if bootstrap}
      {#if currentView === "yearly" || currentView === "monthly"}
        <PeriodView
          {ledgerTabs}
          monthly={currentView === "monthly"}
          bind:year={selectedYear}
          bind:month={selectedMonth}
          {availableYears}
          {refreshSignal}
          onDrilldownTransactions={(filter) => navigateSection("transactions", filter)}
          onSelectMonth={(month) => {
            const clamped = clampLedgerPeriod(selectedYear, month, ledgerToday());
            selectedYear = clamped.year;
            selectedMonth = clamped.month;
            selectLedgerView("monthly");
          }}
        />
      {:else if activeSection === "transactions"}
        {#await import("@/components/kakeibo/views/transactions-view.svelte")}
          <div role="status" aria-label="正在加载交易流水" class="almanac-skeleton h-40"></div>
        {:then { default: TransactionsView }}
          <TransactionsView
            bind:filters={transactionFilters}
            categories={bootstrap.categories}
            accounts={bootstrap.accounts}
            {availableYears}
            {refreshSignal}
            onDataChanged={handleDataChanged}
            onOpenTrip={(id) => selectLedgerView("trips", id)}
          />
        {:catch error}
          <ErrorPanel {error} title="加载交易流水失败" reset={() => window.location.reload()} />
        {/await}
      {:else if currentView === "trips"}
        {#await import("@/components/kakeibo/views/trips-view.svelte")}
          <div role="status" aria-label="正在加载旅行" class="almanac-skeleton h-40"></div>
        {:then { default: TripsView }}
          <TripsView
            {ledgerTabs}
            {selectedTripId}
            selectTrip={(id) => selectLedgerView("trips", id)}
            categories={bootstrap.categories}
            accounts={bootstrap.accounts}
            defaultTripCategoryId={bootstrap.settings.defaultTripCategoryId}
            {refreshSignal}
            onDataChanged={handleDataChanged}
          />
        {:catch error}
          <ErrorPanel {error} title="加载旅行失败" reset={() => window.location.reload()} />
        {/await}
      {:else if activeSection === "offramp"}
        {#await import("@/components/kakeibo/views/offramp-view.svelte")}
          <div role="status" aria-label="正在加载出金资金池" class="almanac-skeleton h-40"></div>
        {:then { default: OfframpView }}
          <OfframpView
            bind:activeTab={offrampTab}
            accounts={bootstrap.accounts}
            {refreshSignal}
          />
        {:catch error}
          <ErrorPanel {error} title="加载出金资金池失败" reset={() => window.location.reload()} />
        {/await}
      {:else}
        {#await import("@/components/kakeibo/views/settings-view.svelte")}
          <div role="status" aria-label="正在加载设置" class="almanac-skeleton h-40"></div>
        {:then { default: SettingsView }}
          <SettingsView
            bind:activeTab={settingsTab}
            settings={bootstrap.settings}
            categories={bootstrap.categories}
            accounts={bootstrap.accounts}
            {availableYears}
            {refreshSignal}
            {meta}
            {authRequired}
            {onSignOut}
            onBootstrapChanged={refreshBootstrap}
          />
        {:catch error}
          <ErrorPanel {error} title="加载设置失败" reset={() => window.location.reload()} />
        {/await}
      {/if}
    {/if}
  </div>

  <!-- Quiet Almanac Colophon (desktop) -->
  <footer class="hidden border-t border-border bg-paper-2 md:block">
    <div class="mx-auto flex max-w-[1320px] items-center justify-between page-gutter py-3 text-sm text-muted-foreground">
      <span class="mr-4 truncate font-body">{bootstrap?.settings.bookName ?? "家计簿"}，个人单账本</span>
      <div class="flex shrink-0 items-center gap-2">
        {#if isDev}
          <span
            title="当前为开发环境"
            class="rounded-pill border border-warning-border bg-warning-soft px-1.5 py-0.5 font-mono text-[11px] font-medium leading-none tracking-wider text-warning-muted"
          >
            DEV
          </span>
        {/if}
        <a
          href={GITHUB_REPO_URL}
          target="_blank"
          rel="noopener noreferrer"
          aria-label={`GitHub 仓库（v${meta.version ?? APP_VERSION}）`}
          class="num surface-transition focus-ring inline-flex items-center justify-end font-mono text-xs underline-offset-4 pointer-coarse:min-h-11 pointer-coarse:min-w-11 hover:text-foreground hover:underline"
        >
          {`v${meta.version ?? APP_VERSION}`}
        </a>
      </div>
    </div>
  </footer>

  <div
    aria-hidden="true"
    class="pointer-events-none fixed inset-x-0 bottom-0 z-[299] h-[calc(6rem+var(--mobile-nav-bottom))] bg-linear-to-t from-background via-background/55 to-transparent md:hidden"
  ></div>
  <nav
    aria-label="移动端主导航"
    class="mobile-nav fixed right-[max(1rem,env(safe-area-inset-right))] bottom-(--mobile-nav-bottom) left-[max(1rem,env(safe-area-inset-left))] z-[300] rounded-full border p-1 backdrop-blur-lg backdrop-saturate-125 md:hidden"
  >
    <div
      {@attach slidingIndicator()}
      class="relative grid grid-cols-3"
    >
      <span
        aria-hidden="true"
        class="almanac-indicator-pill pointer-events-none absolute rounded-full bg-(--mobile-nav-pill)"
      ></span>
      {#each MOBILE_NAV_ITEMS as item (item.id)}
        <button
          type="button"
          data-nav-tab
          onclick={() => handleMobileNavClick(item.id)}
          aria-current={activeSection === item.id ? "page" : undefined}
          class="surface-transition focus-ring-inset relative flex min-h-[52px] flex-col items-center justify-center gap-1 rounded-full font-display text-xs leading-tight font-medium aria-[current=page]:font-semibold"
        >
          <item.icon class="size-[22px] shrink-0" aria-hidden="true" />
          <span>{item.label}</span>
        </button>
      {/each}
    </div>
  </nav>
</div>

{#if bootstrap && QuickAddDialog}
  <QuickAddDialog
    bind:open={quickAddOpen}
    defaultDirection={activeSection === "transactions" && transactionFilters.filterDirection === "income" ? "income" : "expense"}
    categories={bootstrap.categories}
    accounts={bootstrap.accounts}
    onSaved={handleDataChanged}
  />
{/if}

<style>
  @media (30rem <= width < 48rem) and (height < 32rem) {
    nav.mobile-nav {
      margin-inline: auto;
      max-width: 26rem;
    }
    nav.mobile-nav button {
      min-height: 3rem;
      flex-direction: row;
      gap: var(--space-xs);
      font-size: var(--text-sm);
    }
  }

  /* Move the page in layers. Transforming their common parent would unpin the bottom bar. */
  @media (width < 48rem) {
    .app-shell > :is(header, div, nav) {
      transition: translate var(--dur-short) var(--ease-out);
    }

    .app-shell[data-drawer-open="true"] > :is(header, div, nav) {
      translate: var(--settings-drawer-width) 0;
      transition-duration: var(--dur-enter);
    }
  }
</style>
