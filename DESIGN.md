# Design: Kakeibo（家计簿）

The locked design system for Kakeibo, aligned with [subtitle-ui](https://github.com/john5du/subtitle-ui/blob/main/DESIGN.md).

## System
- Genre: modern-minimal
- Shape: app screen (fused desktop top bar + mobile bottom tab bar; ruled financial ledger, KPI cards, compact filter bars, modal workflows)
- Theme: monochrome graphite (dark) + crisp cool-neutral paper (light), Geist Sans + Geist Mono with tabular numerals
- Modes: light + dark (`system` follows OS; synced via `.dark` and `data-mode`)
- Financial accents: restrained semantic tokens (`--success` for income/positive surplus, `--destructive` for expense/deficit, `--warning` for ongoing trips or drift alerts, `--info` for foreign currency and settlement badges)

## Tokens
`frontend/src/tokens.css` is the source of truth, paired with `frontend/src/base.css`, `frontend/src/app.css`, and `frontend/tailwind.config.ts`.
- All currency figures and numeric columns use `tabular-nums` (`.num` / `font-mono`).
- Controls follow `36px` (`40px` at `lg+`) heights, `8px` input radius, pill buttons and badges, and `44px` minimum mobile bottom navigation targets.
- Motion stays state-only (`120ms` micro, `220ms` base, `prefers-reduced-motion: reduce` respected).
