<script lang="ts">
  import {
    ArrowLeftRight,
    CalendarClock,
    Download,
    History,
    Layers,
    SlidersHorizontal,
    Smartphone,
    Wallet
  } from "@lucide/svelte";

  import SettingsAccountsPanel from "@/components/kakeibo/settings/settings-accounts-panel.svelte";
  import SettingsCategoriesPanel from "@/components/kakeibo/settings/settings-categories-panel.svelte";
  import SettingsExportPanel from "@/components/kakeibo/settings/settings-export-panel.svelte";
  import SettingsGeneralPanel from "@/components/kakeibo/settings/settings-general-panel.svelte";
  import SettingsOfframpPanel from "@/components/kakeibo/settings/settings-offramp-panel.svelte";
  import SettingsShortcutsPanel from "@/components/kakeibo/settings/settings-shortcuts-panel.svelte";
  import OperationLogsPanel from "@/components/kakeibo/views/operation-logs-panel.svelte";
  import RecurringRulesPanel from "@/components/kakeibo/views/recurring-rules-panel.svelte";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import type {
    Account,
    AuthVerifyResponse,
    Category,
    LedgerSettings,
    SettingsTab
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    activeTab = $bindable<SettingsTab>("general"),
    settings,
    categories,
    accounts,
    availableYears = [],
    refreshSignal = 0,
    meta,
    authRequired = false,
    onSignOut,
    onBootstrapChanged
  }: {
    activeTab?: SettingsTab;
    settings: LedgerSettings;
    categories: Category[];
    accounts: Account[];
    availableYears?: number[];
    refreshSignal?: number;
    meta?: AuthVerifyResponse;
    authRequired?: boolean;
    onSignOut?: () => void;
    onBootstrapChanged: () => Promise<void> | void;
  } = $props();

  // --- Layout Orientation State ---
  let isDesktopNav = $state(
    typeof window !== "undefined" && window.matchMedia
      ? window.matchMedia("(min-width: 48rem)").matches
      : true
  );
  let tablistEl = $state<HTMLDivElement | null>(null);
  let tabFadeLeft = $state(false);
  let tabFadeRight = $state(false);

  function updateTabFades() {
    if (!tablistEl || isDesktopNav) {
      tabFadeLeft = false;
      tabFadeRight = false;
      return;
    }
    tabFadeLeft = tablistEl.scrollLeft > 2;
    tabFadeRight = tablistEl.scrollLeft + tablistEl.clientWidth < tablistEl.scrollWidth - 2;
  }

  $effect(() => {
    if (typeof window === "undefined" || !window.matchMedia) return;
    const mq = window.matchMedia("(min-width: 48rem)");
    isDesktopNav = mq.matches;
    const onChange = (event: MediaQueryListEvent) => {
      isDesktopNav = event.matches;
      updateTabFades();
    };
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  });

  $effect(() => {
    const id = `settings-tab-${activeTab}`;
    if (isDesktopNav || typeof document === "undefined") return;
    document.getElementById(id)?.scrollIntoView({ inline: "center", block: "nearest", behavior: "smooth" });
    updateTabFades();
  });

  $effect(() => {
    if (!tablistEl || isDesktopNav || typeof ResizeObserver === "undefined") return;
    updateTabFades();
    const ro = new ResizeObserver(updateTabFades);
    ro.observe(tablistEl);
    return () => ro.disconnect();
  });

  const TABS = [
    { id: "general", label: "通用设置", icon: SlidersHorizontal },
    { id: "categories", label: "分类管理", icon: Layers },
    { id: "accounts", label: "账户管理", icon: Wallet },
    { id: "recurring", label: "自动记账", icon: CalendarClock },
    { id: "offramp", label: "出金设置", icon: ArrowLeftRight },
    { id: "shortcuts", label: "快捷指令", icon: Smartphone },
    { id: "logs", label: "操作日志", icon: History },
    { id: "export", label: "数据导出", icon: Download }
  ] as const satisfies readonly { id: SettingsTab; label: string; icon: typeof SlidersHorizontal }[];

  function handleTabKey(event: KeyboardEvent, index: number) {
    let next: number;
    switch (event.key) {
      case "ArrowDown":
        if (!isDesktopNav) return;
        next = index + 1;
        break;
      case "ArrowUp":
        if (!isDesktopNav) return;
        next = index - 1;
        break;
      case "ArrowRight":
        if (isDesktopNav) return;
        next = index + 1;
        break;
      case "ArrowLeft":
        if (isDesktopNav) return;
        next = index - 1;
        break;
      case "Home":
        next = 0;
        break;
      case "End":
        next = TABS.length - 1;
        break;
      default:
        return;
    }
    event.preventDefault();
    activeTab = TABS[(next + TABS.length) % TABS.length].id;
    document.getElementById(`settings-tab-${activeTab}`)?.focus();
  }
</script>

<section class="space-y-3 md:space-y-0">
  <h1 class="text-xl md:sr-only">设置</h1>

  <div class="flex flex-col gap-5 md:flex-row md:items-start md:gap-8 lg:gap-10">
    <!-- Left Navigation Sidebar (horizontal scroll strip on mobile, sticky rail on desktop) -->
    <div class="relative min-w-0 shrink-0 border-b border-border pb-2 md:sticky md:top-[calc(5rem+var(--dev-banner-h,0px))] md:w-48 md:border-b-0 md:pb-0 lg:w-56">
      <div
        bind:this={tablistEl}
        onscroll={updateTabFades}
        {@attach slidingIndicator()}
        role="tablist"
        aria-label="设置分组"
        aria-orientation={isDesktopNav ? "vertical" : "horizontal"}
        class="relative flex items-center gap-1 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden md:flex-col md:items-stretch md:gap-1 md:overflow-visible"
      >
        <span
          aria-hidden="true"
          class="almanac-indicator-pill pointer-events-none absolute z-0 rounded-pill border border-border bg-sheet"
        >
          <span class="absolute inset-x-3 bottom-0 h-[2px] rounded-pill bg-primary-signal md:inset-x-auto md:inset-y-2 md:bottom-auto md:left-0 md:h-auto md:w-[3px]"></span>
        </span>
        {#each TABS as tab, index (tab.id)}
          <button
            type="button"
            role="tab"
            id={`settings-tab-${tab.id}`}
            aria-controls="settings-panel"
            tabindex={activeTab === tab.id ? 0 : -1}
            onkeydown={(event) => handleTabKey(event, index)}
            aria-selected={activeTab === tab.id}
            onclick={() => (activeTab = tab.id)}
            class={cn(
              "ui-control surface-transition focus-ring-inset relative z-10 flex min-h-10 shrink-0 items-center gap-2.5 whitespace-nowrap rounded-pill border border-transparent bg-transparent px-3.5 py-2 font-display text-sm md:w-full md:justify-start md:gap-3",
              activeTab === tab.id
                ? "font-semibold text-foreground"
                : "font-medium text-muted-foreground hover:bg-surface-subtle/70 hover:text-foreground"
            )}
          >
            <tab.icon
              class={cn(
                "size-4 shrink-0",
                activeTab === tab.id ? "text-primary-signal" : "text-muted-foreground"
              )}
              aria-hidden="true"
            />
            <span>{tab.label}</span>
          </button>
        {/each}
      </div>
      {#if tabFadeLeft}
        <span
          aria-hidden="true"
          class="pointer-events-none absolute inset-y-0 left-0 w-6 bg-gradient-to-r from-background to-transparent md:hidden"
        ></span>
      {/if}
      {#if tabFadeRight}
        <span
          aria-hidden="true"
          class="pointer-events-none absolute inset-y-0 right-0 w-6 bg-gradient-to-l from-background to-transparent md:hidden"
        ></span>
      {/if}
    </div>

    <!-- Right Content Panel -->
    <div id="settings-panel" role="tabpanel" aria-labelledby={`settings-tab-${activeTab}`} class="min-w-0 flex-1">
      {#key activeTab}
        <div class="almanac-enter">
          {#if activeTab === "general"}
            <SettingsGeneralPanel
              {settings}
              {categories}
              {accounts}
              {meta}
              {authRequired}
              {onSignOut}
              {onBootstrapChanged}
            />
          {:else if activeTab === "categories"}
            <SettingsCategoriesPanel {categories} {onBootstrapChanged} />
          {:else if activeTab === "accounts"}
            <SettingsAccountsPanel {accounts} {onBootstrapChanged} />
          {:else if activeTab === "recurring"}
            <RecurringRulesPanel {categories} {accounts} />
          {:else if activeTab === "offramp"}
            <SettingsOfframpPanel {accounts} {refreshSignal} />
          {:else if activeTab === "shortcuts"}
            <SettingsShortcutsPanel />
          {:else if activeTab === "logs"}
            <OperationLogsPanel {refreshSignal} />
          {:else if activeTab === "export"}
            <SettingsExportPanel {availableYears} />
          {/if}
        </div>
      {/key}
    </div>
  </div>
</section>
