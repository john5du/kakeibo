import type { Attachment } from "svelte/attachments";

const DEFAULT_SELECTOR = '[aria-current="page"], [aria-pressed="true"]';

export function slidingIndicator(selector: string = DEFAULT_SELECTOR): Attachment<HTMLElement> {
  return (node) => {
    let observedTarget: Element | null = null;
    let readyRaf1 = 0;
    let readyRaf2 = 0;
    let measureRaf = 0;

    function applyMetrics() {
      const activeEl = node.querySelector<HTMLElement>(selector);
      if (!activeEl) {
        node.style.setProperty("--ind-visible", "0");
        return;
      }

      if (observedTarget !== activeEl && resizeObserver) {
        if (observedTarget) resizeObserver.unobserve(observedTarget);
        observedTarget = activeEl;
        resizeObserver.observe(activeEl);
      }

      node.style.setProperty("--ind-x", `${activeEl.offsetLeft}px`);
      node.style.setProperty("--ind-y", `${activeEl.offsetTop}px`);
      node.style.setProperty("--ind-w", `${activeEl.offsetWidth}px`);
      node.style.setProperty("--ind-h", `${activeEl.offsetHeight}px`);
      node.style.setProperty("--ind-visible", "1");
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
      attributes: true,
      attributeFilter: ["aria-current", "aria-pressed"]
    });
    applyMetrics();

    // Enable transitions only after the first paint so initial load never slides from (0, 0).
    readyRaf1 = requestAnimationFrame(() => {
      readyRaf2 = requestAnimationFrame(() => {
        node.dataset.indicatorReady = "true";
      });
    });

    return () => {
      cancelAnimationFrame(readyRaf1);
      cancelAnimationFrame(readyRaf2);
      cancelAnimationFrame(measureRaf);
      resizeObserver?.disconnect();
      mutationObserver?.disconnect();
      delete node.dataset.indicatorReady;
    };
  };
}
