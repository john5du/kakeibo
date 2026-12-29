<script lang="ts">
  import { untrack } from "svelte";
  import { Compass, Globe, Sparkles } from "@lucide/svelte";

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
    updateTransaction
  } from "@/lib/api";
  import {
    formatImpliedRate,
    fromDateTimeLocalValue,
    ledgerTimezoneLabel,
    normalizeDecimal,
    parseDecimalToCents,
    toDateTimeLocalValue
  } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import { getCachedTrips, setCachedTrips } from "@/lib/view-cache";
  import type {
    Account,
    Category,
    Direction,
    NoteSuggestion,
    Transaction,
    TripSummary
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const PRESET_CURRENCIES = ["USD", "HKD", "JPY", "EUR", "GBP", "SGD", "TWD", "KRW", "AUD", "CAD"];

  let {
    open = $bindable(false),
    editing = null,
    categories,
    accounts,
    defaultDirection = "expense",
    onSaved
  }: {
    open?: boolean;
    editing?: Transaction | null;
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

  const isTripMode = $derived(!editing && isTrip);
  const activeTrip = $derived(trips.find((t) => t.status === "ongoing") ?? null);

  const availableCategories = $derived(
    categories
      .filter((c) => c.direction === direction && (c.isActive || (editing && editing.categoryId === c.id)))
      .sort((a, b) => a.sortOrder - b.sortOrder)
  );

  const availableAccounts = $derived(
    accounts
      .filter((a) => a.isActive || (editing && editing.accountId === a.id))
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
    showForeign ? formatImpliedRate(amountCny, foreignAmount, foreignCurrency) : null
  );

  $effect(() => {
    if (!open) return;
    const editTarget = editing;
    const defDir = defaultDirection;

    untrack(() => {
      formError = null;
      submitting = false;
      isTrip = false;

      if (editTarget) {
        direction = editTarget.direction;
        categoryId = String(editTarget.categoryId);
        accountId = editTarget.accountId ? String(editTarget.accountId) : "";
        occurredAt = toDateTimeLocalValue(editTarget.occurredAt);
        amountCny = editTarget.amountCny;
        note = editTarget.note ?? "";
        const hasForeign = Boolean(editTarget.foreignAmount && editTarget.foreignCurrency);
        showForeign = hasForeign;
        foreignAmount = editTarget.foreignAmount ?? "";
        foreignCurrency = editTarget.foreignCurrency ?? "USD";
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
    if (!open || editing) return;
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
    formError = null;

    const cents = parseDecimalToCents(amountCny);
    if (cents === null || cents <= 0) {
      formError = "请输入大于 0 的人民币金额，最多 2 位小数。请用小数点分隔小数，例如 12.50。";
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

    const trimmedForeign = foreignAmount.trim();
    if (showForeign && trimmedForeign) {
      const fNum = Number(normalizeDecimal(trimmedForeign));
      if (!Number.isFinite(fNum) || fNum <= 0) {
        formError = "请输入大于 0 的原币金额。用小数点分隔小数，逗号仅用于千分位。";
        return;
      }
      if (!foreignCurrency.trim()) {
        formError = "请选择或填写外币币种。";
        return;
      }
    }

    const payload = {
      occurredAt: fromDateTimeLocalValue(occurredAt, editing?.occurredAt),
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
      if (editing) {
        await updateTransaction(editing.id, payload);
        emitToast({ level: "success", message: "流水已更新" });
      } else {
        const res = await createTransaction({
          ...payload,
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
      <DialogTitle>{editing ? "编辑交易流水" : "记一笔"}</DialogTitle>
      <DialogDescription>
        {#if editing}
          修改主账本流水记录
        {:else if isTripMode}
          将作为旅行消费明细记入当前激活中的旅行（结账时统一扣除同行分摊）
        {:else}
          录入一笔主账本收入或支出，开启「记入旅行」可记入当前激活中的旅行
        {/if}
      </DialogDescription>
    </DialogHeader>

    <form id="tx-form" onsubmit={handleSubmit} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <!-- Direction Segmented Control -->
        <div class="grid grid-cols-2 border border-input bg-surface-subtle">
          <button
            type="button"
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

        {#if !editing}
          <!-- Travel Ledger Option (default OFF) -->
          <div
            class={cn(
              "surface-transition flex items-center justify-between gap-3 border px-3 py-2.5",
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
                    "font-body text-xs",
                    isTrip && !activeTrip && !tripsLoading
                      ? "text-destructive-muted"
                      : "text-muted-foreground"
                  )}
                >
                  {#if isTrip}
                    {#if activeTrip}
                      将记入当前进行中的旅行「{activeTrip.name}」
                    {:else if tripsLoading}
                      正在检查进行中的旅行…
                    {:else}
                      当前没有激活中的旅行，提交将会失败，请先新建旅行
                    {/if}
                  {:else if activeTrip}
                    默认关闭（记入主账本）· 当前进行中：{activeTrip.name}
                  {:else}
                    默认关闭（记入主账本）· 当前无进行中的旅行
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
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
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
                type="text"
                inputmode="decimal"
                placeholder="0.00"
                bind:value={amountCny}
                required
                class="num pl-7 font-mono text-base font-medium"
              />
            </div>
          </div>

          <div class="space-y-1.5">
            <label for="tx-time" class="block font-body text-sm font-medium text-foreground">
              {isTripMode ? "消费时间" : "交易时间"}{ledgerTimezoneLabel()}
            </label>
            <Input
              id="tx-time"
              type="datetime-local"
              bind:value={occurredAt}
              required
              class="num font-mono"
            />
          </div>
        </div>

        <!-- Category Picker Grid -->
        <div class="space-y-1.5">
          <span class="block font-body text-sm font-medium text-foreground">
            {isTripMode ? "支出分类" : "分类"}
          </span>
          <div class="grid grid-cols-3 gap-1.5 sm:grid-cols-4">
            {#each availableCategories as cat (cat.id)}
              <button
                type="button"
                onclick={() => (categoryId = String(cat.id))}
                class={cn(
                  "surface-transition focus-ring flex items-center justify-center gap-1 whitespace-nowrap rounded-pill border px-2 py-2 font-body text-sm font-medium",
                  categoryId === String(cat.id)
                    ? "border-primary bg-primary text-primary-foreground"
                    : "border-border bg-sheet text-foreground hover:border-rule-2 hover:bg-surface-subtle"
                )}
              >
                <span aria-hidden="true">{cat.emoji}</span>
                <span class="truncate">{cat.name}</span>
                {#if !cat.isActive}
                  <span class="text-xs opacity-75">停用</span>
                {/if}
              </button>
            {/each}
          </div>
        </div>

        <!-- Account -->
        <div class="space-y-1.5">
          <span class="block font-body text-sm font-medium text-foreground">
            {isTripMode ? "支付账户" : "账户"}
          </span>
          <Select
            value={accountId}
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
                  请选择账户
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
        </div>

        <!-- Note & Frequent Suggestions -->
        <div class="space-y-1.5">
          <label for="tx-note" class="block font-body text-sm font-medium text-foreground">
            备注（选填）
          </label>
          <Input
            id="tx-note"
            type="text"
            placeholder={isTripMode ? "例如：酒店住宿、JR Pass、特色晚餐…" : "例如：午餐、停车费、话费…"}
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
                  class="surface-transition focus-ring whitespace-nowrap rounded-pill border border-border bg-surface-subtle px-2 py-0.5 font-body text-xs text-foreground hover:border-rule-2 hover:bg-surface-hover"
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
              外币原币记录（选填）
            </span>
            <button
              type="button"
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

        {#if formError}
          <p role="alert" class="surface-status-destructive border px-3 py-2 font-body text-sm">
            {formError}
          </p>
        {/if}
      </DialogBody>

      <DialogFooter>
        <Button type="button" variant="outline" disabled={submitting} onclick={() => (open = false)}>
          取消
        </Button>
        <Button type="submit" disabled={submitting}>
          {#if submitting}
            <Spinner class="size-4" />
          {/if}
          <span>{editing ? "保存修改" : isTripMode ? "记入旅行" : "确认记账"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
