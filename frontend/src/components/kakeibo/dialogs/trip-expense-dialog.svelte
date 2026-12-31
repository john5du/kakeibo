<script lang="ts">
  import { untrack } from "svelte";

  import CategoryPicker from "./category-picker.svelte";
  import DateTimeField from "./datetime-field.svelte";
  import PaymentFields from "./payment-fields.svelte";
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
  import Spinner from "@/components/ui/spinner.svelte";
  import { createTripExpense, updateTripExpense } from "@/lib/api";
  import { entryDraft, entryOptions, entryPayload, foreignCurrencies } from "@/lib/entry";
  import {
    entryAmountError,
    fromDateTimeLocalValue,
    ledgerTimezoneLabel,
    toDateTimeLocalValue
  } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type { Account, Category, TripExpense } from "@/lib/types";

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

  let draft = $state(entryDraft());
  let occurredAt = $state<string>(toDateTimeLocalValue());
  let submitting = $state(false);
  let formError = $state<string | null>(null);
  let validateAmounts = $state(false);
  const amountError = $derived(
    validateAmounts
      ? entryAmountError(
          draft.amountCny,
          draft.showForeign ? draft.foreignAmount : "",
          draft.feeEnabled ? draft.feeCny : ""
        )
      : null
  );

  const expenseCategories = $derived(
    entryOptions(categories.filter((c) => c.direction === "expense"), editing?.categoryId)
  );
  const availableAccounts = $derived(entryOptions(accounts, editing?.accountId));

  $effect(() => {
    if (!open) return;
    formError = null;
    validateAmounts = false;
    submitting = false;

    const target = editing;
    untrack(() => {
      draft = entryDraft(target, expenseCategories[0], availableAccounts[0]);
      occurredAt = toDateTimeLocalValue(target?.occurredAt);
    });
  });

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    if (submitting) return;
    formError = null;

    validateAmounts = true;
    if (amountError) {
      const targetId =
        amountError.field === "cny"
          ? "trip-exp-amount"
          : amountError.field === "fee"
            ? "trip-exp-fee"
            : "trip-exp-foreign";
      document.getElementById(targetId)?.focus();
      return;
    }
    const entry = entryPayload(draft, "expense");
    if (!entry.categoryId) {
      formError = "请选择支出分类。";
      return;
    }
    if (!entry.accountId) {
      formError = "请选择支付账户。";
      return;
    }

    if (entry.foreignAmount && !entry.foreignCurrency) {
      formError = "请选择外币币种。";
      return;
    }

    const payload = { ...entry, occurredAt: fromDateTimeLocalValue(occurredAt, editing?.occurredAt) };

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
        <span class="block truncate" title={tripName}>{tripName}</span>
      </DialogDescription>
    </DialogHeader>

    <form onsubmit={handleSubmit} oninput={() => (formError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-3.5">
        <div class="grid grid-cols-1 items-start gap-3 sm:grid-cols-2">
          <div class="min-w-0 space-y-1.5">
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
                aria-invalid={amountError?.field === "cny"}
                aria-describedby={amountError?.field === "cny" ? "trip-exp-error" : undefined}
                type="text"
                inputmode="decimal"
                placeholder="0.00"
                bind:value={draft.amountCny}
                required
                class="num pl-7 font-mono text-base font-medium"
              />
            </div>
          </div>

          <DateTimeField
            id="trip-exp-time"
            label={`消费时间${ledgerTimezoneLabel()}`}
            bind:value={occurredAt}
            dialogOpen={open}
          />
        </div>

        <CategoryPicker label="支出分类" categories={expenseCategories} bind:categoryId={draft.categoryId} />

        <PaymentFields
          bind:draft
          {availableAccounts}
          currencyChoices={foreignCurrencies(accounts, draft.foreignCurrency)}
          direction="expense"
          invalid={amountError?.field === "foreign"}
          feeInvalid={amountError?.field === "fee"}
          isTrip
          noteId="trip-exp-note"
          feeId="trip-exp-fee"
          foreignId="trip-exp-foreign"
          errorId="trip-exp-error"
        />
      </DialogBody>

      <DialogFooter errorId="trip-exp-error" error={amountError?.message ?? formError}>
        <Button type="button" variant="outline" disabled={submitting} onclick={() => (open = false)}>
          取消
        </Button>
        <Button type="submit" disabled={submitting || !expenseCategories.length || !availableAccounts.length}>
          {#if submitting}
            <Spinner class="size-4" />
          {/if}
          <span>{editing ? "保存修改" : "确认记账"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
