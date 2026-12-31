import type { AuthVerifyResponse } from "@/lib/types";

const DEV_FAVICON_SVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128" fill="none">
  <rect width="128" height="128" fill="#D97706"/>
  <rect x="26" y="20" width="76" height="88" stroke="#1C2530" stroke-width="6"/>
  <path d="M26 38H102" stroke="#1C2530" stroke-width="6"/>
  <path d="M40 58H88M40 76H70" stroke="#1C2530" stroke-width="5.5"/>
  <rect x="76" y="78" width="14" height="14" fill="#FEF3C7"/>
</svg>`;

export const DEV_FAVICON_DATA_URL = `data:image/svg+xml,${encodeURIComponent(DEV_FAVICON_SVG)}`;

export function isDevEnvironment(
  meta?: Pick<AuthVerifyResponse, "environment"> | null,
  viteDev: boolean = import.meta.env.DEV
): boolean {
  return Boolean(viteDev) || (meta?.environment !== undefined && meta.environment !== "production");
}

export function formatBaseDocumentTitle(isDev: boolean): string {
  return isDev ? "[DEV] 家计簿 · Kakeibo" : "家计簿 · Kakeibo";
}

export function formatDocumentTitle(
  pageTitle: string,
  bookName: string | undefined,
  isDev: boolean
): string {
  const name = bookName?.trim() || "家计簿";
  return isDev ? `[DEV] ${pageTitle} · ${name}` : `${pageTitle} · ${name}`;
}

export function syncDocumentFavicon(isDev: boolean): void {
  if (typeof document === "undefined") return;
  const href = isDev ? DEV_FAVICON_DATA_URL : "/favicon.svg";
  const links = document.querySelectorAll<HTMLLinkElement>(
    'link[rel="icon"], link[rel="shortcut icon"]'
  );
  for (const link of links) {
    if (link.getAttribute("href") !== href) {
      link.setAttribute("href", href);
    }
  }
}

export function syncDocumentDevOffset(isDev: boolean): void {
  if (typeof document === "undefined") return;
  document.documentElement.style.setProperty("--dev-banner-h", isDev ? "1.75rem" : "0px");
}
