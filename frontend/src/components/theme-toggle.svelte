<script lang="ts">
  import { Monitor, Moon, Sun } from "@lucide/svelte";

  import { Button } from "@/components/ui/button";
  import { useTheme, type ThemePreference } from "@/lib/theme";

  let { showLabel = false }: { showLabel?: boolean } = $props();

  const theme = useTheme();
  const themes = {
    system: { label: "跟随系统", icon: Monitor, next: "light" },
    light: { label: "浅色", icon: Sun, next: "dark" },
    dark: { label: "深色", icon: Moon, next: "system" }
  } as const satisfies Record<ThemePreference, { label: string; icon: typeof Sun; next: ThemePreference }>;
  const current = $derived(themes[theme.theme]);
</script>

<Button
  type="button"
  variant="ghost"
  size={showLabel ? "sm" : "icon-sm"}
  onclick={() => theme.setTheme(current.next)}
  aria-label={`切换主题：当前${current.label}`}
  title={`当前主题：${current.label}`}
  class={showLabel
    ? "h-9 gap-1.5 px-2.5 text-sm text-muted-foreground hover:text-foreground"
    : "text-muted-foreground hover:text-foreground"}
>
  <current.icon class="size-4" aria-hidden="true" />
  {#if showLabel}<span class="hidden sm:inline">{current.label}</span>{/if}
</Button>
