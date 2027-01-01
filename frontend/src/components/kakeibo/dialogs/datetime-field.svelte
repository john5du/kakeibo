<script lang="ts">
  import { tick } from "svelte";
  import { Calendar, ChevronDown, ChevronLeft, ChevronRight, Clock } from "@lucide/svelte";

  import TimeWheelColumns from "./time-wheel-columns.svelte";
  import {
    daysInMonth,
    firstWeekdayOfMonth,
    formatDateTimeLocal,
    formatTimeOfDay,
    parseDateTimeLocal,
    shiftCalendarDate,
    shiftCalendarMonth
  } from "@/lib/entry";
  import { ledgerToday, toDateTimeLocalValue } from "@/lib/format";
  import { cn } from "@/lib/utils";

  const WEEKDAYS = ["一", "二", "三", "四", "五", "六", "日"] as const;
  const TIME_PRESETS = ["08:00", "12:00", "18:00", "20:00"] as const;

  let {
    id,
    label,
    labelClass = "font-medium text-foreground",
    value = $bindable(""),
    dialogOpen = false
  }: {
    id: string;
    label: string;
    labelClass?: string;
    value: string;
    dialogOpen?: boolean;
  } = $props();

  let openPicker = $state<"date" | "time" | null>(null);
  let panelEl = $state<HTMLDivElement | null>(null);
  let timeColumnsRef = $state<{ centerSelected: () => Promise<void> } | null>(null);
  let viewYear = $state(2026);
  let viewMonth = $state(1);

  const fallbackParts = $derived.by(() => {
    const now = parseDateTimeLocal(toDateTimeLocalValue());
    return now ?? { year: 2026, month: 1, day: 1, hour: 9, minute: 0 };
  });

  const parts = $derived(parseDateTimeLocal(value) ?? fallbackParts);
  const dateText = $derived(
    `${String(parts.year).padStart(4, "0")}-${String(parts.month).padStart(2, "0")}-${String(parts.day).padStart(2, "0")}`
  );
  const timeText = $derived(formatTimeOfDay(parts.hour, parts.minute));

  const today = $derived(ledgerToday());
  const quickDates = $derived([
    { label: "今天", ...today },
    { label: "昨天", ...shiftCalendarDate(today.year, today.month, today.day, -1) },
    { label: "前天", ...shiftCalendarDate(today.year, today.month, today.day, -2) }
  ]);

  const leadingBlanks = $derived(Array.from({ length: firstWeekdayOfMonth(viewYear, viewMonth) }, (_, i) => i));
  const monthDays = $derived(Array.from({ length: daysInMonth(viewYear, viewMonth) }, (_, i) => i + 1));

  $effect(() => {
    if (!dialogOpen) {
      openPicker = null;
    }
  });

  async function togglePicker(next: "date" | "time") {
    openPicker = openPicker === next ? null : next;
    if (!openPicker) return;

    if (openPicker === "date") {
      viewYear = parts.year;
      viewMonth = parts.month;
    }

    await tick();
    panelEl?.scrollIntoView({
      block: next === "time" && window.matchMedia("(height < 30rem)").matches ? "center" : "nearest",
      behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth"
    });
  }

  function stepMonth(delta: number) {
    const next = shiftCalendarMonth(viewYear, viewMonth, delta);
    if (next.year < 1970 || next.year > 2100) return;
    viewYear = next.year;
    viewMonth = next.month;
  }

  function selectDate(year: number, month: number, day: number) {
    value = formatDateTimeLocal({ ...parts, year, month, day });
    viewYear = year;
    viewMonth = month;
    openPicker = null;
  }

  function selectPresetTime(preset: string) {
    const [h, m] = preset.split(":").map(Number);
    value = formatDateTimeLocal({ ...parts, hour: h, minute: m });
    openPicker = null;
  }

  function selectHour(hour: number) {
    value = formatDateTimeLocal({ ...parts, hour });
  }

  function selectMinute(minute: number) {
    value = formatDateTimeLocal({ ...parts, minute });
  }

  async function setCurrentTime() {
    const now = parseDateTimeLocal(toDateTimeLocalValue());
    if (!now) return;
    value = formatDateTimeLocal({ ...parts, hour: now.hour, minute: now.minute });
    await timeColumnsRef?.centerSelected();
  }
</script>

<div class="date-field min-w-0 space-y-1.5">
  <span class={cn("block font-body text-sm", labelClass)}>
    {label}
  </span>

  <div class="overflow-hidden rounded-pill border border-input bg-card">
    <!-- Single-row split trigger aligned with Input height -->
    <div class="date-triggers grid grid-cols-[minmax(0,1.45fr)_minmax(0,1fr)] divide-x divide-border">
      <button
        {id}
        type="button"
        aria-expanded={openPicker === "date"}
        aria-controls={`${id}-panel`}
        aria-label={`${label.replace("时间", "日期")}：${dateText}`}
        onclick={() => togglePicker("date")}
        class={cn(
          "surface-transition focus-ring-inset relative flex min-h-[2.125rem] min-w-0 items-center justify-between gap-1 px-2 text-left sm:px-2.5 lg:min-h-[2.375rem] pointer-coarse:min-h-11",
          openPicker === "date" ? "bg-selection/45" : "hover:bg-surface-subtle/50"
        )}
      >
        <span class="flex min-w-0 items-center gap-1.5">
          <Calendar class="date-icon size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
          <span class="num truncate font-mono text-[13px] font-medium text-foreground sm:text-sm">
            {dateText}
          </span>
        </span>
        <ChevronDown
          class={cn(
            "size-3.5 shrink-0 text-muted-foreground transition-transform",
            openPicker === "date" && "rotate-180 text-primary-signal"
          )}
          aria-hidden="true"
        />
        {#if openPicker === "date"}
          <span class="pointer-events-none absolute inset-x-0 bottom-0 h-0.5 bg-primary-signal" aria-hidden="true"></span>
        {/if}
      </button>

      <button
        id={`${id}-clock`}
        type="button"
        aria-expanded={openPicker === "time"}
        aria-controls={`${id}-panel`}
        aria-label={`${label}：${timeText}`}
        onclick={() => togglePicker("time")}
        class={cn(
          "surface-transition focus-ring-inset relative flex min-h-[2.125rem] min-w-0 items-center justify-between gap-1 px-2 text-left sm:px-2.5 lg:min-h-[2.375rem] pointer-coarse:min-h-11",
          openPicker === "time" ? "bg-selection/45" : "hover:bg-surface-subtle/50"
        )}
      >
        <span class="flex min-w-0 items-center gap-1.5">
          <Clock class="date-icon size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
          <span class="num truncate font-mono text-[13px] font-medium text-foreground sm:text-sm">
            {timeText}
          </span>
        </span>
        <ChevronDown
          class={cn(
            "size-3.5 shrink-0 text-muted-foreground transition-transform",
            openPicker === "time" && "rotate-180 text-primary-signal"
          )}
          aria-hidden="true"
        />
        {#if openPicker === "time"}
          <span class="pointer-events-none absolute inset-x-0 bottom-0 h-0.5 bg-primary-signal" aria-hidden="true"></span>
        {/if}
      </button>
    </div>
  </div>
</div>

{#if openPicker === "date"}
  <div
    id={`${id}-panel`}
    bind:this={panelEl}
    class="date-panel col-span-full grid gap-2.5 rounded-pill border border-input bg-surface-subtle/30 p-2.5 sm:order-last"
  >
    <div class="flex items-center justify-between gap-1.5">
      <div class="flex min-w-0 flex-wrap items-center gap-1">
        {#each quickDates as item (item.label)}
          {const active = $derived(parts.year === item.year && parts.month === item.month && parts.day === item.day)}
          <button
            type="button"
            aria-pressed={active}
            onclick={() => selectDate(item.year, item.month, item.day)}
            class={cn(
              "surface-transition focus-ring min-h-7 min-w-0 rounded-pill border px-2.5 font-body text-xs pointer-coarse:min-h-11",
              active
                ? "border-primary-signal bg-selection font-medium text-selection-foreground"
                : "border-border bg-card text-foreground hover:border-rule-2 hover:bg-surface-subtle"
            )}
          >
            {item.label}
          </button>
        {/each}
      </div>

      <button
        type="button"
        onclick={() => (openPicker = null)}
        class="surface-transition focus-ring min-h-7 min-w-0 shrink-0 rounded-pill px-2.5 font-display text-xs font-medium text-muted-foreground hover:bg-surface-subtle hover:text-foreground pointer-coarse:min-h-11"
      >
        收起
      </button>
    </div>

    <div class="flex items-center justify-between gap-2 border-y border-border/80 py-1.5">
      <button
        type="button"
        aria-label="上个月"
        disabled={viewYear <= 1970 && viewMonth === 1}
        onclick={() => stepMonth(-1)}
        class="surface-transition focus-ring flex min-h-8 min-w-8 items-center justify-center rounded-pill border border-border bg-card text-foreground hover:border-rule-2 hover:bg-surface-subtle disabled:cursor-not-allowed disabled:opacity-45 pointer-coarse:min-h-11 pointer-coarse:min-w-11"
      >
        <ChevronLeft class="size-4" aria-hidden="true" />
      </button>

      <span class="num font-mono text-sm font-medium text-foreground">
        {viewYear} 年 {String(viewMonth).padStart(2, "0")} 月
      </span>

      <button
        type="button"
        aria-label="下个月"
        disabled={viewYear >= 2100 && viewMonth === 12}
        onclick={() => stepMonth(1)}
        class="surface-transition focus-ring flex min-h-8 min-w-8 items-center justify-center rounded-pill border border-border bg-card text-foreground hover:border-rule-2 hover:bg-surface-subtle disabled:cursor-not-allowed disabled:opacity-45 pointer-coarse:min-h-11 pointer-coarse:min-w-11"
      >
        <ChevronRight class="size-4" aria-hidden="true" />
      </button>
    </div>

    <div class="space-y-1">
      <div class="grid grid-cols-7 gap-0.5 text-center font-body text-[11px] text-muted-foreground" aria-hidden="true">
        {#each WEEKDAYS as wd (wd)}
          <span>{wd}</span>
        {/each}
      </div>

      <div class="grid grid-cols-7 gap-0.5" role="group" aria-label="选择日期">
        {#each leadingBlanks as blank (blank)}
          <span aria-hidden="true"></span>
        {/each}
        {#each monthDays as day (day)}
          {const selected = $derived(parts.year === viewYear && parts.month === viewMonth && parts.day === day)}
          {const isToday = $derived(today.year === viewYear && today.month === viewMonth && today.day === day)}
          <button
            type="button"
            aria-pressed={selected}
            aria-current={isToday ? "date" : undefined}
            onclick={() => selectDate(viewYear, viewMonth, day)}
            class={cn(
              "num surface-transition focus-ring-inset flex min-h-9 min-w-0 items-center justify-center border font-mono text-sm sm:min-h-8 pointer-coarse:min-h-11",
              selected
                ? "border-primary-signal bg-selection font-semibold text-selection-foreground"
                : isToday
                  ? "border-rule-2 bg-card font-semibold text-primary-signal hover:bg-surface-subtle"
                  : "border-border/60 bg-card text-foreground hover:border-rule-2 hover:bg-surface-subtle"
            )}
          >
            {day}
          </button>
        {/each}
      </div>
    </div>
  </div>
{:else if openPicker === "time"}
  <div
    id={`${id}-panel`}
    bind:this={panelEl}
    class="time-picker col-span-full flex flex-col gap-2 rounded-pill border border-input bg-surface-subtle/30 p-2.5 sm:order-last"
  >
    <div class="flex items-center justify-between gap-2">
      <span class="font-body text-xs text-muted-foreground">24 小时制</span>
      <div class="flex items-center gap-1.5">
        <button
          type="button"
          onclick={setCurrentTime}
          class="surface-transition focus-ring min-h-7 min-w-0 rounded-pill px-2.5 font-display text-xs font-medium text-muted-foreground hover:bg-surface-subtle hover:text-foreground pointer-coarse:min-h-11"
        >
          此刻
        </button>
        <button
          type="button"
          onclick={() => (openPicker = null)}
          class="surface-transition focus-ring min-h-7 min-w-0 rounded-pill border border-border bg-card px-2.5 font-display text-xs font-medium text-foreground hover:border-rule-2 hover:bg-surface-subtle pointer-coarse:min-h-11"
        >
          完成
        </button>
      </div>
    </div>

    <div class="grid grid-cols-4 gap-1.5" role="group" aria-label="常用时间">
      {#each TIME_PRESETS as preset (preset)}
        {const selected = $derived(timeText === preset)}
        <button
          type="button"
          aria-pressed={selected}
          onclick={() => selectPresetTime(preset)}
          class={cn(
            "num surface-transition focus-ring-inset flex min-h-8 min-w-0 items-center justify-center rounded-pill border font-mono text-xs pointer-coarse:min-h-11",
            selected
              ? "border-primary-signal bg-selection font-semibold text-selection-foreground"
              : "border-border/80 bg-card text-foreground hover:border-rule-2 hover:bg-surface-subtle"
          )}
        >
          {preset}
        </button>
      {/each}
    </div>

    <TimeWheelColumns
      bind:this={timeColumnsRef}
      hour={parts.hour}
      minute={parts.minute}
      onHourChange={selectHour}
      onMinuteChange={selectMinute}
    />
  </div>
{/if}

<style>
  .date-field { container-type: inline-size; }
  @container (width < 16rem) {
    .date-triggers { grid-template-columns: minmax(0, 1.5fr) minmax(0, 1fr); }
    .date-triggers button { gap: 2px; padding-inline: 4px; min-height: 44px; }
    .date-triggers :global(.date-icon) { display: none; }
  }

  @media (height < 30rem) and (width >= 32rem) {
    .date-panel { grid-template-columns: 1fr 1fr; }
    .date-panel > :nth-child(2) { border: none; padding: 0; }
    .date-panel > :last-child { grid-column: 1 / -1; }
  }
</style>
