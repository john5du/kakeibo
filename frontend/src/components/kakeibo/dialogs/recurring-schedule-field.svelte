<script lang="ts">
  import { tick } from "svelte";
  import { CalendarClock, Check, ChevronDown } from "@lucide/svelte";

  import { Badge } from "@/components/ui/badge";
  import Switch from "@/components/ui/switch.svelte";
  import { clampDayOfMonth, formatTimeOfDay, parseTimeOfDay } from "@/lib/entry";
  import { getMonthGroupKey, ledgerTimezoneLabel } from "@/lib/format";
  import { cn } from "@/lib/utils";

  const DAYS = Array.from({ length: 31 }, (_, i) => i + 1);
  const HOURS = Array.from({ length: 24 }, (_, i) => i);
  const MINUTES = Array.from({ length: 60 }, (_, i) => i);
  const TIME_PRESETS = ["00:00", "08:00", "09:00", "12:00", "18:00", "20:00"] as const;

  let {
    dayOfMonth = $bindable(1),
    timeOfDay = $bindable("09:00"),
    isActive = $bindable(true),
    dialogOpen = false,
    lastRunMonth
  }: {
    dayOfMonth: number;
    timeOfDay: string;
    isActive: boolean;
    dialogOpen?: boolean;
    lastRunMonth?: string;
  } = $props();

  let openPicker = $state<"day" | "time" | null>(null);
  let panelEl = $state<HTMLDivElement | null>(null);
  let hourListEl = $state<HTMLDivElement | null>(null);
  let minuteListEl = $state<HTMLDivElement | null>(null);

  const safeDay = $derived(clampDayOfMonth(dayOfMonth));
  const parsedTime = $derived(parseTimeOfDay(timeOfDay));
  const formattedTime = $derived(formatTimeOfDay(parsedTime.hour, parsedTime.minute));
  const tzLabel = $derived(ledgerTimezoneLabel());
  const ranThisMonth = $derived(
    Boolean(lastRunMonth && lastRunMonth === getMonthGroupKey(new Date().toISOString()))
  );

  $effect(() => {
    if (!dialogOpen) {
      openPicker = null;
    }
  });

  function centerActiveOption(container: HTMLDivElement | null, selector: string) {
    if (!container) return;
    const active = container.querySelector<HTMLElement>(selector);
    if (!active) return;
    container.scrollTop = Math.max(0, active.offsetTop - (container.clientHeight - active.clientHeight) / 2);
  }

  async function togglePicker(next: "day" | "time") {
    openPicker = openPicker === next ? null : next;
    if (!openPicker) return;

    await tick();
    if (openPicker === "time") {
      centerActiveOption(hourListEl, `[data-hour="${parsedTime.hour}"]`);
      centerActiveOption(minuteListEl, `[data-minute="${parsedTime.minute}"]`);
    }
    panelEl?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }

  function selectDay(day: number) {
    dayOfMonth = day;
    openPicker = null;
  }

  function selectPresetTime(preset: string) {
    timeOfDay = preset;
    openPicker = null;
  }

  function selectHour(hour: number) {
    timeOfDay = formatTimeOfDay(hour, parsedTime.minute);
  }

  function selectMinute(minute: number) {
    timeOfDay = formatTimeOfDay(parsedTime.hour, minute);
  }
</script>

<div class="overflow-hidden rounded-pill border border-input bg-card">
  <!-- Header: section label + enable toggle -->
  <div class="flex items-center justify-between gap-2 border-b border-border bg-surface-subtle/55 px-3 py-1.5">
    <div class="flex min-w-0 items-center gap-1.5">
      <CalendarClock class="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
      <span class="font-body text-sm font-medium text-foreground">每月执行</span>
      {#if !isActive}
        <Badge variant="outline" class="px-1.5 py-0 text-[11px]">已暂停</Badge>
      {/if}
    </div>

    <div class="flex shrink-0 items-center gap-2">
      <label for="tx-active" class="cursor-pointer select-none font-body text-xs text-muted-foreground">
        启用
      </label>
      <Switch
        id="tx-active"
        checked={isActive}
        class="pointer-coarse:-my-2"
        onCheckedChange={(value) => (isActive = value)}
      />
    </div>
  </div>

  <!-- Split schedule triggers: Day of Month | 24h Time of Day -->
  <div class={cn("grid grid-cols-2 divide-x divide-border", !isActive && "opacity-75")}>
    <button
      id="tx-day"
      type="button"
      aria-expanded={openPicker === "day"}
      aria-controls="tx-schedule-panel"
      aria-label={`每月记账日：每月 ${safeDay} 日`}
      onclick={() => togglePicker("day")}
      class={cn(
        "surface-transition focus-ring-inset relative flex min-h-14 min-w-0 items-center justify-between gap-1.5 px-3 py-2 text-left",
        openPicker === "day" ? "bg-selection/45" : "hover:bg-surface-subtle/50"
      )}
    >
      <span class="min-w-0">
        <span class="block font-body text-xs text-muted-foreground">记账日</span>
        <span class="num mt-0.5 block truncate font-mono text-base font-medium leading-tight text-foreground">
          每月 {safeDay} 日
        </span>
      </span>
      <ChevronDown
        class={cn(
          "size-4 shrink-0 text-muted-foreground transition-transform",
          openPicker === "day" && "rotate-180 text-primary-signal"
        )}
        aria-hidden="true"
      />
      {#if openPicker === "day"}
        <span class="pointer-events-none absolute inset-x-0 bottom-0 h-0.5 bg-primary-signal" aria-hidden="true"></span>
      {/if}
    </button>

    <button
      id="tx-time"
      type="button"
      aria-expanded={openPicker === "time"}
      aria-controls="tx-schedule-panel"
      aria-label={`记账时间：${formattedTime}`}
      onclick={() => togglePicker("time")}
      class={cn(
        "surface-transition focus-ring-inset relative flex min-h-14 min-w-0 items-center justify-between gap-1.5 px-3 py-2 text-left",
        openPicker === "time" ? "bg-selection/45" : "hover:bg-surface-subtle/50"
      )}
    >
      <span class="min-w-0">
        <span class="block font-body text-xs text-muted-foreground">记账时间</span>
        <span class="num mt-0.5 block truncate font-mono text-base font-medium leading-tight text-foreground">
          {formattedTime}
        </span>
      </span>
      <ChevronDown
        class={cn(
          "size-4 shrink-0 text-muted-foreground transition-transform",
          openPicker === "time" && "rotate-180 text-primary-signal"
        )}
        aria-hidden="true"
      />
      {#if openPicker === "time"}
        <span class="pointer-events-none absolute inset-x-0 bottom-0 h-0.5 bg-primary-signal" aria-hidden="true"></span>
      {/if}
    </button>
  </div>

  <!-- Inline expandable Day or 24h Time picker (avoids mobile native input quirks & nested popovers) -->
  {#if openPicker === "day"}
    <div
      id="tx-schedule-panel"
      bind:this={panelEl}
      class="border-t border-border bg-surface-subtle/30 p-2.5 sm:p-3"
    >
      <div class="mb-2 flex items-center justify-between gap-2">
        <span class="font-body text-xs text-muted-foreground">选择每月记账日</span>
        <button
          type="button"
          onclick={() => (openPicker = null)}
          class="surface-transition focus-ring min-h-7 min-w-0 rounded-pill px-2 font-display text-xs font-medium text-muted-foreground hover:bg-surface-subtle hover:text-foreground"
        >
          收起
        </button>
      </div>

      <div class="grid grid-cols-7 gap-1" role="group" aria-label="每月记账日">
        {#each DAYS as day (day)}
          {const selected = $derived(safeDay === day)}
          <button
            type="button"
            aria-pressed={selected}
            onclick={() => selectDay(day)}
            class={cn(
              "num surface-transition focus-ring-inset flex min-h-9 min-w-0 items-center justify-center rounded-pill border font-mono text-sm sm:min-h-8",
              selected
                ? "border-primary-signal bg-selection font-semibold text-selection-foreground"
                : "border-border/80 bg-card text-foreground hover:border-rule-2 hover:bg-surface-subtle"
            )}
          >
            {day}
          </button>
        {/each}
        <div class="col-span-4 flex items-center justify-end pr-1 text-right font-body text-[11px] leading-tight text-muted-foreground">
          29–31 日遇小月改在月末
        </div>
      </div>
    </div>
  {:else if openPicker === "time"}
    <div
      id="tx-schedule-panel"
      bind:this={panelEl}
      class="space-y-2.5 border-t border-border bg-surface-subtle/30 p-2.5 sm:p-3"
    >
      <div class="flex items-center justify-between gap-2">
        <span class="font-body text-xs text-muted-foreground">常用时间（24 小时制）</span>
        <button
          type="button"
          onclick={() => (openPicker = null)}
          class="surface-transition focus-ring min-h-7 min-w-0 rounded-pill border border-border bg-card px-2.5 font-display text-xs font-medium text-foreground hover:border-rule-2 hover:bg-surface-subtle"
        >
          完成
        </button>
      </div>

      <div class="grid grid-cols-3 gap-1.5 sm:grid-cols-6" role="group" aria-label="常用记账时间">
        {#each TIME_PRESETS as preset (preset)}
          {const selected = $derived(formattedTime === preset)}
          <button
            type="button"
            aria-pressed={selected}
            onclick={() => selectPresetTime(preset)}
            class={cn(
              "num surface-transition focus-ring-inset flex min-h-9 min-w-0 items-center justify-center rounded-pill border font-mono text-xs sm:min-h-8",
              selected
                ? "border-primary-signal bg-selection font-semibold text-selection-foreground"
                : "border-border/80 bg-card text-foreground hover:border-rule-2 hover:bg-surface-subtle"
            )}
          >
            {preset}
          </button>
        {/each}
      </div>

      <div class="grid grid-cols-2 divide-x divide-border overflow-hidden rounded-pill border border-border bg-card">
        <div class="min-w-0">
          <div class="border-b border-border bg-surface-subtle/60 py-1 text-center font-body text-xs font-medium text-muted-foreground">
            时
          </div>
          <div
            bind:this={hourListEl}
            role="group"
            aria-label="选择小时"
            class="relative h-40 touch-pan-y overflow-y-auto overscroll-contain p-1"
          >
            {#each HOURS as hour (hour)}
              {const selected = $derived(parsedTime.hour === hour)}
              <button
                type="button"
                data-hour={hour}
                aria-pressed={selected}
                onclick={() => selectHour(hour)}
                class={cn(
                  "num surface-transition focus-ring-inset relative flex min-h-9 w-full min-w-0 items-center justify-center rounded-pill border border-transparent font-mono text-sm",
                  selected
                    ? "border-primary-signal bg-selection font-semibold text-selection-foreground"
                    : "text-foreground hover:bg-surface-subtle"
                )}
              >
                <span>{String(hour).padStart(2, "0")}</span>
                {#if selected}
                  <Check class="absolute right-2 size-3.5 text-primary-signal" aria-hidden="true" />
                {/if}
              </button>
            {/each}
          </div>
        </div>

        <div class="min-w-0">
          <div class="border-b border-border bg-surface-subtle/60 py-1 text-center font-body text-xs font-medium text-muted-foreground">
            分
          </div>
          <div
            bind:this={minuteListEl}
            role="group"
            aria-label="选择分钟"
            class="relative h-40 touch-pan-y overflow-y-auto overscroll-contain p-1"
          >
            {#each MINUTES as minute (minute)}
              {const selected = $derived(parsedTime.minute === minute)}
              <button
                type="button"
                data-minute={minute}
                aria-pressed={selected}
                onclick={() => selectMinute(minute)}
                class={cn(
                  "num surface-transition focus-ring-inset relative flex min-h-9 w-full min-w-0 items-center justify-center rounded-pill border border-transparent font-mono text-sm",
                  selected
                    ? "border-primary-signal bg-selection font-semibold text-selection-foreground"
                    : "text-foreground hover:bg-surface-subtle"
                )}
              >
                <span>{String(minute).padStart(2, "0")}</span>
                {#if selected}
                  <Check class="absolute right-2 size-3.5 text-primary-signal" aria-hidden="true" />
                {/if}
              </button>
            {/each}
          </div>
        </div>
      </div>
    </div>
  {/if}

  <!-- Concise live schedule hint -->
  <p class="border-t border-border bg-surface-subtle/40 px-3 py-2 font-body text-xs leading-relaxed text-muted-foreground">
    {#if !isActive}
      恢复后不会补记暂停期间的账目。
    {:else if ranThisMonth}
      本月已记账，修改从下月生效。{#if safeDay > 28}当月没有 {safeDay} 日时，改在月末记账。{/if}
    {:else}
      按账本时区{tzLabel}执行；若本月时间已过，从下月开始。{#if safeDay > 28}当月没有 {safeDay} 日时，改在月末记账。{/if}
    {/if}
  </p>
</div>
