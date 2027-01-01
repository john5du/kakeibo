import { createHash } from "node:crypto";

export const DEFAULT_STATIC_PRECACHE_URLS = [
  "/",
  "/index.html",
  "/manifest.webmanifest",
  "/favicon.svg",
  "/icon.svg",
  "/apple-touch-icon.png",
  "/pwa-192x192.png",
  "/pwa-512x512.png",
  "/pwa-maskable-512x512.png"
] as const;

export interface ServiceWorkerBuildInput {
  assetPaths: string[];
  fingerprintSeed: string;
}

export function normalizePrecacheUrls(assetPaths: string[]): string[] {
  const seen = new Set<string>(DEFAULT_STATIC_PRECACHE_URLS);
  for (const raw of assetPaths) {
    const clean = raw.replace(/^\/+/, "");
    if (!clean || clean.endsWith(".map") || clean === "sw.js") continue;
    if (clean.startsWith("shortcuts/")) continue;
    seen.add(`/${clean}`);
  }
  return [...seen].sort();
}

function computeBuildHash(seed: string): string {
  return createHash("sha256").update(seed).digest("hex").slice(0, 12);
}

export function generateServiceWorkerSource(input: ServiceWorkerBuildInput): string {
  const precacheUrls = normalizePrecacheUrls(input.assetPaths);
  const buildHash = computeBuildHash(`${precacheUrls.join("\n")}\n${input.fingerprintSeed}`);
  const cacheName = `kakeibo-shell-${buildHash}`;

  return `// Auto-generated during Vite production build. Do not edit manually.
const CACHE_PREFIX = "kakeibo-shell-";
const CACHE_NAME = ${JSON.stringify(cacheName)};
const PRECACHE_URLS = ${JSON.stringify(precacheUrls, null, 2)};

const OFFLINE_FALLBACK_HTML = \`<!doctype html>
<html lang="zh-CN">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover" />
    <title>离线模式 · 家计簿</title>
    <style>
      body {
        margin: 0;
        min-height: 100dvh;
        display: grid;
        place-items: center;
        padding: 24px;
        background: #c4cbd2;
        color: #161d24;
        font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Microsoft YaHei", sans-serif;
      }
      main {
        box-sizing: border-box;
        max-width: 24rem;
        width: 100%;
        padding: 24px;
        background: #e5eaef;
        border: 1px solid oklch(73% 0.013 240);
        border-radius: 8px;
      }
      h1 {
        margin: 0 0 8px;
        font-size: 1.125rem;
      }
      p {
        margin: 0 0 16px;
        font-size: 0.875rem;
        line-height: 1.6;
        opacity: 0.85;
      }
      button {
        appearance: none;
        border: 0;
        border-radius: 6px;
        padding: 10px 16px;
        font: inherit;
        font-size: 0.875rem;
        font-weight: 600;
        background: #921b55;
        color: #f6f8fa;
        cursor: pointer;
      }
      @media (prefers-color-scheme: dark) {
        body {
          background: #070d12;
          color: #e8edf2;
        }
        main {
          background: #11181e;
          border-color: oklch(29.5% 0.014 245);
        }
        button {
          background: #a82462;
          color: #f6f8fa;
        }
      }
    </style>
  </head>
  <body>
    <main>
      <h1>当前处于离线状态</h1>
      <p>家计簿需要连接到自托管服务才能读取或保存账目。请检查网络连接后重试。</p>
      <button type="button" onclick="window.location.reload()">重新加载</button>
    </main>
  </body>
</html>\`;

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches.open(CACHE_NAME).then(async (cache) => {
      await Promise.all(
        PRECACHE_URLS.map(async (url) => {
          try {
            const response = await fetch(new Request(url, { cache: "reload" }));
            if (response.ok && response.type === "basic") {
              await cache.put(url, response);
            }
          } catch {
            // Skip individual optional precache failure so install remains resilient.
          }
        })
      );
    })
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys
            .filter((key) => key.startsWith(CACHE_PREFIX) && key !== CACHE_NAME)
            .map((key) => caches.delete(key))
        )
      )
      .then(() => self.clients.claim())
  );
});

self.addEventListener("message", (event) => {
  if (event.data && event.data.type === "SKIP_WAITING") {
    self.skipWaiting();
  }
});

function isBypassedPath(pathname) {
  return (
    pathname.startsWith("/api/") ||
    pathname.startsWith("/shortcuts/") ||
    pathname === "/sw.js"
  );
}

self.addEventListener("fetch", (event) => {
  const { request } = event;
  if (request.method !== "GET") return;

  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;
  if (isBypassedPath(url.pathname)) return;

  if (request.mode === "navigate") {
    event.respondWith(
      fetch(request)
        .then((response) => {
          if (response.ok && response.type === "basic") {
            const copy = response.clone();
            event.waitUntil(
              caches.open(CACHE_NAME).then((cache) => cache.put("/index.html", copy))
            );
          }
          return response;
        })
        .catch(async () => {
          const cache = await caches.open(CACHE_NAME);
          const cached =
            (await cache.match("/index.html", { ignoreSearch: true })) ||
            (await cache.match("/", { ignoreSearch: true }));
          if (cached) return cached;
          return new Response(OFFLINE_FALLBACK_HTML, {
            status: 503,
            headers: { "Content-Type": "text/html; charset=utf-8" }
          });
        })
    );
    return;
  }

  if (url.pathname.startsWith("/assets/")) {
    event.respondWith(
      caches.open(CACHE_NAME).then(async (cache) => {
        const cached = await cache.match(request);
        if (cached) return cached;
        const response = await fetch(request);
        if (response.ok && response.type === "basic") {
          event.waitUntil(cache.put(request, response.clone()));
        }
        return response;
      })
    );
    return;
  }

  event.respondWith(
    caches.open(CACHE_NAME).then(async (cache) => {
      const cached = await cache.match(request);
      const networkFetch = fetch(request)
        .then((response) => {
          if (response.ok && response.type === "basic") {
            cache.put(request, response.clone());
          }
          return response;
        })
        .catch(() => null);

      if (cached) {
        event.waitUntil(networkFetch);
        return cached;
      }

      const fresh = await networkFetch;
      if (fresh) return fresh;
      return new Response("", { status: 504, statusText: "Offline" });
    })
  );
});
`;
}
