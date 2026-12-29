<script lang="ts">
  import { Calculator, CheckCircle2 } from "@lucide/svelte";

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
  import { cn } from "@/lib/utils";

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
    if (!Number.isFinite(n) || !Number.isFinite(m)) return null;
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
    splitNote = detail.trip.splitNote ?? "";
    occurredAt = toDateTimeLocalValue(originalTime);

    const preferredCat =
      detail.settlementTransaction?.categoryId ??
      defaultTripCategoryId ??
      expenseCategories[0]?.id ??
      null;
    categoryId = preferredCat ? String(preferredCat) : "";
    note = detail.settlementTransaction?.note || detail.trip.name;
  });

  function applyTrialSplit() {
    if (trialReimbursementCents === null) return;
    splitAmount = formatCentsToDecimal(trialReimbursementCents);
    if (!splitNote.trim()) {
      splitNote = `${totalPeople} 人同行 AA 返还（己方承担 ${myShares} 份）`;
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
      <DialogTitle>{isResettling ? "重新结账与同步主账金额" : "一键结账入主账"}</DialogTitle>
      <DialogDescription>
        将扣除同行分摊后的个人净花费以单条汇总流水写入主账本，原旅行明细完整保留。
      </DialogDescription>
    </DialogHeader>

    <form onsubmit={handleSubmit} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <!-- Ruled Settlement Calculation Strip -->
        <div class="grid grid-cols-3 divide-x divide-border border-y border-border bg-surface-subtle/60 py-3 text-center">
          <div class="px-2">
            <div class="font-body text-xs text-muted-foreground">明细 CNY 总花费</div>
            <div class="num mt-1 font-mono text-sm font-medium text-foreground">
              {formatCNY(detail.trip.totalCny)}
            </div>
          </div>
          <div class="px-2">
            <div class="font-body text-xs text-muted-foreground">同行分摊返还</div>
            <div class="num mt-1 font-mono text-sm font-medium text-success-muted">
              -{parsedSplitCents !== null ? formatCNY(formatCentsToDecimal(parsedSplitCents)) : "0.00"}
            </div>
          </div>
          <div class="px-2">
            <div class="font-body text-xs text-muted-foreground">实际入主账净额</div>
            <div
              class={cn(
                "num mt-1 font-mono text-sm font-medium",
                netCents !== null && netCents < 0 ? "text-destructive-muted" : "text-foreground"
              )}
            >
              {netCents !== null ? formatCNY(formatCentsToDecimal(netCents)) : "0.00"}
            </div>
          </div>
        </div>

        <!-- Equal Split Helper -->
        <div class="border-b border-border pb-4">
          <div class="flex items-center gap-1.5 font-body text-sm font-medium text-foreground">
            <Calculator class="size-3.5 text-muted-foreground" aria-hidden="true" />
            <span>按人数均摊试算工具</span>
          </div>
          <div class="mt-2.5 grid grid-cols-2 gap-2.5 sm:grid-cols-3 sm:items-end">
            <div class="space-y-1">
              <label for="split-people" class="block font-body text-sm text-muted-foreground">
                总人数 N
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
                己方承担份数 M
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
            <p class="mt-2 font-body text-sm text-muted-foreground">
              试算结果：同行应返还 <span class="num font-mono text-foreground">{formatCNY(formatCentsToDecimal(trialReimbursementCents))}</span>，己方净承担 <span class="num font-mono text-foreground">{formatCNY(formatCentsToDecimal(trialMyShareCents))}</span>（填入后可手动微调）
            </p>
          {:else}
            <p class="mt-2 font-body text-sm text-destructive-muted">
              请输入有效人数（N &gt; 0 且 0 ≤ M ≤ N）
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
                class="num pl-7 font-mono font-medium"
              />
            </div>
            {#if parsedSplitCents === null}
              <p role="alert" class="font-body text-sm text-destructive-muted">
                请用小数点分隔小数，最多 2 位，例如 12.50。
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
          <div class="font-body text-sm font-medium text-foreground">主账入账参数</div>

          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div class="space-y-1.5">
              <label for="settle-time" class="block font-body text-sm text-muted-foreground">
                入账时间{ledgerTimezoneLabel()}
              </label>
              <Input
                id="settle-time"
                type="datetime-local"
                bind:value={occurredAt}
                required
                class="num font-mono"
              />
            </div>

            <div class="space-y-1.5">
              <span class="block font-body text-sm text-muted-foreground">入账类别</span>
              <Select value={categoryId} onValueChange={(v) => (categoryId = v)}>
                <SelectTrigger aria-label="选择主账入账分类">
                  <span>
                    {#if selectedCategory}
                      {selectedCategory.emoji}{selectedCategory.name}
                    {:else}
                      选择支出分类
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
        <Button type="submit" disabled={submitting || splitInvalid}>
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
