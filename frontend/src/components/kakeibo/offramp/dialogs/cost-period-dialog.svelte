<script lang="ts">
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
  import Textarea from "@/components/ui/textarea.svelte";
  import { formatCostPeriodLabel } from "@/components/kakeibo/offramp/formatters";
  import { saveOfframpCostPeriod } from "@/lib/api";
  import { ledgerToday } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type { ComputedCostPeriod } from "@/lib/types";

  let {
    open = $bindable(false),
    editing = null,
    presetZeroMonth = false,
    onSaved
  }: {
    open?: boolean;
    editing?: ComputedCostPeriod | null;
    presetZeroMonth?: boolean;
    onSaved: () => void;
  } = $props();

  let periodCode = $state("");
  let investedCny = $state("");
  let purchasedUsdt = $state("");
  let manualOutCost = $state("");
  let note = $state("");
  let submitting = $state(false);
  let formError = $state<string | null>(null);

  $effect(() => {
    if (!open) return;
    formError = null;
    submitting = false;
    if (editing) {
      periodCode = formatCostPeriodLabel(editing.periodCode);
      investedCny = editing.investedCny;
      purchasedUsdt = editing.purchasedUsdt;
      manualOutCost = editing.manualOutCost ?? "";
      note = editing.note;
    } else {
      const today = ledgerToday();
      periodCode = `${today.year}-${String(today.month).padStart(2, "0")}`;
      investedCny = presetZeroMonth ? "0.00" : "";
      purchasedUsdt = presetZeroMonth ? "0.00" : "";
      manualOutCost = "";
      note = presetZeroMonth ? "本月无买入，供直刷结转" : "";
    }
  });

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    formError = null;
    submitting = true;
    try {
      await saveOfframpCostPeriod(
        {
          periodCode: periodCode.trim(),
          investedCny: investedCny.trim() || "0",
          purchasedUsdt: purchasedUsdt.trim() || "0",
          manualOutCost: manualOutCost.trim() || null,
          note: note.trim()
        },
        editing?.id
      );
      const displayMonth = formatCostPeriodLabel(periodCode.trim());
      emitToast({
        level: "success",
        message: editing ? `已更新期次「${displayMonth}」` : `已创建期次「${displayMonth}」`
      });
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
  <DialogContent size="sm">
    <DialogHeader>
      <DialogTitle>{editing ? "编辑成本期次" : presetZeroMonth ? "补 0 买入月" : "新增成本期次"}</DialogTitle>
      <DialogDescription>
        按月记录人民币买入 USDT 投入。无买入但存在加密卡直刷的月份请填 0 / 0。
      </DialogDescription>
    </DialogHeader>

    <form onsubmit={handleSubmit} oninput={() => (formError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="space-y-1.5">
          <label for="cp-code" class="block font-body text-sm font-medium text-foreground">
            期次月份（YYYY-MM）
          </label>
          <Input
            id="cp-code"
            type="text"
            placeholder="2026-12"
            bind:value={periodCode}
            class="num"
            required
          />
        </div>

        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="cp-cny" class="block font-body text-sm font-medium text-foreground">
              本月投入 CNY
            </label>
            <Input
              id="cp-cny"
              type="text"
              inputmode="decimal"
              placeholder="0.00"
              bind:value={investedCny}
              class="num"
              required
            />
          </div>
          <div class="space-y-1.5">
            <label for="cp-usdt" class="block font-body text-sm font-medium text-foreground">
              本月入池 USDT
            </label>
            <Input
              id="cp-usdt"
              type="text"
              inputmode="decimal"
              placeholder="0.00"
              bind:value={purchasedUsdt}
              class="num"
              required
            />
          </div>
        </div>

        <div class="space-y-1.5">
          <label for="cp-manual" class="block font-body text-sm font-medium text-foreground">
            手动转出成本 CNY/USDT（选填）
          </label>
          <Input
            id="cp-manual"
            type="text"
            inputmode="decimal"
            placeholder="留空则自动采用移动加权均价"
            bind:value={manualOutCost}
            class="num"
          />
          <p class="font-body text-xs text-muted-foreground">
            仅覆盖本期出金批次转出成本，不影响加密卡直刷（直刷始终取上月末均价）。清空库存时请留空。
          </p>
        </div>

        <div class="space-y-1.5">
          <label for="cp-note" class="block font-body text-sm font-medium text-foreground">备注</label>
          <Textarea id="cp-note" rows={2} placeholder="选填说明…" bind:value={note} />
        </div>
      </DialogBody>

      <DialogFooter error={formError}>
        <Button type="button" variant="outline" disabled={submitting} onclick={() => (open = false)}>
          取消
        </Button>
        <Button type="submit" disabled={submitting}>
          {#if submitting}<Spinner class="size-4" />{/if}
          <span>{editing ? "保存修改" : "保存期次"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
