<script lang="ts">
  import { untrack } from "svelte";
  import type { Attachment } from "svelte/attachments";
  import {
    findUnchangedPrefix,
    isIncreasingNumeric,
    sampleSpringFrames,
    splitNumericGlyphs,
    type NumericGlyphPart
  } from "@/lib/number-roll";
  import { cn } from "@/lib/utils";

  let {
    value,
    class: className = "",
    wave = true
  }: {
    value: string;
    class?: string;
    wave?: boolean;
  } = $props();

  interface RollState {
    id: number;
    before: NumericGlyphPart[];
    after: NumericGlyphPart[];
    prefix: number;
    direction: 1 | -1;
    beforeUnitKeys: Set<string>;
    afterUnitKeys: Set<string>;
  }

  let roll = $state<RollState | null>(null);
  let lastValue = untrack(() => value);
  let activeRunId = 0;

  const ROLL_DURATION_MS = 520;
  const WAVE_MAX_DELAY_MS = 150;

  function prefersReducedMotion(): boolean {
    if (typeof window === "undefined" || typeof window.matchMedia !== "function") return true;
    return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  }

  $effect(() => {
    const toText = value;
    if (toText === lastValue) return;

    const fromText = lastValue;
    lastValue = toText;

    if (prefersReducedMotion()) {
      roll = null;
      return;
    }

    const before = splitNumericGlyphs(fromText);
    const after = splitNumericGlyphs(toText);
    const prefix = findUnchangedPrefix(before, after);

    if (prefix === before.length && prefix === after.length) {
      roll = null;
      return;
    }

    const id = ++activeRunId;
    roll = {
      id,
      before,
      after,
      prefix,
      direction: isIncreasingNumeric(fromText, toText) ? 1 : -1,
      beforeUnitKeys: new Set(before.filter((p) => p.key.startsWith("unit:")).map((p) => p.key)),
      afterUnitKeys: new Set(after.filter((p) => p.key.startsWith("unit:")).map((p) => p.key))
    };
  });

  function runRoll(state: RollState): Attachment<HTMLElement> {
    return (stage) => {
      if (typeof stage.animate !== "function") {
        if (roll?.id === state.id) roll = null;
        return;
      }

      const measureNodes = stage.querySelectorAll<HTMLElement>("[data-measure-index]");
      const oldOffsets = new Map<number, number>();
      measureNodes.forEach((node) => {
        const idx = Number(node.dataset.measureIndex);
        oldOffsets.set(idx, node.offsetLeft);
      });

      const incomingNodes = Array.from(stage.querySelectorAll<HTMLElement>("[data-in-index]"));
      const outgoingNodes = Array.from(stage.querySelectorAll<HTMLElement>("[data-out-index]"));

      outgoingNodes.forEach((node) => {
        const idx = Number(node.dataset.outIndex);
        node.style.left = `${oldOffsets.get(idx) ?? 0}px`;
      });

      const changedSpan = Math.max(incomingNodes.length, outgoingNodes.length);
      const anims: Animation[] = [];

      incomingNodes.forEach((node, index) => {
        const key = node.dataset.key ?? "";
        if (key.startsWith("unit:") && state.beforeUnitKeys.has(key)) return;
        const numeric = node.dataset.numeric === "true";
        const delay = wave && changedSpan > 1
          ? (WAVE_MAX_DELAY_MS * index) / (changedSpan - 1)
          : 0;
        anims.push(
          node.animate(
            sampleSpringFrames({ outgoing: false, numeric, direction: state.direction }),
            { duration: ROLL_DURATION_MS, delay, easing: "linear", fill: "both" }
          )
        );
      });

      outgoingNodes.forEach((node, index) => {
        const key = node.dataset.key ?? "";
        if (key.startsWith("unit:") && state.afterUnitKeys.has(key)) {
          node.style.opacity = "0";
          return;
        }
        const numeric = node.dataset.numeric === "true";
        const delay = wave && changedSpan > 1
          ? (WAVE_MAX_DELAY_MS * index) / (changedSpan - 1)
          : 0;
        anims.push(
          node.animate(
            sampleSpringFrames({ outgoing: true, numeric, direction: state.direction }),
            { duration: ROLL_DURATION_MS, delay, easing: "linear", fill: "both" }
          )
        );
      });

      if (anims.length === 0) {
        if (activeRunId === state.id) roll = null;
        return;
      }

      let cancelled = false;
      void Promise.allSettled(anims.map((anim) => anim.finished)).then(() => {
        if (cancelled || activeRunId !== state.id) return;
        roll = null;
      });

      return () => {
        cancelled = true;
        anims.forEach((anim) => anim.cancel());
      };
    };
  }
</script>

<span class={cn("rolling-number", className)}>
  <span class="sr-only">{value}</span>
  {#if roll}
    {#key roll.id}
      <span class="rolling-stage" aria-hidden="true" {@attach runRoll(roll)}>
        <span class="rolling-measure" aria-hidden="true">
          {#each roll.before as part, i (i)}
            <span class="rolling-glyph" data-measure-index={i}>{part.char}</span>
          {/each}
        </span>
        {#each roll.after as part, i (i)}
          {#if i >= roll.prefix}
            <span
              class="rolling-glyph"
              data-in-index={i}
              data-key={part.key}
              data-numeric={part.numeric ? "true" : "false"}
            >{part.char}</span>
          {:else}
            <span class="rolling-glyph">{part.char}</span>
          {/if}
        {/each}
        {#each roll.before.slice(roll.prefix) as part, offset (offset)}
          <span
            class="rolling-glyph rolling-outgoing"
            data-out-index={roll.prefix + offset}
            data-key={part.key}
            data-numeric={part.numeric ? "true" : "false"}
          >{part.char}</span>
        {/each}
      </span>
    {/key}
  {:else}
    <span aria-hidden="true">{value}</span>
  {/if}
</span>

<style>
  .rolling-number {
    display: inline-block;
    max-width: 100%;
    vertical-align: baseline;
  }

  .rolling-stage {
    display: inline-block;
    position: relative;
    overflow: hidden;
    white-space: pre;
    padding-block: 0.14em;
    margin-block: -0.14em;
    vertical-align: top;
  }

  .rolling-measure {
    position: absolute;
    top: 0.14em;
    left: 0;
    visibility: hidden;
    pointer-events: none;
    white-space: pre;
  }

  .rolling-glyph {
    display: inline-block;
    will-change: transform, opacity;
  }

  .rolling-outgoing {
    position: absolute;
    top: 0.14em;
    pointer-events: none;
  }
</style>
