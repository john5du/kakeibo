<script lang="ts">
  import { Monitor, Moon, Sun } from "@lucide/svelte";

  import { Button } from "@/components/ui/button";
  import { THEME_LABELS, useTheme, type ThemePreference } from "@/lib/theme";

  let { showLabel = false }: { showLabel?: boolean } = $props();

  const theme = useTheme();
  const icons = {
    system: Monitor,
    light: Sun,
    dark: Moon
  } as const satisfies Record<ThemePreference, typeof Sun>;
  const Icon = $derived(icons[theme.theme]);
  const label = $derived(THEME_LABELS[theme.theme]);
</script>

<Button
  type="button"
  variant="ghost"
  size={showLabel ? "sm" : "icon-sm"}
  onclick={theme.cycleTheme}
  aria-label={`切换主题：当前${label}`}
  title={`当前主题：${label}`}
  class={showLabel
    ? "h-9 gap-1.5 px-2.5 text-sm text-muted-foreground hover:text-foreground"
    : "text-muted-foreground hover:text-foreground"}
>
  <Icon class="size-4" aria-hidden="true" />
  {#if showLabel}<span class="hidden sm:inline">{label}</span>{/if}
</Button>
