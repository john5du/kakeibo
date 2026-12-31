import { describe, expect, test } from "bun:test";
import {
  DEFAULT_SELECTOR,
  PERSIST_TTL_MS,
  resolveSlidingIndicatorOptions,
  shouldAnimatePersistedMetrics
} from "./sliding-indicator";

describe("sliding-indicator", () => {
  test("resolveSlidingIndicatorOptions handles default, string, and object inputs", () => {
    expect(DEFAULT_SELECTOR).toContain('[aria-current="page"]');
    expect(DEFAULT_SELECTOR).toContain('[aria-pressed="true"]');
    expect(DEFAULT_SELECTOR).toContain('[aria-selected="true"]');

    expect(resolveSlidingIndicatorOptions()).toEqual({ selector: DEFAULT_SELECTOR });
    expect(resolveSlidingIndicatorOptions('[data-active="true"]')).toEqual({
      selector: '[data-active="true"]'
    });
    expect(resolveSlidingIndicatorOptions({ persistKey: "ledger-tabs" })).toEqual({
      selector: DEFAULT_SELECTOR,
      persistKey: "ledger-tabs"
    });
    expect(
      resolveSlidingIndicatorOptions({ selector: ".tab-active", persistKey: "custom" })
    ).toEqual({
      selector: ".tab-active",
      persistKey: "custom"
    });
  });

  test("shouldAnimatePersistedMetrics animates only fresh, distinct rects without reduced motion", () => {
    const prev = { x: 0, y: 0, w: 96, h: 40, ts: 1000 };
    const moved = { x: 96, y: 0, w: 96, h: 40 };
    const same = { x: 0.2, y: 0, w: 96, h: 40 };

    expect(shouldAnimatePersistedMetrics(prev, moved, 1200, false)).toBe(true);
    expect(shouldAnimatePersistedMetrics(prev, moved, 1000 + PERSIST_TTL_MS, false)).toBe(true);
    expect(shouldAnimatePersistedMetrics(prev, moved, 1000 + PERSIST_TTL_MS + 1, false)).toBe(false);
    expect(shouldAnimatePersistedMetrics(prev, same, 1200, false)).toBe(false);
    expect(shouldAnimatePersistedMetrics(prev, moved, 1200, true)).toBe(false);
    expect(shouldAnimatePersistedMetrics(undefined, moved, 1200, false)).toBe(false);
  });
});
