<script lang="ts">
  import { untrack } from "svelte";
  import { Compass, Globe, Sparkles } from "@lucide/svelte";

  import CategoryPicker from "./category-picker.svelte";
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
  import { Input } from "@/components/ui/input";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import Switch from "@/components/ui/switch.svelte";
  import {
    createTransaction,
    fetchNoteSuggestions,
    fetchTrips,
    saveRecurringRule,
    updateTransaction
  } from "@/lib/api";
  import {
    entryAmountError,
    formatImpliedRate,
    fromDateTimeLocalValue,
    getMonthGroupKey,
    ledgerTimezoneLabel,
    toDateTimeLocalValue
  } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import { getCachedTrips, setCachedTrips } from "@/lib/view-cache";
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

  const PRESET_CURRENCIES = ["USD", "HKD", "JPY", "EUR", "GBP", "SGD", "TWD", "KRW", "AUD", "CAD"];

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
  let categoryId = $state<string>("");
  let accountId = $state<string>("");
  let occurredAt = $state<string>(toDateTimeLocalValue());
  let dayOfMonth = $state(1);
  let timeOfDay = $state("09:00");
  let isActive = $state(true);
  let amountCny = $state<string>("");
  let note = $state<string>("");
  let showForeign = $state<boolean>(false);
  let foreignAmount = $state<string>("");
  let foreignCurrency = $state<string>("USD");

  let trips = $state<TripSummary[]>([]);
  let tripsLoading = $state(false);
  let tripsRequestSeq = 0;

  let suggestions = $state<NoteSuggestion[]>([]);
  let submitting = $state(false);
  let formError = $state<string | null>(null);
  let validateAmounts = $state(false);
  const amountError = $derived(validateAmounts ? entryAmountError(amountCny, showForeign ? foreignAmount : "") : null);

  const isTripMode = $derived(!recurring && !editing && isTrip);
  const editTarget = $derived(recurring?.rule ?? editing);
  const activeTrip = $derived(trips.find((t) => t.status === "ongoing") ?? null);

  const availableCategories = $derived(
    categories
      .filter((c) => c.direction === direction && (c.isActive || editTarget?.categoryId === c.id))
      .sort((a, b) => a.sortOrder - b.sortOrder)
  );

  const availableAccounts = $derived(
    accounts
      .filter((a) => a.isActive || editTarget?.accountId === a.id)
      .sort((a, b) => a.sortOrder - b.sortOrder)
  );

  const selectedAccount = $derived(
    availableAccounts.find((a) => String(a.id) === accountId) ?? null
  );

  const currencyChoices = $derived.by(() => {
    const set = new Set<string>(PRESET_CURRENCIES);
    for (const acc of accounts) {
      if (acc.defaultCurrency && acc.defaultCurrency !== "CNY") {
        set.add(acc.defaultCurrency.toUpperCase());
      }
    }
    if (foreignCurrency && foreignCurrency !== "CNY") {
      set.add(foreignCurrency.toUpperCase());
    }
    return [...set];
  });

  const impliedRate = $derived(
    showForeign && !entryAmountError(amountCny, foreignAmount)
      ? formatImpliedRate(amountCny, foreignAmount, foreignCurrency)
      : null
  );

  $effect(() => {
    if (!open) return;
    const target = editTarget;
    const defDir = defaultDirection;

    untrack(() => {
      formError = null;
      validateAmounts = false;
      submitting = false;
      isTrip = false;
      suggestions = [];
      dayOfMonth = recurring?.rule?.dayOfMonth ?? 1;
      timeOfDay = recurring?.rule?.timeOfDay ?? "09:00";
      isActive = recurring?.rule?.isActive ?? true;

      if (target) {
        direction = target.direction;
        categoryId = String(target.categoryId);
        accountId = target.accountId ? String(target.accountId) : "";
        if (editing) occurredAt = toDateTimeLocalValue(editing.occurredAt);
        amountCny = target.amountCny;
        note = target.note ?? "";
        const hasForeign = Boolean(target.foreignAmount && target.foreignCurrency);
        showForeign = hasForeign;
        foreignAmount = target.foreignAmount ?? "";
        foreignCurrency = target.foreignCurrency ?? "USD";
      } else {
        direction = defDir;
        const firstCat = categories
          .filter((c) => c.direction === defDir && c.isActive)
          .sort((a, b) => a.sortOrder - b.sortOrder)[0];
        const firstAcc = accounts
          .filter((a) => a.isActive)
          .sort((a, b) => a.sortOrder - b.sortOrder)[0];
        categoryId = firstCat ? String(firstCat.id) : "";
        accountId = firstAcc ? String(firstAcc.id) : "";
        occurredAt = toDateTimeLocalValue(new Date());
        amountCny = "";
        note = "";
        if (firstAcc && firstAcc.defaultCurrency && firstAcc.defaultCurrency !== "CNY") {
          showForeign = true;
          foreignCurrency = firstAcc.defaultCurrency.toUpperCase();
        } else {
          showForeign = false;
          foreignCurrency = "USD";
        }
        foreignAmount = "";

        const cached = getCachedTrips();
        trips = cached ?? [];
      }
    });
  });

  // Quietly refresh trips so active ongoing trip hint is always accurate when creating a record.
  $effect(() => {
    if (!open || editing || recurring) return;
    const seq = ++tripsRequestSeq;
    const hasCached = untrack(() => trips.length > 0);
    if (!hasCached) {
      tripsLoading = true;
    }

    void fetchTrips()
      .then((list) => {
        if (seq !== tripsRequestSeq) return;
        setCachedTrips(list);
        trips = list;
      })
      .catch(() => {
        // Keep cached state; backend enforces active trip validation on submit.
      })
      .finally(() => {
        if (seq === tripsRequestSeq) {
          tripsLoading = false;
        }
      });

    return () => {
      tripsRequestSeq += 1;
    };
  });

  $effect(() => {
    if (!open) return;
    const q = note.trim();
    const dir = direction;
    const catNum = Number(categoryId) || undefined;
    let cancelled = false;
    const timer = window.setTimeout(async () => {
      try {
        const items = await fetchNoteSuggestions({
          q: q || undefined,
          direction: dir,
          categoryId: catNum,
          limit: 8
        });
        if (!cancelled) {
          suggestions = items;
        }
      } catch {
        if (!cancelled) {
          suggestions = [];
        }
      }
    }, 180);

    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  });

  function switchDirection(next: Direction) {
    if (isTripMode && next === "income") return;
    if (direction === next) return;
    direction = next;
    const first = categories
      .filter((c) => c.direction === next && c.isActive)
      .sort((a, b) => a.sortOrder - b.sortOrder)[0];
    categoryId = first ? String(first.id) : "";
  }

  function handleTripToggle(checked: boolean) {
    isTrip = checked;
    formError = null;
    if (checked && direction !== "expense") {
      direction = "expense";
      const firstExpense = categories
        .filter((c) => c.direction === "expense" && c.isActive)
        .sort((a, b) => a.sortOrder - b.sortOrder)[0];
      categoryId = firstExpense ? String(firstExpense.id) : "";
    }
  }

  function handleAccountChange(nextId: string) {
    accountId = nextId;
    const acc = availableAccounts.find((a) => String(a.id) === nextId);
    if (acc && acc.defaultCurrency && acc.defaultCurrency !== "CNY") {
      showForeign = true;
      foreignCurrency = acc.defaultCurrency.toUpperCase();
    }
  }

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    if (submitting) return;
    formError = null;

    validateAmounts = true;
    if (amountError) {
      document.getElementById(amountError.field === "cny" ? "tx-amount" : "tx-foreign-amount")?.focus();
      return;
    }
    const catNum = Number(categoryId);
    if (!catNum) {
      formError = isTripMode ? "请选择支出分类。" : "请选择分类。";
      return;
    }
    const accNum = Number(accountId);
    if (!accNum) {
      formError = "请选择账户。";
      return;
    }
    if (recurring && (!selectedAccount?.isActive || !availableCategories.some((c) => c.id === catNum && c.isActive))) {
      formError = "请选择已启用的分类和账户。";
      return;
    }

    const trimmedForeign = foreignAmount.trim();
    if (showForeign && trimmedForeign && !foreignCurrency.trim()) {
      formError = "请选择外币币种。";
      return;
    }

    const fields = {
      direction: isTripMode ? ("expense" as const) : direction,
      categoryId: catNum,
      amountCny: amountCny.trim(),
      accountId: accNum,
      note: note.trim(),
      foreignAmount: showForeign && trimmedForeign ? trimmedForeign : "",
      foreignCurrency: showForeign && trimmedForeign ? foreignCurrency.trim().toUpperCase() : ""
    };

    submitting = true;
    try {
      if (recurring) {
        await saveRecurringRule({ ...fields, dayOfMonth: Number(dayOfMonth), timeOfDay, isActive }, recurring.rule?.id);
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
  <DialogContent size="md">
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
        {:else if isTripMode}
          旅行消费将在结账后计入主账。
        {:else}
          记入主账本
        {/if}
      </DialogDescription>
    </DialogHeader>

    <form id="tx-form" onsubmit={handleSubmit} oninput={() => (formError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-3">
        <!-- Direction Segmented Control -->
        <div class="grid grid-cols-2 border border-input bg-surface-subtle">
          <button
            type="button"
            aria-pressed={direction === "expense"}
            onclick={() => switchDirection("expense")}
            class={cn(
              "surface-transition focus-ring-inset whitespace-nowrap py-2 font-display text-sm font-medium",
              direction === "expense"
                ? "bg-foreground text-sheet"
                : "text-muted-foreground hover:text-foreground"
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
              "surface-transition focus-ring-inset whitespace-nowrap border-l border-input py-2 font-display text-sm font-medium disabled:cursor-not-allowed disabled:opacity-45",
              direction === "income"
                ? "bg-foreground text-sheet"
                : "text-muted-foreground hover:text-foreground"
            )}
          >
            收入
          </button>
        </div>

        {#if !editing && !recurring}
          <!-- Travel Ledger Option (default OFF) -->
          <div
            class={cn(
              "surface-transition flex items-center justify-between gap-2 border px-3 py-1.5",
              isTrip
                ? activeTrip
                  ? "border-primary bg-selection/40"
                  : "border-destructive-border bg-destructive-soft/70"
                : "border-border bg-surface-subtle/50"
            )}
          >
            <div class="flex min-w-0 items-start gap-2">
              <Compass
                class={cn(
                  "mt-0.5 size-4 shrink-0",
                  isTrip
                    ? activeTrip
                      ? "text-primary-signal"
                      : "text-destructive-muted"
                    : "text-muted-foreground"
                )}
                aria-hidden="true"
              />
              <div class="min-w-0">
                <div class="font-body text-sm font-medium text-foreground">记入旅行</div>
                <p
                  class={cn(
                    "font-body text-xs [overflow-wrap:anywhere]",
                    isTrip && !activeTrip && !tripsLoading
                      ? "text-destructive-muted"
                      : "text-muted-foreground"
                  )}
                >
                  {#if isTrip}
                    {#if activeTrip}
                      本笔支出将记入「{activeTrip.name}」
                    {:else if tripsLoading}
                      正在检查进行中的旅行…
                    {:else}
                      暂无进行中的旅行，请先新建旅行或关闭此选项。
                    {/if}
                  {:else if activeTrip}
                    开启后记入「{activeTrip.name}」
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
            />
          </div>
        {/if}

        <!-- Amount & DateTime -->
        <div class={cn("grid gap-3", recurring ? "grid-cols-2 sm:grid-cols-[1.4fr_1fr_1fr]" : "grid-cols-1 sm:grid-cols-2")}>
          <div class={cn("min-w-0 space-y-1.5", recurring && "max-sm:col-span-2")}>
            <label for="tx-amount" class="block font-body text-sm font-medium text-foreground">
              {isTripMode ? "消费全额（CNY）" : "金额（CNY）"}
            </label>
            <div class="relative">
              <span
                class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 font-mono text-sm text-muted-foreground"
                aria-hidden="true"
              >
                ¥
              </span>
              <Input
                id="tx-amount"
                aria-invalid={amountError?.field === "cny"}
                aria-describedby={amountError?.field === "cny" ? "tx-error" : undefined}
                type="text"
                inputmode="decimal"
                placeholder="0.00"
                bind:value={amountCny}
                required
                class="num pl-7 font-mono text-base font-medium"
              />
            </div>
          </div>

          {#if recurring}
            <div class="min-w-0 space-y-1.5">
              <label for="tx-day" class="block text-sm font-medium">每月记账日（1–31）</label>
              <Input id="tx-day" type="number" inputmode="numeric" min={1} max={31} step={1}
                required bind:value={dayOfMonth} class="num font-mono" />
            </div>
            <div class="min-w-0 space-y-1.5">
              <label for="tx-time" class="block text-sm font-medium">记账时间</label>
              <Input id="tx-time" type="time" step={60} required bind:value={timeOfDay} class="num font-mono" />
            </div>
          {:else}
            <div class="space-y-1.5">
              <label for="tx-time" class="block font-body text-sm font-medium text-foreground">
                {isTripMode ? "消费时间" : "交易时间"}{ledgerTimezoneLabel()}
              </label>
              <Input id="tx-time" type="datetime-local" bind:value={occurredAt} required class="num font-mono" />
            </div>
          {/if}
        </div>

        {#if recurring}
          <div class="flex items-center justify-between gap-3 border border-border bg-surface-subtle/50 px-3 py-2">
            <div class="space-y-0.5">
              <label for="tx-active" class="block text-sm font-medium">启用自动记账</label>
              <p class="text-xs text-muted-foreground">
                {#if !isActive}
                  恢复后不会补记暂停期间的账目。
                {:else if recurring.rule?.lastRunMonth === getMonthGroupKey(new Date().toISOString())}
                  本月已记账，修改从下月生效。
                {:else}
                  按账本时区{ledgerTimezoneLabel()}执行。若本月记账时间已过，从下月开始。
                {/if}
                {#if dayOfMonth > 28}当月没有这一天时，改在月末记账。{/if}
              </p>
            </div>
            <Switch id="tx-active" checked={isActive} onCheckedChange={(value) => (isActive = value)} />
          </div>
        {:else if editing?.sourceType === "recurring"}
          <p class="text-sm text-muted-foreground">仅修改这笔流水，后续自动记账仍按原规则执行。</p>
        {/if}

        <!-- Category Picker Grid -->
        <CategoryPicker
          label={isTripMode ? "支出分类" : "分类"}
          categories={availableCategories}
          bind:categoryId
        />

        <div class="space-y-1.5">
          <span class="block font-body text-sm font-medium text-foreground">
            {isTripMode ? "支付账户" : "账户"}
          </span>
          <Select
            value={accountId}
            disabled={!availableAccounts.length}
            onValueChange={handleAccountChange}
            items={availableAccounts.map((a) => ({
              value: String(a.id),
              label: `${a.name} (${a.defaultCurrency})`
            }))}
          >
            <SelectTrigger aria-label={isTripMode ? "选择支付账户" : "选择账户"}>
              <span>
                {#if selectedAccount}
                  {selectedAccount.name}
                  <span class="ml-1.5 font-mono text-xs text-muted-foreground">
                    {selectedAccount.defaultCurrency}
                  </span>
                {:else}
                  {availableAccounts.length ? "请选择账户" : "暂无可用账户"}
                {/if}
              </span>
            </SelectTrigger>
            <SelectContent>
              {#each availableAccounts as acc (acc.id)}
                <SelectItem value={String(acc.id)} label={acc.name}>
                  <span class="flex w-full items-center justify-between gap-2">
                    <span>
                      {acc.name}
                      {#if !acc.isActive}
                        <span class="ml-1 text-xs text-muted-foreground">（已停用）</span>
                      {/if}
                    </span>
                    <span class="font-mono text-xs text-muted-foreground">
                      {acc.defaultCurrency}
                    </span>
                  </span>
                </SelectItem>
              {/each}
            </SelectContent>
          </Select>
          {#if !availableAccounts.length}
            <p class="text-sm text-muted-foreground">请先在设置中启用或新增账户。</p>
          {/if}
        </div>

        <!-- Note & Frequent Suggestions -->
        <div class="space-y-1.5">
          <label for="tx-note" class="block font-body text-sm font-medium text-foreground">
            备注（选填）
          </label>
          <Input
            id="tx-note"
            type="text"
            placeholder={recurring ? "例如：房租、工资、会员订阅" : isTripMode ? "例如：酒店住宿、JR Pass、特色晚餐…" : "例如：午餐、停车费、话费…"}
            bind:value={note}
          />
          {#if suggestions.length > 0}
            <div class="flex flex-wrap items-center gap-1.5 pt-1">
              <span class="inline-flex items-center gap-1 font-body text-xs text-muted-foreground">
                <Sparkles class="size-3" aria-hidden="true" />
                常用
              </span>
              {#each suggestions as item (item.note)}
                <button
                  type="button"
                  onclick={() => (note = item.note)}
                  title={item.note}
                  class="surface-transition focus-ring max-w-full truncate rounded-pill border border-border bg-surface-subtle px-2 py-0.5 font-body text-xs text-foreground hover:border-rule-2 hover:bg-surface-hover"
                >
                  {item.note}
                </button>
              {/each}
            </div>
          {/if}
        </div>

        <!-- Optional Foreign Currency Section -->
        <div class="border-t border-border pt-3.5">
          <div class="flex items-center justify-between gap-2">
            <span class="inline-flex items-center gap-1.5 font-body text-sm font-medium text-foreground">
              <Globe class="size-3.5 text-muted-foreground" aria-hidden="true" />
              外币金额（选填）
            </span>
            <button
              type="button"
              aria-expanded={showForeign}
              onclick={() => {
                showForeign = !showForeign;
                if (!showForeign) foreignAmount = "";
              }}
              class="focus-ring whitespace-nowrap px-2 py-0.5 font-display text-sm text-muted-foreground underline decoration-border underline-offset-4 hover:text-foreground hover:decoration-primary-signal"
            >
              {showForeign ? "收起" : "展开填写"}
            </button>
          </div>

          {#if showForeign}
            <div class="mt-3 grid grid-cols-1 gap-2.5 sm:grid-cols-2">
              <div class="space-y-1">
                <label for="tx-foreign-amount" class="block font-body text-sm text-muted-foreground">
                  原币金额（最多 4 位小数）
                </label>
                <Input
                  id="tx-foreign-amount"
                  aria-invalid={amountError?.field === "foreign"}
                  aria-describedby={amountError?.field === "foreign" ? "tx-error" : undefined}
                  type="text"
                  inputmode="decimal"
                  placeholder={isTripMode ? "例如：19.38" : "例如：6.88"}
                  bind:value={foreignAmount}
                  size="sm"
                  class="num font-mono"
                />
              </div>

              <div class="space-y-1">
                <span class="block font-body text-sm text-muted-foreground">原币币种</span>
                <Select
                  value={foreignCurrency}
                  onValueChange={(v) => (foreignCurrency = v)}
                  items={currencyChoices.map((c) => ({ value: c, label: c }))}
                >
                  <SelectTrigger size="sm" aria-label="选择外币币种">
                    <span class="font-mono">{foreignCurrency}</span>
                  </SelectTrigger>
                  <SelectContent>
                    {#each currencyChoices as cur (cur)}
                      <SelectItem value={cur} label={cur}>
                        <span class="font-mono">{cur}</span>
                      </SelectItem>
                    {/each}
                  </SelectContent>
                </Select>
              </div>
            </div>

            {#if impliedRate}
              <p class="mt-2 font-body text-sm text-info-muted">
                隐含汇率：<span class="num font-mono text-xs">{impliedRate}</span>
              </p>
            {/if}
          {/if}
        </div>
      </DialogBody>

      <DialogFooter errorId="tx-error" error={amountError?.message ?? formError}>
        <Button type="button" variant="outline" disabled={submitting} onclick={() => (open = false)}>
          取消
        </Button>
        <Button type="submit" disabled={submitting || !availableCategories.length || !availableAccounts.length || (isTripMode && !activeTrip)}>
          {#if submitting}
            <Spinner class="size-4" />
          {/if}
          <span>{editTarget ? "保存修改" : recurring ? "添加自动记账" : isTripMode ? "记入旅行" : "确认记账"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
