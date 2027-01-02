<script lang="ts">
  import { getAbortSignal, untrack } from "svelte";
  import { Compass } from "@lucide/svelte";

  import CategoryPicker from "./category-picker.svelte";
  import EntryAmountTime from "./entry-amount-time.svelte";
  import PaymentFields from "./payment-fields.svelte";
  import RecurringScheduleField from "./recurring-schedule-field.svelte";
  import { Button } from "@/components/ui/button";
  import {
    Dialog,
    DialogBody,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle
  } from "@/components/ui/dialog";
  import Spinner from "@/components/ui/spinner.svelte";
  import Switch from "@/components/ui/switch.svelte";
  import { slidingIndicator } from "@/lib/sliding-indicator";
  import {
    createTransaction,
    fetchNoteSuggestions,
    fetchTrips,
    saveRecurringRule,
    updateTransaction
  } from "@/lib/api";
  import {
    clampDayOfMonth,
    entryDraft,
    entryOptions,
    entryPayload,
    foreignCurrencies,
    formatTimeOfDay,
    parseTimeOfDay
  } from "@/lib/entry";
  import {
    entryAmountError,
    fromDateTimeLocalValue,
    toDateTimeLocalValue
  } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import {
    getCachedNoteSuggestions,
    getCachedTrips,
    setCachedNoteSuggestions,
    setCachedTrips
  } from "@/lib/view-cache";
  import type {
    Account,
    Category,
    Direction,
    NoteSuggestion,
    RecurringRule,
    Transaction,
    TripSummary
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    open = $bindable(false),
    editing = null,
    recurring = null,
    categories,
    accounts,
    defaultDirection = "expense",
    onSaved
  }: {
    open?: boolean;
    editing?: Transaction | null;
    recurring?: { rule: RecurringRule | null } | null;
    categories: Category[];
    accounts: Account[];
    defaultDirection?: Direction;
    onSaved: () => void;
  } = $props();

  let direction = $state<Direction>("expense");
  let isTrip = $state<boolean>(false);
  let draft = $state(entryDraft());
  let occurredAt = $state<string>(toDateTimeLocalValue());
  let dayOfMonth = $state(1);
  let timeOfDay = $state("09:00");
  let isActive = $state(true);
  let trips = $state<TripSummary[]>([]);
  let tripsLoading = $state(false);

  let suggestions = $state<NoteSuggestion[]>([]);
  let suggestionsLoading = $state(false);
  let submitting = $state(false);
  let formError = $state<string | null>(null);
  let validateAmounts = $state(false);
  const amountError = $derived(
    validateAmounts
      ? entryAmountError(
          draft.amountCny,
          draft.showForeign ? draft.foreignAmount : "",
          direction === "expense" && draft.feeEnabled ? draft.feeCny : ""
        )
      : null
  );

  const isTripMode = $derived(!recurring && !editing && isTrip);
  const editTarget = $derived(recurring?.rule ?? editing);
  const activeTrip = $derived(trips.find((t) => t.status === "ongoing") ?? null);

  const availableCategories = $derived(
    entryOptions(categories.filter((c) => c.direction === direction), editTarget?.categoryId)
  );
  const availableAccounts = $derived(entryOptions(accounts, editTarget?.accountId));

  $effect(() => {
    if (!open) return;
    const target = editTarget;
    const defDir = defaultDirection;

    untrack(() => {
      formError = null;
      validateAmounts = false;
      submitting = false;
      isTrip = false;
      dayOfMonth = clampDayOfMonth(recurring?.rule?.dayOfMonth ?? 1);
      const initialTime = parseTimeOfDay(recurring?.rule?.timeOfDay ?? "09:00");
      timeOfDay = formatTimeOfDay(initialTime.hour, initialTime.minute);
      isActive = recurring?.rule?.isActive ?? true;

      direction = target?.direction ?? defDir;
      draft = entryDraft(target, availableCategories[0], availableAccounts[0]);
      occurredAt = toDateTimeLocalValue(editing?.occurredAt);
      if (!target) {
        const cached = getCachedTrips();
        trips = cached ?? [];
      }
    });
  });

  // Quietly refresh trips so active ongoing trip hint is always accurate when creating a record.
  $effect(() => {
    if (!open || editing || recurring) return;
    const signal = getAbortSignal();
    tripsLoading = untrack(() => trips.length === 0);

    void fetchTrips(signal)
      .then((list) => {
        if (signal.aborted) return;
        setCachedTrips(list);
        trips = list;
      })
      .catch(() => {
        // Keep cached state; backend enforces active trip validation on submit.
      })
      .finally(() => {
        if (!signal.aborted) {
          tripsLoading = false;
        }
      });
  });

  $effect(() => {
    if (!open) return;
    const q = draft.note.trim();
    const dir = direction;
    const catNum = Number(draft.categoryId) || undefined;
    const params = {
      q: q || undefined,
      direction: dir,
      categoryId: catNum,
      limit: 8
    };
    const cached = getCachedNoteSuggestions(params);
    if (cached) {
      suggestions = cached;
      suggestionsLoading = false;
      return;
    }

    const signal = getAbortSignal();
    suggestions = [];
    suggestionsLoading = true;

    const load = async () => {
      try {
        const items = await fetchNoteSuggestions(params, signal);
        if (!signal.aborted) {
          setCachedNoteSuggestions(params, items);
          suggestions = items;
        }
      } catch {
        // Suggestions are optional. Keep manual entry available.
      } finally {
        if (!signal.aborted) {
          suggestionsLoading = false;
        }
      }
    };

    if (!q) {
      void load();
      return;
    }

    const timer = window.setTimeout(load, 180);
    return () => window.clearTimeout(timer);
  });

  function switchDirection(next: Direction) {
    if (isTripMode && next === "income") return;
    if (direction === next) return;
    direction = next;
    draft.categoryId = String(availableCategories.find((c) => c.isActive)?.id ?? "");
  }

  function handleTripToggle(checked: boolean) {
    isTrip = checked;
    formError = null;
    if (checked) switchDirection("expense");
  }

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    if (submitting) return;
    formError = null;

    validateAmounts = true;
    if (amountError) {
      const targetId =
        amountError.field === "cny"
          ? "tx-amount"
          : amountError.field === "fee"
            ? "tx-fee-amount"
            : "tx-foreign-amount";
      document.getElementById(targetId)?.focus();
      return;
    }
    const effectiveDirection: Direction = isTripMode ? "expense" : direction;
    const entry = entryPayload(draft, effectiveDirection);
    if (!entry.categoryId) {
      formError = "请选择分类。";
      return;
    }
    if (!entry.accountId) {
      formError = "请选择账户。";
      return;
    }
    if (recurring && (
      !availableAccounts.some((a) => a.id === entry.accountId && a.isActive) ||
      !availableCategories.some((c) => c.id === entry.categoryId && c.isActive)
    )) {
      formError = "请选择已启用的分类和账户。";
      return;
    }

    if (entry.foreignAmount && !entry.foreignCurrency) {
      formError = "请选择外币币种。";
      return;
    }

    const fields = { ...entry, direction: effectiveDirection };

    submitting = true;
    try {
      if (recurring) {
        const parsed = parseTimeOfDay(timeOfDay);
        await saveRecurringRule(
          {
            ...fields,
            dayOfMonth: clampDayOfMonth(dayOfMonth),
            timeOfDay: formatTimeOfDay(parsed.hour, parsed.minute),
            isActive
          },
          recurring.rule?.id
        );
        emitToast({ level: "success", message: recurring.rule ? "自动记账已更新" : "已添加自动记账" });
      } else if (editing) {
        await updateTransaction(editing.id, { ...fields, occurredAt: fromDateTimeLocalValue(occurredAt, editing.occurredAt) });
        emitToast({ level: "success", message: "流水已更新" });
      } else {
        const res = await createTransaction({
          ...fields,
          occurredAt: fromDateTimeLocalValue(occurredAt),
          isTrip: isTripMode
        });
        if ("isTrip" in res && res.isTrip) {
          emitToast({ level: "success", message: `已记入旅行「${res.trip.name}」` });
        } else {
          emitToast({ level: "success", message: "已记入主账本" });
        }
      }
      open = false;
      onSaved();
    } catch (err) {
      formError = err instanceof Error ? err.message : "保存失败，请重试";
    } finally {
      submitting = false;
    }
  }
</script>

<Dialog bind:open>
  <DialogContent size="md" busy={submitting}>
    <DialogHeader>
      <DialogTitle>
        {#if recurring}
          {recurring.rule ? "编辑自动记账" : "添加自动记账"}
        {:else}
          {editing ? "编辑交易流水" : "记一笔"}
        {/if}
      </DialogTitle>
      <DialogDescription class="sr-only">
        {#if recurring}
          设置每月自动写入主账本的时间与收支内容
        {:else if editing}
          修改主账本流水记录
        {:else}
          主账本可记收入和支出。旅行只记支出，结账时将净额计入主账本。
        {/if}
      </DialogDescription>
    </DialogHeader>

    <form id="tx-form" onsubmit={handleSubmit} oninput={() => (formError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-3.5">
        <div class={cn(
          "grid items-center gap-2 sm:gap-3",
          !editing && !recurring && "max-sm:grid-cols-[minmax(0,3fr)_minmax(11.5rem,5fr)] sm:max-md:grid-cols-2 sm:short-screen:grid-cols-2"
        )}>
          <div
            {@attach slidingIndicator()}
            class="relative grid h-full max-h-16 grid-cols-2 overflow-hidden rounded-pill border border-input bg-sheet"
          >
            <span
              aria-hidden="true"
              class="almanac-indicator pointer-events-none absolute top-0 left-0 z-0 h-full bg-foreground"
            ></span>
            <button
              type="button"
              aria-pressed={direction === "expense"}
              onclick={() => switchDirection("expense")}
              class={cn(
                "surface-transition focus-ring-inset relative z-10 inline-flex min-h-11 items-center sm:min-h-9 justify-center whitespace-nowrap font-display text-sm font-medium lg:min-h-10 pointer-coarse:min-h-11",
                direction === "expense"
                  ? "font-semibold text-background"
                  : "text-muted-foreground hover:bg-surface-hover/60 hover:text-foreground"
              )}
            >
              支出
            </button>
            <button
              type="button"
              disabled={isTripMode}
              title={isTripMode ? "旅行记账仅支持支出" : undefined}
              aria-pressed={direction === "income"}
              onclick={() => switchDirection("income")}
              class={cn(
                "surface-transition focus-ring-inset relative z-10 inline-flex min-h-11 items-center sm:min-h-9 justify-center whitespace-nowrap border-l border-border font-display text-sm font-medium disabled:cursor-not-allowed disabled:opacity-45 lg:min-h-10 pointer-coarse:min-h-11",
                direction === "income"
                  ? "font-semibold text-background"
                  : "text-muted-foreground hover:bg-surface-hover/60 hover:text-foreground"
              )}
            >
              收入
            </button>
          </div>

          {#if !editing && !recurring}
            <div
              class={cn(
                "surface-transition flex items-center justify-between gap-1 rounded-pill border px-1.5 sm:gap-2 sm:px-3 md:py-1.5 short-screen:py-0",
                isTrip && !tripsLoading
                  ? activeTrip
                    ? "border-primary bg-selection/40"
                    : "border-destructive-border bg-destructive-soft/70"
                  : "border-border bg-surface-subtle/50"
              )}
            >
              <div class="flex min-w-0 items-start gap-2">
                <Compass
                  class={cn(
                    "mt-0.5 hidden size-4 shrink-0 sm:block",
                    isTrip && !tripsLoading
                      ? activeTrip
                        ? "text-primary-signal"
                        : "text-destructive-muted"
                      : "text-muted-foreground"
                  )}
                  aria-hidden="true"
                />
                <div class="min-w-0 max-md:py-1">
                  <div class="font-body text-sm font-medium text-foreground">
                    {#if isTrip && activeTrip}<span class="md:hidden">全额</span>{/if}记入旅行
                  </div>
                  <p
                    id="tx-trip-hint"
                    aria-live="polite"
                    class={cn(
                      "font-body text-xs [overflow-wrap:anywhere]",
                      isTrip && !activeTrip && !tripsLoading
                        ? "text-destructive-muted"
                        : "text-muted-foreground"
                    )}
                  >
                    {#if activeTrip}
                      <span class="line-clamp-2 text-balance md:hidden" title={activeTrip.name}>{activeTrip.name}</span>
                      <span class="hidden md:inline">{isTrip ? "将全额记入" : "开启后记入"}「{activeTrip.name}」</span>
                    {:else if tripsLoading}
                      正在检查进行中的旅行…
                    {:else if isTrip}
                      暂无进行中的旅行，请先新建旅行或关闭此选项。
                    {:else}
                      暂无进行中的旅行
                    {/if}
                  </p>
                </div>
              </div>

              <Switch
                checked={isTrip}
                onCheckedChange={handleTripToggle}
                aria-label="记入旅行"
                aria-describedby="tx-trip-hint"
              />
            </div>
          {/if}
        </div>

        <EntryAmountTime
          prefix="tx"
          bind:amount={draft.amountCny}
          bind:occurredAt
          invalid={amountError?.field === "cny"}
          scheduled={Boolean(recurring)}
          dialogOpen={open}
        />

        {#if recurring}
          <RecurringScheduleField
            bind:dayOfMonth
            bind:timeOfDay
            bind:isActive
            dialogOpen={open}
            lastRunMonth={recurring.rule?.lastRunMonth}
          />
        {:else if editing?.sourceType === "recurring"}
          <p class="text-sm text-muted-foreground">仅修改这笔流水，后续自动记账仍按原规则执行。</p>
        {/if}

        <!-- Category Picker Grid -->
        <CategoryPicker categories={availableCategories} bind:categoryId={draft.categoryId} />

        <PaymentFields
          bind:draft
          {availableAccounts}
          currencyChoices={foreignCurrencies(availableAccounts, editTarget?.foreignCurrency, draft.foreignCurrency)}
          direction={isTripMode ? "expense" : direction}
          invalid={amountError?.field === "foreign"}
          feeInvalid={amountError?.field === "fee"}
          recurring={Boolean(recurring)}
          enableSuggestions
          {suggestions}
          {suggestionsLoading}
          hasNoteQuery={Boolean(draft.note.trim())}
          noteId="tx-note"
          feeId="tx-fee-amount"
          foreignId="tx-foreign-amount"
          errorId="tx-error"
        />
      </DialogBody>

      <DialogFooter errorId="tx-error" error={amountError?.message ?? formError}>
        <Button type="submit" disabled={submitting || !availableCategories.length || !availableAccounts.length || (isTripMode && !activeTrip)}>
          {#if submitting}
            <Spinner class="size-4" />
          {/if}
          <span>{editTarget ? "保存修改" : recurring ? "添加自动记账" : "确认记账"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
