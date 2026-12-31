<script lang="ts">
  import { DropdownMenu as DropdownMenuPrimitive } from "bits-ui";
  import { Check, Ellipsis, LogOut, Monitor, Moon, Settings, Sun } from "@lucide/svelte";

  import { buttonVariants } from "@/components/ui/button";
  import { THEME_LABELS, useTheme, type ThemePreference } from "@/lib/theme";
  import { cn } from "@/lib/utils";

  let {
    settingsActive = false,
    authRequired,
    onOpenSettings,
    onSignOut
  }: {
    settingsActive?: boolean;
    authRequired: boolean;
    onOpenSettings: () => void;
    onSignOut: () => void;
  } = $props();

  const theme = useTheme();
  const themeIcons = {
    system: Monitor,
    light: Sun,
    dark: Moon
  } as const satisfies Record<ThemePreference, typeof Sun>;

  const ThemeIcon = $derived(themeIcons[theme.theme]);
  const themeLabel = $derived(THEME_LABELS[theme.theme]);

  let open = $state(false);
  let triggerEl = $state<HTMLElement | null>(null);

  function handleCloseAutoFocus(event: Event) {
    // Prevent bits-ui's default trigger.focus() from scrolling the page to clear
    // html { scroll-padding-top } when the trigger sits inside the sticky header.
    event.preventDefault();
    if (triggerEl?.isConnected) {
      triggerEl.focus({ preventScroll: true });
    }
  }

  $effect(() => {
    if (!open || typeof window === "undefined" || !window.matchMedia) return;
    const desktopQuery = window.matchMedia("(min-width: 768px)");
    const closeOnDesktop = (event: MediaQueryListEvent | MediaQueryList) => {
      if (event.matches) {
        open = false;
      }
    };
    closeOnDesktop(desktopQuery);
    desktopQuery.addEventListener("change", closeOnDesktop);
    return () => desktopQuery.removeEventListener("change", closeOnDesktop);
  });
</script>

<DropdownMenuPrimitive.Root bind:open>
  <DropdownMenuPrimitive.Trigger
    bind:ref={triggerEl}
    type="button"
    aria-label="更多操作"
    title="更多操作"
    class={cn(
      buttonVariants({ variant: "ghost", size: "icon-sm" }),
      "relative md:hidden data-[state=open]:bg-surface-subtle data-[state=open]:text-foreground",
      settingsActive
        ? "text-primary-signal hover:text-primary-signal"
        : "text-muted-foreground hover:text-foreground"
    )}
  >
    <Ellipsis class="size-4" aria-hidden="true" />
    {#if settingsActive}
      <span class="pointer-events-none absolute top-2 right-2 size-1.5 rounded-pill bg-primary-signal" aria-hidden="true"></span>
    {/if}
  </DropdownMenuPrimitive.Trigger>

  <DropdownMenuPrimitive.Portal>
    <DropdownMenuPrimitive.Content
      align="end"
      sideOffset={6}
      collisionPadding={12}
      onCloseAutoFocus={handleCloseAutoFocus}
      class="z-[460] min-w-[12rem] overflow-hidden rounded-none border-2 border-rule-strong bg-popover p-1 text-popover-foreground data-[state=open]:animate-fade-in-fast data-[state=closed]:animate-fade-out-fast md:hidden"
    >
      <DropdownMenuPrimitive.Item
        textValue="设置"
        onSelect={onOpenSettings}
        class={cn(
          "relative flex min-h-10 w-full cursor-pointer select-none items-center gap-2.5 rounded-none px-3 py-2 font-display text-sm font-medium outline-none pointer-coarse:min-h-11 focus:bg-surface-hover focus:text-foreground data-[highlighted]:bg-surface-hover data-[highlighted]:text-foreground",
          settingsActive && "bg-selection text-selection-foreground"
        )}
      >
        <Settings
          class={cn("size-4 shrink-0", settingsActive ? "text-primary-signal" : "text-muted-foreground")}
          aria-hidden="true"
        />
        <span>设置</span>
        {#if settingsActive}
          <Check class="ml-auto size-4 shrink-0 text-primary-signal" aria-hidden="true" />
        {/if}
      </DropdownMenuPrimitive.Item>

      <DropdownMenuPrimitive.Item
        textValue={`切换主题：当前${themeLabel}`}
        closeOnSelect={false}
        onSelect={theme.cycleTheme}
        class="relative flex min-h-10 w-full cursor-pointer select-none items-center gap-2.5 rounded-none px-3 py-2 font-display text-sm font-medium outline-none pointer-coarse:min-h-11 focus:bg-surface-hover focus:text-foreground data-[highlighted]:bg-surface-hover data-[highlighted]:text-foreground"
      >
        <ThemeIcon class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        <span>切换主题</span>
        <span class="ml-auto font-body text-xs text-muted-foreground">{themeLabel}</span>
      </DropdownMenuPrimitive.Item>

      {#if authRequired}
        <DropdownMenuPrimitive.Separator class="my-1 h-px bg-border" />
        <DropdownMenuPrimitive.Item
          textValue="退出登录"
          onSelect={onSignOut}
          class="relative flex min-h-10 w-full cursor-pointer select-none items-center gap-2.5 rounded-none px-3 py-2 font-display text-sm font-medium text-destructive-muted outline-none pointer-coarse:min-h-11 focus:bg-destructive-soft focus:text-destructive-muted data-[highlighted]:bg-destructive-soft data-[highlighted]:text-destructive-muted"
        >
          <LogOut class="size-4 shrink-0" aria-hidden="true" />
          <span>退出登录</span>
        </DropdownMenuPrimitive.Item>
      {/if}
    </DropdownMenuPrimitive.Content>
  </DropdownMenuPrimitive.Portal>
</DropdownMenuPrimitive.Root>
