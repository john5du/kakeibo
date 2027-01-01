<script lang="ts">
  import { Plus } from "@lucide/svelte";

  import SettingsEntry from "@/components/kakeibo/settings-entry.svelte";
  import { Button } from "@/components/ui/button";
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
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
  import { createAccount, deleteAccount, reorderAccounts, updateAccount } from "@/lib/api";
  import { currencyOptions } from "@/lib/entry";
  import {
    calculateAccountFeeCents,
    feeRateToPercentInput,
    formatCentsToDecimal,
    formatCNY,
    MAX_ENTRY_UNITS,
    normalizeDecimal,
    parseDecimalToCents,
    parseFeeRateToScaled
  } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type { Account } from "@/lib/types";

  let {
    accounts,
    onBootstrapChanged
  }: {
    accounts: Account[];
    onBootstrapChanged: () => Promise<void> | void;
  } = $props();

  let accDialogOpen = $state(false);
  let editingAcc = $state<Account | null>(null);
  let accName = $state("");
  let accCurrency = $state("CNY");
  let accFeeEnabled = $state(false);
  let accFeeRatePct = $state("");
  let accFeeThresholdCny = $state("");
  let accFormError = $state<string | null>(null);
  let accSaving = $state(false);
  let accDeleting = $state<Account | null>(null);
  let accDeleteOpen = $state(false);
  let accDeleteBusy = $state(false);
  let accReorderBusy = $state(false);

  const sortedAccounts = $derived([...accounts].sort((a, b) => a.sortOrder - b.sortOrder));
  const accountCurrencyOptions = $derived(currencyOptions(editingAcc?.defaultCurrency, accCurrency));

  const accFeePreview = $derived.by(() => {
    if (!accFeeEnabled) return null;
    const rateScaled = parseFeeRateToScaled(accFeeRatePct.trim() ? `${accFeeRatePct.trim()}%` : "");
    if (!rateScaled || rateScaled <= 0) return null;
    const thresholdCents = accFeeThresholdCny.trim()
      ? parseDecimalToCents(accFeeThresholdCny.trim())
      : 0;
    if (thresholdCents === null || thresholdCents < 0 || thresholdCents > MAX_ENTRY_UNITS) return null;
    // Choose a clean sample principal above threshold (e.g. ¥300 for ¥200 threshold, ¥100 for ¥0).
    const sampleActual = thresholdCents > 0
      ? Math.ceil((thresholdCents + 10_000) / 10_000) * 10_000
      : 10_000;
    const scale = 1_000_000n;
    const rawFee = (2n * BigInt(sampleActual) * BigInt(rateScaled) + scale) / (2n * scale);
    const sampleTotal = sampleActual + Number(rawFee);
    const { feeCents, actualCents } = calculateAccountFeeCents(sampleTotal, {
      feeEnabled: true,
      feeRate: `${accFeeRatePct.trim()}%`,
      feeThresholdCny: formatCentsToDecimal(thresholdCents)
    });
    if (feeCents <= 0) return null;
    return {
      total: formatCNY(formatCentsToDecimal(sampleTotal)),
      actual: formatCNY(formatCentsToDecimal(actualCents)),
      fee: formatCNY(formatCentsToDecimal(feeCents))
    };
  });

  function openCreateAccount() {
    editingAcc = null;
    accName = "";
    accCurrency = "CNY";
    accFeeEnabled = false;
    accFeeRatePct = "";
    accFeeThresholdCny = "";
    accFormError = null;
    accDialogOpen = true;
  }

  function openEditAccount(acc: Account) {
    editingAcc = acc;
    accName = acc.name;
    accCurrency = (acc.defaultCurrency || "CNY").trim().toUpperCase() || "CNY";
    accFeeEnabled = Boolean(acc.feeEnabled);
    accFeeRatePct = feeRateToPercentInput(acc.feeRate);
    const thresholdCents = parseDecimalToCents(acc.feeThresholdCny ?? "0") ?? 0;
    accFeeThresholdCny = thresholdCents > 0
      ? (thresholdCents % 100 === 0 ? String(thresholdCents / 100) : acc.feeThresholdCny)
      : "";
    accFormError = null;
    accDialogOpen = true;
  }

  async function handleSaveAccount(event: SubmitEvent) {
    event.preventDefault();
    accFormError = null;
    if (!accName.trim()) {
      accFormError = "请输入账户名称。";
      return;
    }

    const rateInput = accFeeRatePct.trim();
    const rateScaled = rateInput ? parseFeeRateToScaled(`${rateInput}%`) : 0;
    if (accFeeEnabled) {
      if (rateScaled === null || rateScaled <= 0) {
        accFormError = "费率须在 0% ~ 100% 之间（最多 4 位小数）。";
        return;
      }
    } else if (rateInput && rateScaled === null) {
      accFormError = "手续费比例格式无效。";
      return;
    }

    const thresholdInput = accFeeThresholdCny.trim();
    const thresholdCents = thresholdInput ? parseDecimalToCents(thresholdInput) : 0;
    if (thresholdCents === null || thresholdCents < 0) {
      accFormError = "阈值须为非负数（最多 2 位小数）。";
      return;
    }

    if (thresholdCents > MAX_ENTRY_UNITS) {
      accFormError = "手续费阈值不能超过 9,999,999,999.99 元。";
      return;
    }
    const feePayload = {
      feeEnabled: accFeeEnabled,
      feeRate: rateInput ? `${normalizeDecimal(rateInput)}%` : "0",
      feeThresholdCny: formatCentsToDecimal(thresholdCents)
    };

    accSaving = true;
    try {
      if (editingAcc) {
        await updateAccount(editingAcc.id, {
          name: accName.trim(),
          defaultCurrency: accCurrency,
          ...feePayload
        });
        emitToast({ level: "success", message: "账户已更新" });
      } else {
        await createAccount({
          name: accName.trim(),
          defaultCurrency: accCurrency,
          ...feePayload
        });
        emitToast({ level: "success", message: "账户已创建" });
      }
      accDialogOpen = false;
      await onBootstrapChanged();
    } catch (err) {
      accFormError = err instanceof Error ? err.message : "保存账户失败";
    } finally {
      accSaving = false;
    }
  }

  async function toggleAccountActive(acc: Account, next: boolean) {
    try {
      const { pausedRecurringRules } = await updateAccount(acc.id, { isActive: next });
      await onBootstrapChanged();
      emitToast({
        level: "success",
        message: next
          ? `已启用账户「${acc.name}」`
          : `已停用账户「${acc.name}」` + (pausedRecurringRules ? `，已暂停 ${pausedRecurringRules} 条自动记账规则` : "")
      });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "更新账户状态失败"
      });
    }
  }

  async function moveAccount(index: number, delta: -1 | 1) {
    const target = index + delta;
    if (target < 0 || target >= sortedAccounts.length || accReorderBusy) return;
    const reordered = [...sortedAccounts];
    const [moved] = reordered.splice(index, 1);
    reordered.splice(target, 0, moved);
    accReorderBusy = true;
    try {
      await reorderAccounts(reordered.map((item) => item.id));
      await onBootstrapChanged();
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "调整排序失败"
      });
    } finally {
      accReorderBusy = false;
    }
  }

  async function confirmDeleteAccount() {
    if (!accDeleting) return;
    accDeleteBusy = true;
    try {
      await deleteAccount(accDeleting.id);
      accDeleteOpen = false;
      accDeleting = null;
      await onBootstrapChanged();
      emitToast({ level: "success", message: "账户已删除" });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "删除失败（已有流水引用请改用停用）"
      });
    } finally {
      accDeleteBusy = false;
    }
  }
</script>

<section class="space-y-2.5">
  <div class="flex items-center justify-between gap-3">
    <div class="flex items-baseline gap-2">
      <h2 class="font-display text-base font-semibold text-foreground">支付账户</h2>
      <span class="num font-mono text-xs text-muted-foreground">{sortedAccounts.length}</span>
    </div>
    <Button type="button" size="sm" onclick={openCreateAccount}>
      <Plus class="size-3.5" aria-hidden="true" />
      <span>新增账户</span>
    </Button>
  </div>

  <div class="almanac-sheet divide-y divide-border overflow-hidden">
    {#each sortedAccounts as acc, idx (acc.id)}
      <SettingsEntry
        item={acc}
        index={idx}
        count={sortedAccounts.length}
        reordering={accReorderBusy}
        onMove={(delta) => moveAccount(idx, delta)}
        onToggle={(value) => toggleAccountActive(acc, value)}
        onEdit={() => openEditAccount(acc)}
        onDelete={() => {
          accDeleting = acc;
          accDeleteOpen = true;
        }}
      />
    {:else}
      <p class="empty-state px-4 py-6 text-center text-sm text-muted-foreground">暂无支付账户</p>
    {/each}
  </div>
</section>

<!-- Account Create/Edit Dialog -->
<Dialog bind:open={accDialogOpen}>
  <DialogContent size="sm" busy={accSaving}>
    <DialogHeader>
      <DialogTitle>{editingAcc ? "编辑账户" : "新增账户"}</DialogTitle>
      <DialogDescription>外币账户可录入原币，手续费可选。</DialogDescription>
    </DialogHeader>
    <form onsubmit={handleSaveAccount} oninput={() => (accFormError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="space-y-1.5">
          <label for="acc-name" class="block font-body text-sm font-medium text-foreground">账户名称</label>
          <Input id="acc-name" bind:value={accName} placeholder="例如：微信、银行卡、走U账户" required />
        </div>
        <div class="space-y-1.5">
          <span class="block font-body text-sm font-medium text-foreground">默认币种</span>
          <Select value={accCurrency} onValueChange={(v) => (accCurrency = v)}>
            <SelectTrigger aria-label="选择默认币种">
              <span class="font-mono">{accCurrency}</span>
            </SelectTrigger>
            <SelectContent>
              {#each accountCurrencyOptions as cur (cur)}
                <SelectItem value={cur} label={cur}>
                  <span class="font-mono">{cur}</span>
                </SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>

        <div class="space-y-3 border-t border-border pt-3.5">
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0 space-y-0.5">
              <span class="block font-body text-sm font-medium text-foreground">交易手续费</span>
              <p class="font-body text-xs leading-relaxed text-muted-foreground">
                超阈值时按实付反推手续费。
              </p>
            </div>
            <Switch
              checked={accFeeEnabled}
              onCheckedChange={(checked) => {
                accFeeEnabled = checked;
                accFormError = null;
              }}
              aria-label="启用交易手续费"
              class="mt-0.5 shrink-0"
            />
          </div>

          {#if accFeeEnabled}
            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div class="min-w-0 space-y-1">
                <label for="acc-fee-rate" class="block font-body text-sm text-muted-foreground">费率</label>
                <div class="relative">
                  <Input
                    id="acc-fee-rate"
                    type="text"
                    inputmode="decimal"
                    placeholder="例如：3"
                    bind:value={accFeeRatePct}
                    size="sm"
                    class="num pr-7 font-mono"
                    required
                  />
                  <span
                    class="pointer-events-none absolute top-1/2 right-2.5 -translate-y-1/2 font-mono text-xs text-muted-foreground"
                    aria-hidden="true"
                  >
                    %
                  </span>
                </div>
              </div>

              <div class="min-w-0 space-y-1">
                <label for="acc-fee-threshold" class="block font-body text-sm text-muted-foreground">起收阈值 (CNY)</label>
                <div class="relative">
                  <span
                    class="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 font-mono text-xs text-muted-foreground"
                    aria-hidden="true"
                  >
                    ¥
                  </span>
                  <Input
                    id="acc-fee-threshold"
                    type="text"
                    inputmode="decimal"
                    placeholder="0 为全额收取"
                    bind:value={accFeeThresholdCny}
                    size="sm"
                    class="num pl-6 font-mono"
                  />
                </div>
              </div>
            </div>

            {#if accFeePreview}
              <p class="rounded-card border border-border bg-surface-subtle/60 px-2.5 py-1.5 font-body text-xs text-muted-foreground">
                示例：实付 <span class="num font-mono text-foreground">{accFeePreview.total}</span> →
                实价 <span class="num font-mono text-foreground">{accFeePreview.actual}</span> +
                费 <span class="num font-mono text-foreground">{accFeePreview.fee}</span>
              </p>
            {/if}
          {/if}
        </div>
      </DialogBody>
      <DialogFooter error={accFormError}>
        <Button type="submit" disabled={accSaving}>
          {#if accSaving}
            <Spinner class="size-4" />
          {/if}
          <span>{editingAcc ? "保存" : "创建"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>

<ConfirmDialog
  bind:open={accDeleteOpen}
  title="删除账户"
  description={accDeleting
    ? `确定删除「${accDeleting.name}」？已有流水的账户请改用停用。`
    : "确定删除该账户？"}
  confirmLabel="确认删除"
  busy={accDeleteBusy}
  onConfirm={confirmDeleteAccount}
/>
