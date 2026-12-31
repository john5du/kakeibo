<script lang="ts">
  import { MediaQuery } from "svelte/reactivity";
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

  // A sticky sidebar needs room for all eight controls below the masthead.
  const sidebar = new MediaQuery("(min-width: 48rem) and (min-height: 30rem)");
  const twoRows = new MediaQuery("(width < 40rem)");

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
      case "ArrowUp":
        if (!sidebar.current && !twoRows.current) return;
        next = index + (event.key === "ArrowDown" ? 1 : -1) * (sidebar.current ? 1 : 4);
        break;
      case "ArrowRight":
        if (sidebar.current) return;
        next = index + 1;
        break;
      case "ArrowLeft":
        if (sidebar.current) return;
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

<section>
  <h1 class="sr-only">设置</h1>

  <div class={["flex", sidebar.current ? "items-start gap-8 lg:gap-10" : "flex-col gap-4"]}>
    <!-- Two rows on phones keep all settings destinations in view. -->
    <div class={["min-w-0 shrink-0", sidebar.current && "sticky top-[calc(5rem+var(--dev-banner-h,0px)+env(safe-area-inset-top))] w-48 lg:w-56"]}>
      <div
        {@attach slidingIndicator()}
        role="tablist"
        aria-label="设置分组"
        aria-orientation={sidebar.current ? "vertical" : "horizontal"}
        class={["relative", sidebar.current
          ? "flex flex-col gap-1"
          : "grid grid-cols-4 gap-0.5 rounded-pill border border-border bg-surface-subtle p-0.5 sm:grid-cols-8"]}
      >
        <span
          aria-hidden="true"
          class="almanac-indicator-pill pointer-events-none absolute z-0 rounded-pill border border-border bg-sheet"
        >
          <span class={["absolute rounded-pill bg-primary-signal", sidebar.current ? "inset-y-2 left-0 w-[3px]" : "inset-x-3 bottom-0 h-[2px]"]}></span>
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
              "ui-control surface-transition focus-ring-inset relative z-10 flex min-w-0 items-center rounded-pill border border-transparent bg-transparent py-2 font-display text-sm",
              sidebar.current ? "min-h-10 gap-3 px-3.5 pointer-coarse:min-h-11" : "min-h-11 justify-center",
              activeTab === tab.id
                ? "font-semibold text-foreground"
                : "font-medium text-muted-foreground hover:bg-surface-subtle/70 hover:text-foreground"
            )}
          >
            {#if sidebar.current}
              <tab.icon class={["size-4 shrink-0", activeTab === tab.id && "text-primary-signal"]} aria-hidden="true" />
            {/if}
            <span>{tab.label}</span>
          </button>
        {/each}
      </div>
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
