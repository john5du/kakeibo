import { describe, expect, it } from "bun:test";

import {
  DEV_FAVICON_DATA_URL,
  formatBaseDocumentTitle,
  formatDocumentTitle,
  isDevEnvironment
} from "@/lib/environment";

describe("isDevEnvironment", () => {
  it("treats Vite dev mode as dev regardless of backend meta", () => {
    expect(isDevEnvironment(undefined, true)).toBe(true);
    expect(isDevEnvironment({ environment: "production" }, true)).toBe(true);
    expect(isDevEnvironment({ environment: "development" }, true)).toBe(true);
  });

  it("uses backend environment when Vite is in production build mode", () => {
    expect(isDevEnvironment(undefined, false)).toBe(false);
    expect(isDevEnvironment(null, false)).toBe(false);
    expect(isDevEnvironment({ environment: "production" }, false)).toBe(false);
    expect(isDevEnvironment({ environment: "development" }, false)).toBe(true);
  });
});

describe("document title formatting", () => {
  it("prefixes base title in dev mode only", () => {
    expect(formatBaseDocumentTitle(true)).toBe("[DEV] 家计簿 · Kakeibo");
    expect(formatBaseDocumentTitle(false)).toBe("家计簿 · Kakeibo");
  });

  it("prefixes page title and falls back when bookName is empty", () => {
    expect(formatDocumentTitle("2026 年 12 月", "我的账本", true)).toBe("[DEV] 2026 年 12 月 · 我的账本");
    expect(formatDocumentTitle("2026 年 12 月", "我的账本", false)).toBe("2026 年 12 月 · 我的账本");
    expect(formatDocumentTitle("设置", "   ", true)).toBe("[DEV] 设置 · 家计簿");
    expect(formatDocumentTitle("设置", undefined, false)).toBe("设置 · 家计簿");
  });
});

describe("DEV_FAVICON_DATA_URL", () => {
  it("is an encoded SVG data URI", () => {
    expect(DEV_FAVICON_DATA_URL.startsWith("data:image/svg+xml,")).toBe(true);
    expect(decodeURIComponent(DEV_FAVICON_DATA_URL)).toContain("#D97706");
  });
});
