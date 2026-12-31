import type { Attachment } from "svelte/attachments";

export const DEFAULT_SELECTOR = '[aria-current="page"], [aria-pressed="true"], [aria-selected="true"]';
export const PERSIST_TTL_MS = 600;

export interface SlidingIndicatorOptions {
  selector?: string;
  persistKey?: string;
}

export interface IndicatorRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface IndicatorMetrics extends IndicatorRect {
  ts: number;
}

const persistedMetrics = new Map<string, IndicatorMetrics>();

export function resolveSlidingIndicatorOptions(
  options: string | SlidingIndicatorOptions = DEFAULT_SELECTOR
): { selector: string; persistKey?: string } {
  if (typeof options === "string") {
    return { selector: options };
  }
  return {
    selector: options.selector ?? DEFAULT_SELECTOR,
    persistKey: options.persistKey
  };
}

export function shouldAnimatePersistedMetrics(
  prev: IndicatorMetrics | undefined,
  next: IndicatorRect,
  now: number,
  reducedMotion: boolean,
  ttlMs: number = PERSIST_TTL_MS
): boolean {
  if (!prev || reducedMotion) return false;
  if (now - prev.ts > ttlMs) return false;
  return (
    Math.abs(prev.x - next.x) > 0.5 ||
    Math.abs(prev.y - next.y) > 0.5 ||
    Math.abs(prev.w - next.w) > 0.5 ||
    Math.abs(prev.h - next.h) > 0.5
  );
}

function prefersReducedMotion(): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") return true;
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

export function slidingIndicator(
  options: string | SlidingIndicatorOptions = DEFAULT_SELECTOR
): Attachment<HTMLElement> {
  const { selector, persistKey } = resolveSlidingIndicatorOptions(options);

  return (node) => {
    let observedTarget: Element | null = null;
    let readyRaf1 = 0;
    let readyRaf2 = 0;
    let measureRaf = 0;

    node.dataset.slidingGroup = "true";

    function writeVars(rect: IndicatorRect) {
      node.style.setProperty("--ind-x", `${rect.x}px`);
      node.style.setProperty("--ind-y", `${rect.y}px`);
      node.style.setProperty("--ind-w", `${rect.w}px`);
      node.style.setProperty("--ind-h", `${rect.h}px`);
      node.style.setProperty("--ind-visible", "1");
    }

    function observeActive(activeEl: HTMLElement) {
      if (observedTarget !== activeEl && resizeObserver) {
        if (observedTarget) resizeObserver.unobserve(observedTarget);
        observedTarget = activeEl;
        resizeObserver.observe(activeEl);
      }
    }

    function readRect(activeEl: HTMLElement): IndicatorRect {
      return {
        x: activeEl.offsetLeft,
        y: activeEl.offsetTop,
        w: activeEl.offsetWidth,
        h: activeEl.offsetHeight
      };
    }

    function applyMetrics() {
      const activeEl = node.querySelector<HTMLElement>(selector);
      if (!activeEl) {
        node.style.setProperty("--ind-visible", "0");
        return;
      }

      observeActive(activeEl);
      const rect = readRect(activeEl);
      writeVars(rect);

      if (persistKey) {
        persistedMetrics.set(persistKey, { ...rect, ts: Date.now() });
      }
    }

    function scheduleMeasure() {
      cancelAnimationFrame(measureRaf);
      measureRaf = requestAnimationFrame(applyMetrics);
    }

    const resizeObserver =
      typeof ResizeObserver !== "undefined" ? new ResizeObserver(scheduleMeasure) : null;

    const mutationObserver =
      typeof MutationObserver !== "undefined" ? new MutationObserver(applyMetrics) : null;

    resizeObserver?.observe(node);
    mutationObserver?.observe(node, {
      subtree: true,
      childList: true,
      attributes: true,
      attributeFilter: ["aria-current", "aria-pressed", "aria-selected"]
    });

    const initialActive = node.querySelector<HTMLElement>(selector);
    const prev = persistKey ? persistedMetrics.get(persistKey) : undefined;
    const shouldSlideFromPersisted = Boolean(
      initialActive &&
      prev &&
      shouldAnimatePersistedMetrics(prev, readRect(initialActive), Date.now(), prefersReducedMotion())
    );

    if (shouldSlideFromPersisted && initialActive && prev) {
      observeActive(initialActive);
      writeVars(prev);
      readyRaf1 = requestAnimationFrame(() => {
        node.dataset.indicatorReady = "true";
        readyRaf2 = requestAnimationFrame(applyMetrics);
      });
    } else {
      applyMetrics();
      // Enable transitions only after the first paint so initial load never slides from (0, 0).
      readyRaf1 = requestAnimationFrame(() => {
        readyRaf2 = requestAnimationFrame(() => {
          node.dataset.indicatorReady = "true";
        });
      });
    }

    return () => {
      if (persistKey) {
        const entry = persistedMetrics.get(persistKey);
        if (entry) {
          entry.ts = Date.now();
        }
      }
      cancelAnimationFrame(readyRaf1);
      cancelAnimationFrame(readyRaf2);
      cancelAnimationFrame(measureRaf);
      resizeObserver?.disconnect();
      mutationObserver?.disconnect();
      delete node.dataset.indicatorReady;
      delete node.dataset.slidingGroup;
    };
  };
}
