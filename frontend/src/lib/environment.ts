import type { AuthVerifyResponse } from "@/lib/types";

const DEV_FAVICON_SVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16">
  <rect width="16" height="16" rx="3.5" fill="#D97706"/>
  <path fill="#1C2530" fill-rule="evenodd" d="M3 2H13V9H12V5H4V13H8V14H3Z M4 3V4H12V3Z"/>
  <path fill="#1C2530" d="M5 6H11V7H5Z M5 8H9V9H5Z M5 10H8V11H5Z"/>
  <rect x="9" y="10" width="4" height="4" fill="#FEF3C7"/>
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
