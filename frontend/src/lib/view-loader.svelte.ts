import { onDestroy } from "svelte";

import { fetchOfframpWorkspace } from "@/lib/api";
import { getCachedOfframp, setCachedOfframp } from "@/lib/view-cache";

// For views that refresh both reactively and from actions after a save. Only
// the latest mounted request can update the view or repopulate a cleared cache.
export function createViewLoader<T>(options: {
  request: (signal: AbortSignal) => Promise<T>;
  fallback: string;
  initial?: T | null;
  cache?: (data: T) => void;
}) {
  let data = $state.raw<T | null>(options.initial ?? null);
  let error = $state<string | null>(null);
  let pending = $state(true);
  let controller: AbortController | undefined;
  let disposed = false;

  async function reload() {
    if (disposed) return;
    controller?.abort();
    controller = new AbortController();
    const { signal } = controller;
    error = null;
    pending = true;
    try {
      const next = await options.request(signal);
      if (signal.aborted) return;
      options.cache?.(next);
      data = next;
    } catch (err) {
      if (!signal.aborted) error = err instanceof Error ? err.message : options.fallback;
    } finally {
      if (!signal.aborted) pending = false;
    }
  }

  // Track the request's synchronous inputs (filters and refresh signals).
  $effect(() => {
    void reload();
  });

  onDestroy(() => {
    disposed = true;
    controller?.abort();
  });

  return {
    get data() { return data; },
    get error() { return error; },
    get pending() { return pending; },
    reload
  };
}

export function useOfframpWorkspace(refreshSignal: () => number) {
  return createViewLoader({
    initial: getCachedOfframp(),
    cache: setCachedOfframp,
    fallback: "加载出金数据失败",
    request: (signal) => {
      refreshSignal();
      return fetchOfframpWorkspace(signal);
    }
  });
}
