import type { Config } from "tailwindcss";

const config: Config = {
  content: [
    "./index.html",
    "./src/**/*.{html,ts,svelte}"
  ],
  theme: {
    extend: {
      fontFamily: {
        display: ["var(--font-display)"],
        sans: ["var(--font-sans)"],
        body: ["var(--font-body)"],
        mono: ["var(--font-mono)"]
      },
      borderRadius: {
        card: "var(--radius-card)",
        pill: "var(--radius-pill)"
      },
      colors: {
        paper: {
          DEFAULT: "var(--color-paper)",
          2: "var(--color-paper-2)",
          3: "var(--color-paper-3)"
        },
        sheet: "var(--color-sheet)",
        "rule-2": "var(--color-rule-2)",
        "rule-strong": "var(--color-rule-strong)",
        selection: { DEFAULT: "var(--selection)", foreground: "var(--selection-foreground)" },
        border: "var(--border)",
        input: "var(--input)",
        ring: "var(--ring)",
        background: "var(--background)",
        foreground: "var(--foreground)",
        primary: {
          DEFAULT: "var(--primary)",
          hover: "var(--primary-hover)",
          pressed: "var(--primary-pressed)",
          foreground: "var(--primary-foreground)",
          signal: "var(--primary-signal)"
        },
        "muted-foreground": "var(--muted-foreground)",
        destructive: {
          DEFAULT: "var(--destructive)",
          foreground: "var(--destructive-foreground)",
          soft: "var(--destructive-soft)",
          border: "var(--destructive-border)",
          muted: "var(--destructive-muted)"
        },
        success: {
          DEFAULT: "var(--success)",
          soft: "var(--success-soft)",
          border: "var(--success-border)",
          muted: "var(--success-muted)"
        },
        warning: {
          DEFAULT: "var(--warning)",
          soft: "var(--warning-soft)",
          border: "var(--warning-border)",
          muted: "var(--warning-muted)"
        },
        info: {
          DEFAULT: "var(--info)",
          soft: "var(--info-soft)",
          border: "var(--info-border)",
          muted: "var(--info-muted)"
        },
        card: "var(--card)",
        popover: {
          DEFAULT: "var(--popover)",
          foreground: "var(--popover-foreground)"
        },
        "surface-subtle": "var(--surface-subtle)",
        "surface-strong": "var(--surface-strong)",
        "surface-hover": "var(--surface-hover)"
      }
    }
  },
  plugins: []
};

export default config;
