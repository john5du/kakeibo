<script lang="ts">
  import { tick } from "svelte";
  import { ChevronDown } from "@lucide/svelte";

  import { Input } from "@/components/ui/input";
  import { hsvToHex, resolveCssColorToRgb, rgbToHsv, type HsvColor } from "@/lib/color";
  import { cn } from "@/lib/utils";

  let {
    id = "custom-color",
    value = $bindable(""),
    isPreset = false,
    invalid = false,
    errorId,
    placeholder = "例如 #4D908E",
    dialogOpen = true
  }: {
    id?: string;
    value?: string;
    isPreset?: boolean;
    invalid?: boolean;
    errorId?: string;
    placeholder?: string;
    dialogOpen?: boolean;
  } = $props();

  let open = $state(false);
  let panelEl = $state<HTMLDivElement | null>(null);
  let hsv = $state<HsvColor>({ h: 178, s: 47, v: 56 });
  let svDragging = false;
  let hueDragging = false;
  let lastEmittedHex = "";

  const currentHex = $derived(hsvToHex(hsv));
  const hasValidPreview = $derived(Boolean(value.trim()) && !invalid);

  function clamp(num: number, min: number, max: number): number {
    return Math.min(max, Math.max(min, num));
  }

  function syncHsvFromValue(raw: string) {
    const rgb = resolveCssColorToRgb(raw);
    if (!rgb) return;
    const next = rgbToHsv(rgb);
    if (next.s === 0) {
      hsv = { h: hsv.h, s: 0, v: next.v };
    } else {
      hsv = next;
    }
  }

  $effect(() => {
    if (!dialogOpen) {
      open = false;
    }
  });

  $effect(() => {
    const raw = value;
    if (raw.trim().toUpperCase() === lastEmittedHex && lastEmittedHex !== "") {
      return;
    }
    syncHsvFromValue(raw);
  });

  function commitHsv(next: HsvColor) {
    hsv = next;
    const hex = hsvToHex(next);
    lastEmittedHex = hex;
    value = hex;
  }

  async function togglePalette() {
    open = !open;
    if (!open) return;
    if (value.trim().toUpperCase() !== lastEmittedHex || lastEmittedHex === "") {
      syncHsvFromValue(value);
    }
    await tick();
    panelEl?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }

  function updateSvFromPointer(event: PointerEvent) {
    const el = event.currentTarget as HTMLElement;
    const rect = el.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return;
    const s = clamp(((event.clientX - rect.left) / rect.width) * 100, 0, 100);
    const v = clamp((1 - (event.clientY - rect.top) / rect.height) * 100, 0, 100);
    commitHsv({ h: hsv.h, s, v });
  }

  function handleSvPointerDown(event: PointerEvent) {
    if (event.button !== 0 && event.pointerType === "mouse") return;
    svDragging = true;
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
    updateSvFromPointer(event);
  }

  function handleSvPointerMove(event: PointerEvent) {
    if (!svDragging) return;
    updateSvFromPointer(event);
  }

  function handleSvPointerUp(event: PointerEvent) {
    if (!svDragging) return;
    svDragging = false;
    const el = event.currentTarget as HTMLElement;
    if (el.hasPointerCapture(event.pointerId)) {
      el.releasePointerCapture(event.pointerId);
    }
  }

  function handleSvKeyDown(event: KeyboardEvent) {
    const step = event.shiftKey ? 10 : 2;
    let nextS = hsv.s;
    let nextV = hsv.v;
    switch (event.key) {
      case "ArrowLeft":
        nextS = clamp(hsv.s - step, 0, 100);
        break;
      case "ArrowRight":
        nextS = clamp(hsv.s + step, 0, 100);
        break;
      case "ArrowUp":
        nextV = clamp(hsv.v + step, 0, 100);
        break;
      case "ArrowDown":
        nextV = clamp(hsv.v - step, 0, 100);
        break;
      default:
        return;
    }
    event.preventDefault();
    commitHsv({ h: hsv.h, s: nextS, v: nextV });
  }

  function updateHueFromPointer(event: PointerEvent) {
    const el = event.currentTarget as HTMLElement;
    const rect = el.getBoundingClientRect();
    if (rect.width <= 0) return;
    const ratio = clamp((event.clientX - rect.left) / rect.width, 0, 1);
    const h = ratio * 359.5;
    commitHsv({ h, s: hsv.s, v: hsv.v });
  }

  function handleHuePointerDown(event: PointerEvent) {
    if (event.button !== 0 && event.pointerType === "mouse") return;
    hueDragging = true;
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
    updateHueFromPointer(event);
  }

  function handleHuePointerMove(event: PointerEvent) {
    if (!hueDragging) return;
    updateHueFromPointer(event);
  }

  function handleHuePointerUp(event: PointerEvent) {
    if (!hueDragging) return;
    hueDragging = false;
    const el = event.currentTarget as HTMLElement;
    if (el.hasPointerCapture(event.pointerId)) {
      el.releasePointerCapture(event.pointerId);
    }
  }

  function handleHueKeyDown(event: KeyboardEvent) {
    const step = event.shiftKey ? 15 : 3;
    let nextH = hsv.h;
    switch (event.key) {
      case "ArrowLeft":
      case "ArrowDown":
        nextH = clamp(hsv.h - step, 0, 359.5);
        break;
      case "ArrowRight":
      case "ArrowUp":
        nextH = clamp(hsv.h + step, 0, 359.5);
        break;
      case "Home":
        nextH = 0;
        break;
      case "End":
        nextH = 359;
        break;
      default:
        return;
    }
    event.preventDefault();
    commitHsv({ h: nextH, s: hsv.s, v: hsv.v });
  }
</script>

<div class="space-y-2">
  <div class="flex items-stretch gap-2">
    <div class="min-w-0 flex-1">
      <Input
        {id}
        aria-invalid={invalid}
        aria-describedby={invalid ? errorId : undefined}
        value={isPreset ? "" : value}
        oninput={(event) => {
          lastEmittedHex = "";
          value = event.currentTarget.value;
        }}
        {placeholder}
        class="font-mono"
      />
    </div>
    <button
      type="button"
      aria-expanded={open}
      aria-controls={`${id}-palette`}
      aria-label={open ? "收起色盘" : "打开色盘"}
      onclick={togglePalette}
      class={cn(
        "ui-control surface-transition focus-ring inline-flex h-9 shrink-0 items-center gap-2 rounded-pill border px-3 font-display text-sm font-medium lg:h-10",
        open
          ? "border-foreground bg-selection/45 text-foreground"
          : "border-input bg-card text-foreground hover:border-rule-2 hover:bg-surface-subtle"
      )}
    >
      <span
        class="size-4 shrink-0 rounded-pill border border-rule-2"
        style:background-color={hasValidPreview ? value : undefined}
        aria-hidden="true"
      ></span>
      <span>色盘</span>
      <ChevronDown
        class={cn(
          "size-3.5 shrink-0 text-muted-foreground transition-transform",
          open && "rotate-180 text-foreground"
        )}
        aria-hidden="true"
      />
    </button>
  </div>

  {#if open}
    <div
      bind:this={panelEl}
      id={`${id}-palette`}
      class="space-y-3 rounded-pill border border-border bg-surface-subtle/50 p-3"
    >
      <div
        role="slider"
        aria-roledescription="二维色盘"
        aria-label="饱和度与明度色盘，拖动或使用方向键调整"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(hsv.s)}
        aria-valuetext={`饱和度 ${Math.round(hsv.s)}%，明度 ${Math.round(hsv.v)}%`}
        tabindex="0"
        onpointerdown={handleSvPointerDown}
        onpointermove={handleSvPointerMove}
        onpointerup={handleSvPointerUp}
        onpointercancel={handleSvPointerUp}
        onkeydown={handleSvKeyDown}
        class="focus-ring relative h-40 w-full cursor-crosshair touch-none select-none overflow-hidden rounded-pill border border-rule-2"
        style:background-color={`hsl(${hsv.h} 100% 50%)`}
      >
        <div
          class="pointer-events-none absolute inset-0"
          style="background: linear-gradient(to right, #ffffff, transparent)"
          aria-hidden="true"
        ></div>
        <div
          class="pointer-events-none absolute inset-0"
          style="background: linear-gradient(to top, #000000, transparent)"
          aria-hidden="true"
        ></div>
        <span
          class="pointer-events-none absolute size-4 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-white shadow-[0_0_0_1px_rgba(0,0,0,0.6)]"
          style:left={`${hsv.s}%`}
          style:top={`${100 - hsv.v}%`}
          style:background-color={currentHex}
          aria-hidden="true"
        ></span>
      </div>

      <div
        role="slider"
        tabindex="0"
        aria-label="色相"
        aria-valuemin={0}
        aria-valuemax={360}
        aria-valuenow={Math.round(hsv.h)}
        aria-valuetext={`${Math.round(hsv.h)}°`}
        onpointerdown={handleHuePointerDown}
        onpointermove={handleHuePointerMove}
        onpointerup={handleHuePointerUp}
        onpointercancel={handleHuePointerUp}
        onkeydown={handleHueKeyDown}
        class="focus-ring relative h-5 w-full cursor-ew-resize touch-none select-none rounded-pill border border-rule-2 pointer-coarse:h-7"
        style="background: linear-gradient(to right, #ff0000 0%, #ffff00 17%, #00ff00 33%, #00ffff 50%, #0000ff 67%, #ff00ff 83%, #ff0000 100%)"
      >
        <span
          class="pointer-events-none absolute top-1/2 h-[calc(100%+4px)] w-2.5 -translate-x-1/2 -translate-y-1/2 rounded-pill border-2 border-white shadow-[0_0_0_1px_rgba(0,0,0,0.6)]"
          style:left={`${(hsv.h / 360) * 100}%`}
          style:background-color={`hsl(${hsv.h} 100% 50%)`}
          aria-hidden="true"
        ></span>
      </div>

      <div class="flex items-center justify-between gap-2 pt-0.5">
        <div class="flex items-center gap-2">
          <span
            class="size-5 shrink-0 rounded-pill border border-rule-2"
            style:background-color={currentHex}
            aria-hidden="true"
          ></span>
          <span class="num font-mono text-xs font-medium text-foreground">{currentHex}</span>
        </div>
        <span class="num font-mono text-[11px] text-muted-foreground">
          {`H ${Math.round(hsv.h)}° · S ${Math.round(hsv.s)}% · V ${Math.round(hsv.v)}%`}
        </span>
      </div>
    </div>
  {/if}
</div>
