import { describe, expect, it } from "bun:test";

import {
  DEFAULT_STATIC_PRECACHE_URLS,
  generateServiceWorkerSource,
  normalizePrecacheUrls
} from "./sw-builder";

describe("PWA service worker builder", () => {
  it("normalizes precache URLs and excludes maps, sw.js, and shortcuts", () => {
    const urls = normalizePrecacheUrls([
      "assets/index-abc123.js",
      "/assets/index-def456.css",
      "assets/index-abc123.js.map",
      "sw.js",
      "shortcuts/kakeibo-auto-record.shortcut",
      "index.html"
    ]);

    for (const staticUrl of DEFAULT_STATIC_PRECACHE_URLS) {
      expect(urls).toContain(staticUrl);
    }
    expect(urls).toContain("/assets/index-abc123.js");
    expect(urls).toContain("/assets/index-def456.css");
    expect(urls).not.toContain("/assets/index-abc123.js.map");
    expect(urls).not.toContain("/sw.js");
    expect(urls).not.toContain("/shortcuts/kakeibo-auto-record.shortcut");
  });

  it("generates deterministic SW source that bypasses API and shortcut routes", () => {
    const swA = generateServiceWorkerSource({
      assetPaths: ["assets/main-111.js", "assets/style-222.css"],
      fingerprintSeed: "seed-v1"
    });
    const swB = generateServiceWorkerSource({
      assetPaths: ["assets/main-111.js", "assets/style-222.css"],
      fingerprintSeed: "seed-v2"
    });

    expect(swA).toContain('const CACHE_PREFIX = "kakeibo-shell-";');
    expect(swA).toContain('"/assets/main-111.js"');
    expect(swA).toContain('"/manifest.webmanifest"');
    expect(swA).toContain('pathname.startsWith("/api/")');
    expect(swA).toContain('pathname.startsWith("/shortcuts/")');
    expect(swA).toContain('pathname === "/sw.js"');
    expect(swA).toContain('event.data.type === "SKIP_WAITING"');
    expect(swA).toContain("当前处于离线状态");

    const cacheA = swA.match(/const CACHE_NAME = "([^"]+)";/)?.[1];
    const cacheB = swB.match(/const CACHE_NAME = "([^"]+)";/)?.[1];
    expect(cacheA).toBeTruthy();
    expect(cacheB).toBeTruthy();
    expect(cacheA).not.toBe(cacheB);
  });
});
