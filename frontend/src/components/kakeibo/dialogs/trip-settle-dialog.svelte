<script lang="ts">
  import { Calculator, CheckCircle2 } from "@lucide/svelte";

  import DateTimeField from "./datetime-field.svelte";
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
  import { settleTrip } from "@/lib/api";
  import {
    calculateSplitReimbursementCents,
    formatCentsToDecimal,
    formatCNY,
    fromDateTimeLocalValue,
    ledgerTimezoneLabel,
    parseDecimalToCents,
    toDateTimeLocalValue
  } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type { Category, TripDetail } from "@/lib/types";

  let {
    open = $bindable(false),
    detail,
    expenseCategories,
    defaultTripCategoryId,
    onSettled
  }: {
    open?: boolean;
    detail: TripDetail;
    expenseCategories: Category[];
    defaultTripCategoryId: number | null;
    onSettled: (updated: TripDetail) => void;
  } = $props();

  let splitAmount = $state("0.00");
  let splitNote = $state("");
  let generatedSplitNote = "";
  let occurredAt = $state("");
  let categoryId = $state("");
  let note = $state("");

  // Equal-split helper calculator
  let totalPeople = $state("2");
  let myShares = $state("1");

  let submitting = $state(false);
  let formError = $state<string | null>(null);

  const isResettling = $derived(detail.trip.status === "settled");
  const originalTime = $derived(detail.settlementTransaction?.occurredAt ?? detail.trip.lastExpenseAt);
  const totalCents = $derived(parseDecimalToCents(detail.trip.totalCny) ?? 0);

  const parsedSplitCents = $derived.by(() => {
    const trimmed = splitAmount.trim();
    if (!trimmed) return 0;
    return parseDecimalToCents(trimmed);
  });

  const netCents = $derived(
    parsedSplitCents !== null ? totalCents - parsedSplitCents : null
  );

  const splitInvalid = $derived(
    parsedSplitCents === null || parsedSplitCents < 0 || (netCents !== null && netCents < 0)
  );

  const trialReimbursementCents = $derived.by(() => {
    const n = Number(totalPeople);
    const m = Number(myShares);
    if (!Number.isInteger(n) || !Number.isFinite(m)) return null;
    return calculateSplitReimbursementCents(totalCents, n, m);
  });

  const trialMyShareCents = $derived(
    trialReimbursementCents !== null ? totalCents - trialReimbursementCents : null
  );

  const selectedCategory = $derived(
    expenseCategories.find((c) => String(c.id) === categoryId) ?? null
  );

  $effect(() => {
    if (!open) return;
    formError = null;
    submitting = false;

    splitAmount = detail.trip.splitReimbursementCny || "0.00";
    const previousNote = detail.trip.splitNote ?? "";
    const savedTrial = /^(\d+) 人同行 AA 返还（己方承担 (\d+(?:\.\d+)?) 份）$/.exec(previousNote);
    totalPeople = savedTrial?.[1] ?? "2";
    myShares = savedTrial?.[2] ?? "1";
    splitNote = previousNote;
    generatedSplitNote = savedTrial ? previousNote : "";
    occurredAt = toDateTimeLocalValue(originalTime);

    const preferredCat = detail.settlementTransaction?.categoryId ?? defaultTripCategoryId ?? expenseCategories[0]?.id;
    categoryId = expenseCategories.some((cat) => cat.id === preferredCat) ? String(preferredCat) : "";
    note = detail.settlementTransaction?.note || detail.trip.name;
  });

  function applyTrialSplit() {
    if (trialReimbursementCents === null) return;
    splitAmount = formatCentsToDecimal(trialReimbursementCents);
    if (!splitNote.trim() || splitNote === generatedSplitNote) {
      generatedSplitNote = `${totalPeople} 人同行 AA 返还（己方承担 ${myShares} 份）`;
      splitNote = generatedSplitNote;
    }
  }

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    formError = null;

    if (parsedSplitCents === null || parsedSplitCents < 0) {
      formError = "同行分摊返还金额必须为非负数字（最多 2 位小数）。";
      return;
    }
    if (netCents === null || netCents < 0) {
      formError = "同行分摊返还金额不能超过旅行明细总花费。";
      return;
    }
    const catNum = Number(categoryId);
    if (!catNum) {
      formError = "请选择主账入账分类。";
      return;
    }

    submitting = true;
    try {
      const updated = await settleTrip(detail.trip.id, {
        splitReimbursementCny: formatCentsToDecimal(parsedSplitCents),
        splitNote: splitNote.trim(),
        occurredAt: fromDateTimeLocalValue(occurredAt, originalTime),
        categoryId: catNum,
        note: note.trim() || detail.trip.name
      });
      emitToast({
        level: "success",
        message: isResettling
          ? `已同步主账金额：${formatCNY(updated.trip.settlementAmountCny ?? updated.trip.netCny)}`
          : `结账完成，已写入主账 ${formatCNY(updated.trip.settlementAmountCny ?? updated.trip.netCny)}`
      });
      open = false;
      onSettled(updated);
    } catch (err) {
      formError = err instanceof Error ? err.message : "结账失败，请重试";
    } finally {
      submitting = false;
    }
  }
</script>

<Dialog bind:open>
  <DialogContent size="md">
    <DialogHeader>
      <DialogTitle>{isResettling ? "重新结账" : "结账入主账"}</DialogTitle>
      <DialogDescription>
        主账只记一笔净支出，旅行明细保留。
      </DialogDescription>
    </DialogHeader>

    <form onsubmit={handleSubmit} oninput={() => (formError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div
          class="settlement grid border-y border-border bg-surface-subtle/60 text-center"
          data-wide={formatCNY(detail.trip.totalCny).length > 12}
          aria-live="polite"
        >
          <div>
            <span>总花费</span>
            <strong class="num">{formatCNY(detail.trip.totalCny)}</strong>
          </div>
          <div>
            <span>同行返还</span>
            <strong class="num text-success-muted">
              {parsedSplitCents !== null && parsedSplitCents >= 0 ? formatCNY(formatCentsToDecimal(parsedSplitCents)) : "—"}
            </strong>
          </div>
          <div>
            <span>入主账</span>
            <strong class={!splitInvalid && netCents !== null ? "num text-primary-signal" : "num"}>
              {!splitInvalid && netCents !== null ? formatCNY(formatCentsToDecimal(netCents)) : "—"}
            </strong>
          </div>
        </div>

        <!-- Equal Split Helper -->
        <div class="border-b border-border pb-4">
          <div class="flex items-center gap-1.5 font-body text-sm font-medium text-foreground">
            <Calculator class="size-3.5 text-muted-foreground" aria-hidden="true" />
            <span>按人数均摊</span>
          </div>
          <div class="mt-2.5 grid grid-cols-2 items-end gap-2.5 sm:grid-cols-3">
            <div class="space-y-1">
              <label for="split-people" class="block font-body text-sm text-muted-foreground">
                总人数
              </label>
              <Input
                id="split-people"
                type="number"
                min="1"
                step="1"
                size="sm"
                bind:value={totalPeople}
                class="num font-mono"
              />
            </div>
            <div class="space-y-1">
              <label for="split-shares" class="block font-body text-sm text-muted-foreground">
                自己承担的份数
              </label>
              <Input
                id="split-shares"
                type="number"
                min="0"
                step="0.5"
                size="sm"
                bind:value={myShares}
                class="num font-mono"
              />
            </div>
            <div class="col-span-2 sm:col-span-1">
              <Button
                type="button"
                variant="secondary"
                size="sm"
                class="w-full"
                disabled={trialReimbursementCents === null}
                onclick={applyTrialSplit}
              >
                填入分摊额
              </Button>
            </div>
          </div>
          {#if trialReimbursementCents !== null && trialMyShareCents !== null}
            <dl class="mt-2 grid gap-x-4 gap-y-1 text-sm text-muted-foreground sm:grid-cols-2">
              <div class="flex flex-wrap items-baseline justify-between gap-x-2">
                <dt>同行应返还</dt>
                <dd class="num text-foreground">{formatCNY(formatCentsToDecimal(trialReimbursementCents))}</dd>
              </div>
              <div class="flex flex-wrap items-baseline justify-between gap-x-2">
                <dt>自己承担</dt>
                <dd class="num text-foreground">{formatCNY(formatCentsToDecimal(trialMyShareCents))}</dd>
              </div>
            </dl>
          {:else}
            <p class="mt-2 font-body text-sm text-destructive-muted">
              总人数须为正整数，自己承担的份数应在 0 和总人数之间。
            </p>
          {/if}
        </div>

        <!-- Split Reimbursement & Note -->
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="settle-split" class="block font-body text-sm font-medium text-foreground">
              同行分摊返还（CNY）
            </label>
            <div class="relative">
              <span
                class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 font-mono text-sm text-muted-foreground"
                aria-hidden="true"
              >
                ¥
              </span>
              <Input
                id="settle-split"
                type="text"
                inputmode="decimal"
                placeholder="0.00"
                bind:value={splitAmount}
                aria-invalid={splitInvalid}
                aria-describedby={splitInvalid ? "split-error" : undefined}
                class="num pl-7 font-mono font-medium"
              />
            </div>
            {#if splitInvalid}
              <p role="alert" id="split-error" class="text-sm text-destructive-muted">
                {#if parsedSplitCents === null}
                  请输入金额，最多保留两位小数。
                {:else if parsedSplitCents < 0}
                  返还金额不能为负数。
                {:else}
                  返还金额不能超过总花费 {formatCNY(detail.trip.totalCny)}。
                {/if}
              </p>
            {/if}
          </div>

          <div class="space-y-1.5">
            <label for="settle-split-note" class="block font-body text-sm font-medium text-foreground">
              分摊说明（选填）
            </label>
            <Input
              id="settle-split-note"
              type="text"
              placeholder="例如：2 人同行 AA 返还"
              bind:value={splitNote}
            />
          </div>
        </div>

        <!-- Main Ledger Entry Parameters -->
        <div class="space-y-3 border-t border-border pt-3.5">
          <div class="font-body text-sm font-medium text-foreground">主账记录</div>

          <div class="grid grid-cols-1 items-start gap-3 sm:grid-cols-2">
            <DateTimeField
              id="settle-time"
              label={`入账时间${ledgerTimezoneLabel()}`}
              labelClass="text-muted-foreground"
              bind:value={occurredAt}
              dialogOpen={open}
            />

            <div class="space-y-1.5">
              <span class="block font-body text-sm text-muted-foreground">入账类别</span>
              <Select value={categoryId} disabled={!expenseCategories.length} onValueChange={(v) => (categoryId = v)}>
                <SelectTrigger aria-label="选择主账入账分类">
                  <span>
                    {#if selectedCategory}
                      {selectedCategory.emoji}{selectedCategory.name}
                    {:else}
                      {expenseCategories.length ? "选择支出分类" : "暂无可用支出分类"}
                    {/if}
                  </span>
                </SelectTrigger>
                <SelectContent>
                  {#each expenseCategories as cat (cat.id)}
                    <SelectItem value={String(cat.id)} label={`${cat.emoji}${cat.name}`}>
                      <span class="inline-flex items-center gap-1.5">
                        <span aria-hidden="true">{cat.emoji}</span>
                        <span>{cat.name}</span>
                      </span>
                    </SelectItem>
                  {/each}
                </SelectContent>
              </Select>
              {#if !expenseCategories.length}
                <p class="text-sm text-muted-foreground">请先在设置中启用支出分类。</p>
              {:else if !selectedCategory}
                <p class="text-sm text-muted-foreground">原分类已停用，请重新选择。</p>
              {/if}
            </div>
          </div>

          <div class="space-y-1.5">
            <label for="settle-note" class="block font-body text-sm text-muted-foreground">
              入账备注
            </label>
            <Input
              id="settle-note"
              type="text"
              placeholder={detail.trip.name}
              bind:value={note}
            />
          </div>
        </div>
      </DialogBody>

      <DialogFooter error={formError}>
        <Button type="button" variant="outline" disabled={submitting} onclick={() => (open = false)}>
          取消
        </Button>
        <Button type="submit" disabled={submitting || splitInvalid || !selectedCategory}>
          {#if submitting}
            <Spinner class="size-4" />
          {:else}
            <CheckCircle2 class="size-4" aria-hidden="true" />
          {/if}
          <span>{isResettling ? "同步更新主账" : "确认结账入主账"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>

<style>
  .settlement { padding-block: var(--space-xs); }
  .settlement > div {
    container-type: inline-size;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2xs);
    padding-inline: var(--space-sm);
    font-size: var(--text-xs);
  }
  .settlement span { color: var(--color-muted); }
  .settlement strong {
    font-size: var(--text-sm);
    font-weight: 500;
    overflow-wrap: anywhere;
  }
  @media (width >= 23rem) {
    .settlement[data-wide="false"] {
      grid-template-columns: repeat(3, minmax(0, 1fr));
      padding-block: var(--space-sm);
    }
    .settlement[data-wide="false"] > div {
      flex-direction: column;
      padding-inline: var(--space-2xs);
    }
    .settlement[data-wide="false"] > div + div { border-left: 1px solid var(--border); }
    .settlement[data-wide="false"] strong { font-size: clamp(var(--text-xs), 13cqi, var(--text-md)); }
  }
</style>
