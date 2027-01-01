# Design: Kakeibo（家计簿）

The locked design system for Kakeibo. Every Hallmark run reads this first and all screens share it. Change it on purpose; this file is the rule.

## System
- Genre: editorial
- Shape of the app: app screen (sticky Almanac masthead with underline navigation and context-aware primary action, mobile bottom tab bar, ruled printed sheets on cool slate stock, stepped-down workbench wells, deep ink specimen bands)
- Theme: Almanac (deal 3/3, seed `personal-household-ledger-yearly-3ca7·0a570326·2026-12-29·r0`)
- Axes: `mid/grotesk-sans/chromatic-magenta` · posture: restrained · modes: light+dark (`system` follows OS, synced via `.dark` and `[data-mode]`)

## Tokens
`frontend/src/tokens.css` is the source of truth, paired with `frontend/src/base.css`, `frontend/src/app.css`, and `frontend/tailwind.config.ts`. The light roles (dark mode re-derives lightness and chroma while holding hues 245° and 350° constant, lifting `--color-accent-signal` to `L=72%` for >= 5:1 contrast on dark sheets and selections, with shadows off in both modes):

```css
:root {
  --color-paper: oklch(84% 0.012 245);    --color-paper-2: oklch(81% 0.012 245);  --color-paper-3: oklch(77% 0.012 245);
  --color-sheet: oklch(93.5% 0.008 245);  --color-ink: oklch(16% 0.020 245);      --color-ink-2: oklch(24% 0.018 245);
  --color-muted: oklch(38% 0.016 245);    --color-rule: oklch(73% 0.013 240);     --color-rule-2: oklch(32% 0.018 240);
  --color-accent: oklch(45% 0.180 350);   --color-accent-2: oklch(37% 0.160 350); --color-accent-ink: oklch(97% 0.006 245);
  --color-accent-signal: oklch(45% 0.180 350); --color-focus: oklch(46% 0.190 350);
  --font-display: "Hanken Grotesk", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", ui-sans-serif, system-ui, sans-serif;
  --font-body: "Newsreader", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", ui-serif, Georgia, serif;
  --font-outlier: "IBM Plex Mono", ui-monospace, SFMono-Regular, monospace;
  --radius-card: 8px; --radius-pill: 6px; --rule-hair: 1px; --rule-bar: 2px;
  --shadow-card: none; --shadow-menu: none; --shadow-dialog: none;
}
```

- Financial semantics and category presets (`--chart-swatch-1` to `--chart-swatch-8`) stay on muted printed sea-chart OKLCH registers (no hot pink, no violet, no Tailwind default hexes).
- `Hanken Grotesk` sets headings, nav links, tabs, and buttons; `Newsreader` sets body copy, labels, badges, captions, and table heads at `--text-sm` (`14px`); `IBM Plex Mono` with `tabular-nums` sets numerals, currencies, dates/times, and code only.

## Controls
- Primary: filled chart magenta (`--color-accent` / `--color-accent-ink`), `6px` radius, `36px` (`40px` at `lg+`), one filled primary per desktop screen. Mobile keeps a circular quick-add button at the top right across views.
- Secondary: `1px` ink hairline outline (`outline`) or `--color-paper-2` tinted button (`secondary`), aligned heights beside adjacent inputs; coarse-pointer hit target minimum `44px` (`2.75rem`), mobile tab targets `48px`.
- Cards, charts, standalone wells, dialogs and menus use an `8px` outer radius (`--radius-card`). Bottom sheets round only the top corners. Table cells, calendar days and internal dividers stay square.
- Cards, chart frames and standalone wells use the same `1px` border (`--color-rule`) on all four sides. Keep the `2px` rules on desktop navigation and major table dividers.
- Buttons, inputs, select triggers, segmented controls and toasts use a `6px` radius (`--radius-pill`). Keep the `1px`/`2px` ink rules, zero drop shadows and instant inset `:focus-visible` outline (`2px solid var(--color-focus)`).

## Mobile navigation and dialogs
- Below `48rem`, use the page background for the sticky masthead with no bottom rule. Center the app icon and period or page title between circular `44px` controls.
- The left menu opens a settings drawer covering 75% of the viewport up to `22rem`. Shift the masthead, workspace and floating navigation together. Keep theme and sign-out actions below the scrollable list of settings.
- Float the three main tabs in a translucent capsule clear of the home indicator (`--mobile-nav-bottom`, ~`21px` on a `34px` inset and `12px` without one). Use rose text and icons on a neutral sliding pill, white in light mode and near-black in dark mode. The top-left menu and back buttons share this palette. Keep in-page segmented controls at the standard `6px` radius.
- Use one circular close control in the upper right of each dialog. Reserve the footer for a single action, full width on phones. Read-only sheets omit the footer.

## Motion
- Character: still; state changes only (`--dur-micro: 120ms`, `--dur-short: 220ms`, `prefers-reduced-motion: reduce` respected). No decorative page reveals, no bounce, no chart area gradients.

## Exports
`frontend/src/tokens.css`, `frontend/src/base.css`, `frontend/src/app.css`, and `frontend/tailwind.config.ts`.
