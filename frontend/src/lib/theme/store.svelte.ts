export type ThemePreference = "system" | "light" | "dark";
type ResolvedTheme = "light" | "dark";

const STORAGE_KEY = "kakeibo:theme";

function isThemePreference(value: string | null | undefined): value is ThemePreference {
  return value === "system" || value === "light" || value === "dark";
}

function getSystemTheme(): ResolvedTheme {
  if (typeof window === "undefined" || !window.matchMedia) {
    return "dark";
  }
  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

function resolveTheme(theme: ThemePreference): ResolvedTheme {
  return theme === "system" ? getSystemTheme() : theme;
}

// The mobile masthead shares the paper background. Desktop uses the sheet color.
const MOBILE_THEME_COLORS: Record<ResolvedTheme, string> = {
  light: "#c4ccd2",
  dark: "#070d12"
};
const mobileQuery = typeof window !== "undefined" ? window.matchMedia?.("(width < 48rem)") : undefined;

const THEME_COLORS: Record<ResolvedTheme, string> = {
  light: "#e5eaef",
  dark: "#11181e"
};

function applyResolvedTheme(resolved: ResolvedTheme) {
  if (typeof document === "undefined") return;
  document.documentElement.classList.toggle("dark", resolved === "dark");
  document.documentElement.dataset.mode = resolved;
  const themeColorMeta = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  if (themeColorMeta) {
    themeColorMeta.content = (mobileQuery?.matches ? MOBILE_THEME_COLORS : THEME_COLORS)[resolved];
  }
}

function persistTheme(theme: ThemePreference) {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(STORAGE_KEY, theme);
  } catch {
    // Keep in-memory preference if storage is unavailable.
  }
  window.__kakeiboTheme = theme;
}

function readStoredTheme(): ThemePreference {
  if (typeof window === "undefined") {
    return "system";
  }
  const bootstrap = window.__kakeiboTheme;
  if (isThemePreference(bootstrap)) {
    return bootstrap;
  }
  try {
    const stored = window.localStorage.getItem(STORAGE_KEY);
    if (isThemePreference(stored)) {
      return stored;
    }
  } catch {
    return "system";
  }
  return "system";
}

export const THEME_LABELS: Record<ThemePreference, string> = {
  system: "跟随系统",
  light: "浅色",
  dark: "深色"
};

const NEXT_THEME: Record<ThemePreference, ThemePreference> = {
  system: "light",
  light: "dark",
  dark: "system"
};

class ThemeStore {
  theme = $state<ThemePreference>("system");

  constructor() {
    const stored = readStoredTheme();
    this.theme = stored;
    applyResolvedTheme(resolveTheme(stored));
    mobileQuery?.addEventListener("change", () => applyResolvedTheme(resolveTheme(this.theme)));

    if (typeof window !== "undefined" && window.matchMedia) {
      window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => {
        if (this.theme !== "system") return;
        applyResolvedTheme(getSystemTheme());
      });
    }
  }

  setTheme = (next: ThemePreference) => {
    persistTheme(next);
    this.theme = next;
    applyResolvedTheme(resolveTheme(next));
  };

  cycleTheme = () => {
    this.setTheme(NEXT_THEME[this.theme]);
  };
}

const themeStore = new ThemeStore();

export function useTheme() {
  return themeStore;
}
