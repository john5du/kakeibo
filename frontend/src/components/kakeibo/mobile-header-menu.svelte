<script lang="ts">
  import { MediaQuery } from "svelte/reactivity";
  import { Dialog } from "bits-ui";
  import { LogOut, Menu, Monitor, Moon, Sun } from "@lucide/svelte";

  import { SETTINGS_TABS } from "@/components/kakeibo/settings/settings-tabs";
  import DialogClose from "@/components/ui/dialog-close.svelte";
  import { buttonVariants } from "@/components/ui/button";
  import { THEME_LABELS, useTheme, type ThemePreference } from "@/lib/theme";
  import type { SettingsTab } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    open = $bindable(false),
    bookName,
    onHome,
    activeTab,
    authRequired,
    onOpenSettings,
    onSignOut
  }: {
    open?: boolean;
    bookName: string;
    onHome: () => void;
    activeTab?: SettingsTab;
    authRequired: boolean;
    onOpenSettings: (tab: SettingsTab) => void;
    onSignOut: () => void;
  } = $props();

  const theme = useTheme();
  const themeIcons = {
    system: Monitor,
    light: Sun,
    dark: Moon
  } as const satisfies Record<ThemePreference, typeof Sun>;
  const ThemeIcon = $derived(themeIcons[theme.theme]);
  const mobile = new MediaQuery("(width < 48rem)");
  let triggerEl = $state<HTMLElement | null>(null);
  let panel = $state<HTMLElement | null>(null);
  let swipeStart: Touch | undefined;

  $effect(() => {
    if (!mobile.current) open = false;
  });

  // Leave vertical scrolling, multi-touch and gestures in other dialogs alone.
  function startSwipe(event: TouchEvent) {
    swipeStart = undefined;
    if (!mobile.current || event.touches.length !== 1 || !(event.target instanceof Element)) return;
    const touch = event.touches[0];
    if (!open && (touch.clientX > 24 || !event.target.closest(".app-shell"))) return;
    swipeStart = touch;
  }

  function endSwipe(event: TouchEvent) {
    const start = swipeStart;
    swipeStart = undefined;
    if (!start || event.touches.length || !mobile.current) return;
    const dx = event.changedTouches[0].clientX - start.clientX;
    const dy = event.changedTouches[0].clientY - start.clientY;
    if (Math.abs(dx) < 48 || Math.abs(dx) < Math.abs(dy) * 1.5) return;
    open = dx > 0;
  }
</script>

<svelte:window ontouchstart={startSwipe} ontouchend={endSwipe} ontouchcancel={() => (swipeStart = undefined)} />

<Dialog.Root bind:open>
  <Dialog.Trigger
    bind:ref={triggerEl}
    type="button"
    aria-label="更多操作"
    title="打开设置菜单"
    data-current={Boolean(activeTab)}
    class={cn(
      buttonVariants({ variant: "outline", size: "icon-sm" }),
      "mobile-nav size-11 rounded-full md:hidden"
    )}
  >
    <Menu class="size-[22px]" aria-hidden="true" />
  </Dialog.Trigger>

  <Dialog.Portal>
    <Dialog.Overlay class="settings-drawer-scrim fixed inset-y-0 z-[400] w-screen bg-black/45 md:hidden" />
    <Dialog.Content
      bind:ref={panel}
      aria-describedby={undefined}
      onOpenAutoFocus={(event) => {
        event.preventDefault();
        panel?.focus({ preventScroll: true });
        panel?.querySelector("[aria-current=page]")?.scrollIntoView({ block: "nearest", behavior: "instant" });
      }}
      onCloseAutoFocus={(event) => {
        event.preventDefault();
        triggerEl?.focus({ preventScroll: true });
      }}
      class="settings-drawer fixed inset-y-0 left-0 z-[401] flex flex-col bg-background text-foreground outline-none md:hidden"
    >
      <Dialog.Title class="sr-only">设置导航</Dialog.Title>
      <div class="drawer-header flex shrink-0 items-start justify-between gap-2 pl-2">
        <button
          type="button"
          aria-label={`${bookName}，返回月度账本`}
          class="drawer-home focus-ring-inset flex min-w-0 flex-col items-start gap-3 rounded-pill text-left"
          onclick={() => {
            open = false;
            onHome();
          }}
        >
          <img src="/icon.svg" width={40} height={40} alt="" class="mt-0.5 rounded-pill outline outline-border" />
          <span class="line-clamp-2 font-display text-xl font-semibold [overflow-wrap:anywhere]">{bookName}</span>
        </button>
        <DialogClose inline />
      </div>

      <nav aria-label="设置分组" class="min-h-0 flex-1 overflow-y-auto overscroll-contain pb-3">
        {#each SETTINGS_TABS as tab (tab.id)}
          <button
            type="button"
            aria-current={activeTab === tab.id ? "page" : undefined}
            class={cn(
              "drawer-item focus-ring-inset surface-transition text-[17px] font-semibold",
              activeTab === tab.id ? "bg-selection text-primary-signal" : "hover:bg-surface-hover"
            )}
            onclick={() => {
              open = false;
              onOpenSettings(tab.id);
            }}
          >
            <tab.icon class="size-6 shrink-0" aria-hidden="true" />
            {tab.label}
          </button>
        {/each}
      </nav>

      <div class="drawer-footer shrink-0">
        <button
          type="button"
          onclick={theme.cycleTheme}
          class="drawer-item focus-ring-inset surface-transition font-medium hover:bg-surface-hover"
        >
          <ThemeIcon class="size-[21px] shrink-0" aria-hidden="true" />
          <span>切换主题</span>
          <span class="ml-auto font-body text-[13px] text-muted-foreground">{THEME_LABELS[theme.theme]}</span>
        </button>
        {#if authRequired}
          <button
            type="button"
            onclick={() => {
              open = false;
              onSignOut();
            }}
            class="drawer-item focus-ring-inset surface-transition font-medium hover:bg-destructive-soft hover:text-destructive-muted"
          >
            <LogOut class="size-[21px] shrink-0" aria-hidden="true" />
            退出登录
          </button>
        {/if}
      </div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  :global(.settings-drawer) {
    --inset: clamp(1rem, 5vw, 1.5rem);
    width: var(--settings-drawer-width);
    padding: calc(env(safe-area-inset-top) + clamp(1rem, 4dvh, 2.75rem)) var(--inset)
      max(0.75rem, env(safe-area-inset-bottom)) max(var(--inset), env(safe-area-inset-left));
  }

  .drawer-header {
    margin-bottom: clamp(1rem, 3.5dvh, 2.25rem);
  }

  @media (height < 40rem) {
    :global(.settings-drawer) {
      padding-top: calc(env(safe-area-inset-top) + 0.75rem);
    }

    .drawer-header {
      margin-bottom: 0.75rem;
    }

    .drawer-home {
      min-height: 2.75rem;
      flex-direction: row;
      align-items: center;
    }

    .drawer-home img {
      width: 2rem;
      height: 2rem;
      margin: 0;
    }

    .drawer-home span {
      font-size: 1.125rem;
    }
  }

  .drawer-item {
    display: flex;
    align-items: center;
    width: 100%;
    min-height: clamp(2.75rem, 6.4dvh, 3.5rem);
    gap: clamp(0.875rem, 5vw, 1.5rem);
    padding: 0.5rem;
    border-radius: var(--radius-card);
    font-family: var(--font-display);
  }

  .drawer-footer {
    padding-top: 0.625rem;
    border-top: 1px solid var(--border);
  }

  .drawer-footer .drawer-item {
    min-height: clamp(2.75rem, 5.8dvh, 3.125rem);
    font-size: var(--text-md);
  }

  @media (30rem <= width < 48rem) and (height < 32rem) {
    :global(.settings-drawer) {
      --inset: var(--space-md);
      padding-top: calc(env(safe-area-inset-top) + var(--space-xs));
      padding-bottom: max(var(--space-xs), env(safe-area-inset-bottom));
    }
    .drawer-header { margin-bottom: var(--space-2xs); }
    nav {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      align-content: start;
      padding-bottom: var(--space-2xs);
    }
    .drawer-footer {
      display: grid;
      grid-template-columns: 1fr auto;
      column-gap: var(--space-sm);
      padding-top: var(--space-2xs);
    }
    .drawer-item, .drawer-footer .drawer-item {
      gap: var(--space-xs);
      font-size: var(--text-sm);
    }
    .drawer-item :global(svg) { width: 1.25rem; height: 1.25rem; }
  }

  :global(.settings-drawer-scrim) {
    left: var(--settings-drawer-width);
    border-radius: clamp(1.75rem, 10vw, 3rem) 0 0 clamp(1.75rem, 10vw, 3rem);
    border-left: 1px solid var(--border);
    box-shadow: -3rem 0 var(--background);
  }

  :global(.dark .settings-drawer-scrim) {
    background-color: color-mix(in oklab, var(--color-sheet) 55%, transparent);
  }

  :global(.settings-drawer[data-state="open"]),
  :global(.settings-drawer-scrim[data-state="open"]) {
    animation: drawer-in var(--dur-enter) var(--ease-out) both;
  }

  :global(.settings-drawer[data-state="closed"]),
  :global(.settings-drawer-scrim[data-state="closed"]) {
    animation: drawer-out var(--dur-short) var(--ease-out) both;
  }

  @keyframes drawer-in {
    from { transform: translateX(calc(-1 * var(--settings-drawer-width))); }
    to { transform: translateX(0); }
  }

  @keyframes drawer-out {
    from { transform: translateX(0); }
    to { transform: translateX(calc(-1 * var(--settings-drawer-width))); }
  }
</style>
