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
  const displayParts = $derived(roll ? roll.after : splitNumericGlyphs(value));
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

  function runRoll(state: RollState | null): Attachment<HTMLElement> {
    return (stage) => {
      if (!state) return;
      if (typeof stage.animate !== "function") {
        if (roll?.id === state.id) roll = null;
        return;
      }

      const measure = stage.querySelector<HTMLElement>(".rolling-measure");
      const measureRect = measure?.getBoundingClientRect();
      const useRect = Boolean(measureRect && measureRect.width > 0);
      const measureNodes = stage.querySelectorAll<HTMLElement>("[data-measure-index]");
      const oldOffsets = new Map<number, number>();
      measureNodes.forEach((node) => {
        const idx = Number(node.dataset.measureIndex);
        const left = useRect && measureRect
          ? node.getBoundingClientRect().left - measureRect.left
          : node.offsetLeft;
        oldOffsets.set(idx, left);
      });

      const incomingNodes = Array.from(stage.querySelectorAll<HTMLElement>("[data-in-index]"));
      const outgoingNodes = Array.from(stage.querySelectorAll<HTMLElement>("[data-out-index]"));

      outgoingNodes.forEach((node) => {
        const idx = Number(node.dataset.outIndex);
        node.style.left = `${oldOffsets.get(idx) ?? 0}px`;
        node.style.opacity = "";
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

<span class={cn("rolling-number", className)}
  ><span class="sr-only">{value}</span
  ><span
    class={["rolling-stage", roll !== null && "is-rolling"]}
    aria-hidden="true"
    {@attach runRoll(roll)}
  >{#each displayParts as part, i (i)}<span
      class={["rolling-glyph", roll !== null && i >= roll.prefix && "is-animating"]}
      data-in-index={roll && i >= roll.prefix ? i : undefined}
      data-key={part.key}
      data-numeric={part.numeric ? "true" : "false"}
    >{part.char}</span>{/each}{#if roll}{#key roll.id}<span
      class="rolling-measure"
      aria-hidden="true"
    >{#each roll.before as part, i (i)}<span
        class="rolling-glyph"
        data-measure-index={i}
      >{part.char}</span>{/each}</span>{#each roll.before.slice(roll.prefix) as part, offset (offset)}<span
      class="rolling-glyph rolling-outgoing"
      data-out-index={roll.prefix + offset}
      data-key={part.key}
      data-numeric={part.numeric ? "true" : "false"}
    >{part.char}</span>{/each}{/key}{/if}</span></span
>

<style>
  .rolling-number {
    display: inline-block;
    max-width: 100%;
    vertical-align: baseline;
  }

  .rolling-stage {
    display: inline-block;
    position: relative;
    white-space: nowrap;
    vertical-align: baseline;
  }

  .rolling-stage.is-rolling {
    clip-path: inset(-0.14em -0.12em);
  }

  .rolling-measure {
    position: absolute;
    top: 0;
    left: 0;
    visibility: hidden;
    pointer-events: none;
    white-space: nowrap;
  }

  .rolling-glyph {
    display: inline-block;
    white-space: pre;
    vertical-align: baseline;
  }

  .rolling-glyph.is-animating,
  .rolling-outgoing {
    will-change: transform, opacity;
  }

  .rolling-outgoing {
    position: absolute;
    top: 0;
    pointer-events: none;
  }
</style>
