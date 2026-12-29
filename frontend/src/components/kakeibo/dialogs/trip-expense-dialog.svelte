<script lang="ts">
  import { Globe } from "@lucide/svelte";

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
  import { createTripExpense, updateTripExpense } from "@/lib/api";
  import {
    formatImpliedRate,
    fromDateTimeLocalValue,
    ledgerTimezoneLabel,
    normalizeDecimal,
    parseDecimalToCents,
    toDateTimeLocalValue
  } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type { Account, Category, TripExpense } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const PRESET_CURRENCIES = ["USD", "HKD", "JPY", "EUR", "GBP", "SGD", "TWD", "KRW", "AUD", "CAD"];

  let {
    open = $bindable(false),
    tripId,
    tripName,
    editing = null,
    categories,
    accounts,
    onSaved
  }: {
    open?: boolean;
    tripId: number;
    tripName: string;
    editing?: TripExpense | null;
    categories: Category[];
    accounts: Account[];
    onSaved: () => void;
  } = $props();

  let categoryId = $state<string>("");
  let accountId = $state<string>("");
  let occurredAt = $state<string>(toDateTimeLocalValue());
  let amountCny = $state<string>("");
  let note = $state<string>("");
  let showForeign = $state<boolean>(false);
  let foreignAmount = $state<string>("");
  let foreignCurrency = $state<string>("USD");
  let submitting = $state(false);
  let formError = $state<string | null>(null);

  const expenseCategories = $derived(
    categories
      .filter((c) => c.direction === "expense" && (c.isActive || (editing && editing.categoryId === c.id)))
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
    formError = null;
    submitting = false;

    if (editing) {
      categoryId = String(editing.categoryId);
      accountId = String(editing.accountId);
      occurredAt = toDateTimeLocalValue(editing.occurredAt);
      amountCny = editing.amountCny;
      note = editing.note ?? "";
      const hasForeign = Boolean(editing.foreignAmount && editing.foreignCurrency);
      showForeign = hasForeign;
      foreignAmount = editing.foreignAmount ?? "";
      foreignCurrency = editing.foreignCurrency ?? "USD";
    } else {
      const firstCat = expenseCategories[0];
      const firstAcc = availableAccounts[0];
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
    }
  });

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
      formError = "请输入大于 0 的人民币全额，最多 2 位小数。请用小数点分隔小数，例如 12.50。";
      return;
    }
    const catNum = Number(categoryId);
    if (!catNum) {
      formError = "请选择支出分类。";
      return;
    }
    const accNum = Number(accountId);
    if (!accNum) {
      formError = "请选择支付账户。";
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
        formError = "请选择外币币种。";
        return;
      }
    }

    const payload = {
      occurredAt: fromDateTimeLocalValue(occurredAt, editing?.occurredAt),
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
        await updateTripExpense(tripId, editing.id, payload);
        emitToast({ level: "success", message: "旅行明细已更新" });
      } else {
        await createTripExpense(tripId, payload);
        emitToast({ level: "success", message: "已记入旅行明细" });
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
      <DialogTitle>{editing ? "编辑旅行明细" : "记一笔旅行消费"}</DialogTitle>
      <DialogDescription>
        所属旅行：{tripName}（明细记录全额，结账时统一扣除同行分摊）
      </DialogDescription>
    </DialogHeader>

    <form onsubmit={handleSubmit} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="trip-exp-amount" class="block font-body text-sm font-medium text-foreground">
              消费全额（CNY）
            </label>
            <div class="relative">
              <span
                class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 font-mono text-sm text-muted-foreground"
                aria-hidden="true"
              >
                ¥
              </span>
              <Input
                id="trip-exp-amount"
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
            <label for="trip-exp-time" class="block font-body text-sm font-medium text-foreground">
              消费时间{ledgerTimezoneLabel()}
            </label>
            <Input
              id="trip-exp-time"
              type="datetime-local"
              bind:value={occurredAt}
              required
              class="num font-mono"
            />
          </div>
        </div>

        <div class="space-y-1.5">
          <span class="block font-body text-sm font-medium text-foreground">支出分类</span>
          <div class="grid grid-cols-3 gap-1.5 sm:grid-cols-4">
            {#each expenseCategories as cat (cat.id)}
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
              </button>
            {/each}
          </div>
        </div>

        <div class="space-y-1.5">
          <span class="block font-body text-sm font-medium text-foreground">支付账户</span>
          <Select value={accountId} onValueChange={handleAccountChange}>
            <SelectTrigger aria-label="选择支付账户">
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
                    <span>{acc.name}</span>
                    <span class="font-mono text-xs text-muted-foreground">{acc.defaultCurrency}</span>
                  </span>
                </SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>

        <div class="space-y-1.5">
          <label for="trip-exp-note" class="block font-body text-sm font-medium text-foreground">
            备注（选填）
          </label>
          <Input
            id="trip-exp-note"
            type="text"
            placeholder="例如：酒店住宿、JR Pass、特色晚餐…"
            bind:value={note}
          />
        </div>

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
                <label for="trip-exp-foreign" class="block font-body text-sm text-muted-foreground">
                  原币金额
                </label>
                <Input
                  id="trip-exp-foreign"
                  type="text"
                  inputmode="decimal"
                  placeholder="例如：19.38"
                  bind:value={foreignAmount}
                  size="sm"
                  class="num font-mono"
                />
              </div>
              <div class="space-y-1">
                <span class="block font-body text-sm text-muted-foreground">原币币种</span>
                <Select value={foreignCurrency} onValueChange={(v) => (foreignCurrency = v)}>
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
          <span>{editing ? "保存修改" : "确认记账"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
