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
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import Textarea from "@/components/ui/textarea.svelte";
  import {
    deriveKrakenCurrency,
    deriveWiseOutCurrency,
    formatBatchLabel,
    formatCostPeriodLabel,
    formatRate,
    generateNextBatchCode,
    RECORD_STATUS_LABELS,
    ROUTE_SOURCE_OPTIONS,
    ROUTE_TYPE_LABELS
  } from "@/components/kakeibo/offramp/formatters";
  import { saveOfframpBatch } from "@/lib/api";
  import { ledgerToday } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type {
    ComputedBatch,
    ComputedCostPeriod,
    OfframpRecordStatus,
    OfframpRouteType
  } from "@/lib/types";

  let {
    open = $bindable(false),
    editing = null,
    costPeriods = [],
    batches = [],
    onSaved
  }: {
    open?: boolean;
    editing?: ComputedBatch | null;
    costPeriods?: ComputedCostPeriod[];
    batches?: ComputedBatch[];
    onSaved: () => void;
  } = $props();

  let withdrawalDate = $state("");
  let routeSource = $state("GBP路");
  let routeType = $state<OfframpRouteType>("to_hkd");
  let recordStatus = $state<OfframpRecordStatus>("in_transit");
  let platform = $state("Kraken -> Wise");
  let startUsdt = $state("");
  let costPeriodCode = $state("");
  let krakenCurrency = $state("");
  let krakenGrossAmount = $state("");
  let krakenTradeFee = $state("");
  let krakenWithdrawFee = $state("");
  let wiseDepositAmount = $state("");
  let wiseArrivalAmount = $state("");
  let wiseFee = $state("");
  let effectivePoolDate = $state("");
  let note = $state("");
  let submitting = $state(false);
  let formError = $state<string | null>(null);

  const reversedPeriods = $derived([...costPeriods].reverse());
  const resolvedKrakenCurrency = $derived(deriveKrakenCurrency(routeSource, krakenCurrency));
  const resolvedWiseOutCurrency = $derived(deriveWiseOutCurrency(routeType));

  $effect(() => {
    if (!open) return;
    formError = null;
    submitting = false;
    if (editing) {
      withdrawalDate = editing.withdrawalDate;
      routeSource = editing.routeSource;
      routeType = editing.routeType;
      recordStatus = editing.recordStatus;
      platform = editing.platform;
      startUsdt = editing.startUsdt;
      costPeriodCode =
        reversedPeriods.length === 0
          ? formatCostPeriodLabel(editing.costPeriodCode)
          : editing.costPeriodCode;
      krakenCurrency = editing.krakenCurrency;
      krakenGrossAmount = editing.krakenGrossAmount ?? "";
      krakenTradeFee = editing.krakenTradeFee ?? "";
      krakenWithdrawFee = editing.krakenWithdrawFee ?? "";
      wiseDepositAmount = editing.wiseDepositAmount ?? "";
      wiseArrivalAmount = editing.wiseArrivalAmount ?? "";
      wiseFee = editing.wiseFee ?? "";
      effectivePoolDate = editing.effectivePoolDate ?? "";
      note = editing.note;
    } else {
      const today = ledgerToday();
      const dateStr = `${today.year}-${String(today.month).padStart(2, "0")}-${String(today.day).padStart(2, "0")}`;
      withdrawalDate = dateStr;
      routeSource = "GBP路";
      routeType = "to_hkd";
      recordStatus = "in_transit";
      platform = "Kraken -> Wise";
      startUsdt = "";
      costPeriodCode = reversedPeriods[0]?.periodCode ?? `${today.year}-${String(today.month).padStart(2, "0")}`;
      krakenCurrency = "";
      krakenGrossAmount = "";
      krakenTradeFee = "";
      krakenWithdrawFee = "";
      wiseDepositAmount = "";
      wiseArrivalAmount = "";
      wiseFee = "";
      effectivePoolDate = "";
      note = "";
    }
  });

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    formError = null;
    const resolvedBatchCode = editing
      ? editing.batchCode
      : generateNextBatchCode(
          withdrawalDate.trim(),
          batches.map((b) => b.batchCode)
        );
    if (!resolvedBatchCode) {
      formError = "请先填写有效的出金日期";
      return;
    }
    submitting = true;
    try {
      await saveOfframpBatch(
        {
          batchCode: resolvedBatchCode,
          withdrawalDate: withdrawalDate.trim(),
          routeSource,
          routeType,
          recordStatus,
          platform: platform.trim(),
          startUsdt: startUsdt.trim(),
          costPeriodCode: costPeriodCode.trim(),
          krakenCurrency: krakenCurrency.trim().toUpperCase(),
          krakenGrossAmount: krakenGrossAmount.trim() || null,
          krakenTradeFee: krakenTradeFee.trim() || null,
          krakenWithdrawFee: krakenWithdrawFee.trim() || null,
          wiseDepositAmount: wiseDepositAmount.trim() || null,
          wiseArrivalAmount: wiseArrivalAmount.trim() || null,
          wiseFee: wiseFee.trim() || null,
          effectivePoolDate: effectivePoolDate.trim() || null,
          note: note.trim()
        },
        editing?.id
      );
      const label = formatBatchLabel({
        withdrawalDate: withdrawalDate.trim(),
        routeSource,
        startUsdt: startUsdt.trim()
      });
      emitToast({
        level: "success",
        message: editing ? `已更新批次「${label}」` : `已新增出金批次「${label}」`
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
  <DialogContent size="md">
    <DialogHeader>
      <DialogTitle>{editing ? `编辑出金批次 · ${formatBatchLabel(editing)}` : "新增出金批次"}</DialogTitle>
      <DialogDescription>
        记录从 USDT 统一原池转出的批次。在途期间计入在途出金池，到账 HKD 后请切换为「只到 HKD」或「已完成」。
      </DialogDescription>
    </DialogHeader>

    <form onsubmit={handleSubmit} oninput={() => (formError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="b-date" class="block font-body text-sm font-medium text-foreground">出金日期</label>
            <Input id="b-date" type="date" bind:value={withdrawalDate} class="num" required />
          </div>
          <div class="space-y-1.5">
            <span class="block font-body text-sm font-medium text-foreground">路线来源</span>
            <Select bind:value={routeSource}>
              <SelectTrigger aria-label="选择路线来源"><span>{routeSource}</span></SelectTrigger>
              <SelectContent>
                {#each ROUTE_SOURCE_OPTIONS as opt (opt)}
                  <SelectItem value={opt} label={opt}>{opt}</SelectItem>
                {/each}
              </SelectContent>
            </Select>
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <span class="block font-body text-sm font-medium text-foreground">路线类型</span>
            <Select bind:value={routeType}>
              <SelectTrigger aria-label="选择路线类型"><span>{ROUTE_TYPE_LABELS[routeType]}</span></SelectTrigger>
              <SelectContent>
                <SelectItem value="to_hkd" label="先到 HKD">先到 HKD</SelectItem>
                <SelectItem value="direct_cny" label="直出 CNY">直出 CNY</SelectItem>
                {#if editing?.routeType === "direct_card_cny"}
                  <SelectItem value="direct_card_cny" label="直刷 CNY（旧口径）">直刷 CNY（旧口径）</SelectItem>
                {/if}
              </SelectContent>
            </Select>
          </div>

          <div class="space-y-1.5">
            <span class="block font-body text-sm font-medium text-foreground">记录状态</span>
            <Select bind:value={recordStatus}>
              <SelectTrigger aria-label="选择记录状态"><span>{RECORD_STATUS_LABELS[recordStatus]}</span></SelectTrigger>
              <SelectContent>
                <SelectItem value="in_transit" label="在途">在途</SelectItem>
                <SelectItem value="hkd_only" label="只到 HKD">只到 HKD</SelectItem>
                <SelectItem value="completed" label="已完成">已完成</SelectItem>
                <SelectItem value="void" label="作废">作废</SelectItem>
              </SelectContent>
            </Select>
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="b-usdt" class="block font-body text-sm font-medium text-foreground">起始 USDT</label>
            <Input
              id="b-usdt"
              type="text"
              inputmode="decimal"
              placeholder="2000.00"
              bind:value={startUsdt}
              class="num"
              required
            />
          </div>
          <div class="space-y-1.5">
            <span class="block font-body text-sm font-medium text-foreground">关联成本期次</span>
            {#if reversedPeriods.length > 0}
              <Select bind:value={costPeriodCode}>
                <SelectTrigger aria-label="选择关联成本期次"><span class="num">{costPeriodCode ? formatCostPeriodLabel(costPeriodCode) : "选择期次"}</span></SelectTrigger>
                <SelectContent>
                  {#each reversedPeriods as cp (cp.periodCode)}
                    <SelectItem value={cp.periodCode} label={formatCostPeriodLabel(cp.periodCode)}>
                      <span class="num">{formatCostPeriodLabel(cp.periodCode)}</span>
                      {#if cp.periodAutoAvg}
                        <span class="ml-2 text-xs text-muted-foreground num">均价 {formatRate(cp.periodAutoAvg, 4)}</span>
                      {/if}
                    </SelectItem>
                  {/each}
                </SelectContent>
              </Select>
            {:else}
              <Input type="text" placeholder="2026-12" bind:value={costPeriodCode} class="num" required />
            {/if}
          </div>
        </div>

        <div class="almanac-well space-y-3 p-3.5">
          <p class="font-display text-xs font-semibold tracking-wide text-muted-foreground">
            过程费用与到账（在途时可留空，到账后补全）
          </p>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <div class="space-y-1">
              <label for="b-kgross" class="block font-body text-xs text-muted-foreground">
                Kraken 到账额{resolvedKrakenCurrency ? ` (${resolvedKrakenCurrency})` : ""}
              </label>
              <Input
                id="b-kgross"
                type="text"
                inputmode="decimal"
                placeholder={resolvedKrakenCurrency || "GBP / EUR"}
                bind:value={krakenGrossAmount}
                class="num"
              />
            </div>
            <div class="space-y-1">
              <label for="b-ktrade" class="block font-body text-xs text-muted-foreground">
                Kraken 交易费{resolvedKrakenCurrency ? ` (${resolvedKrakenCurrency})` : ""}
              </label>
              <Input id="b-ktrade" type="text" inputmode="decimal" placeholder="0.00" bind:value={krakenTradeFee} class="num" />
            </div>
            <div class="space-y-1">
              <label for="b-kwith" class="block font-body text-xs text-muted-foreground">
                Kraken 提现费{resolvedKrakenCurrency ? ` (${resolvedKrakenCurrency})` : ""}
              </label>
              <Input id="b-kwith" type="text" inputmode="decimal" placeholder="0.00" bind:value={krakenWithdrawFee} class="num" />
            </div>
          </div>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <div class="space-y-1">
              <label for="b-wdep" class="block font-body text-xs text-muted-foreground">
                Wise 入金金额{resolvedKrakenCurrency ? ` (${resolvedKrakenCurrency})` : ""}
              </label>
              <Input
                id="b-wdep"
                type="text"
                inputmode="decimal"
                placeholder={resolvedKrakenCurrency || "GBP / EUR"}
                bind:value={wiseDepositAmount}
                class="num"
              />
            </div>
            <div class="space-y-1">
              <label for="b-warr" class="block font-body text-xs text-muted-foreground">
                Wise 到账{resolvedWiseOutCurrency ? ` (${resolvedWiseOutCurrency})` : ""}
              </label>
              <Input id="b-warr" type="text" inputmode="decimal" placeholder="到账总额" bind:value={wiseArrivalAmount} class="num" />
            </div>
            <div class="space-y-1">
              <label for="b-wfee" class="block font-body text-xs text-muted-foreground">
                Wise 出金费{resolvedWiseOutCurrency ? ` (${resolvedWiseOutCurrency})` : ""}
              </label>
              <Input id="b-wfee" type="text" inputmode="decimal" placeholder="0.00" bind:value={wiseFee} class="num" />
            </div>
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div class="space-y-1.5">
            <label for="b-pooldate" class="block font-body text-sm font-medium text-foreground">
              实际入池日（选填）
            </label>
            <Input id="b-pooldate" type="date" bind:value={effectivePoolDate} class="num" />
          </div>
          <div class="space-y-1.5">
            <label for="b-kcur" class="block font-body text-sm font-medium text-foreground">
              Kraken 币种（选填）
            </label>
            <Input
              id="b-kcur"
              type="text"
              placeholder={routeSource === "EUR路" ? "默认 EUR" : routeSource === "GBP路" ? "默认 GBP" : routeSource === "ether.fi" ? "默认 USD" : "例如 JPY"}
              bind:value={krakenCurrency}
              class="num"
            />
          </div>
          <div class="space-y-1.5">
            <label for="b-platform" class="block font-body text-sm font-medium text-foreground">路径说明</label>
            <Input id="b-platform" type="text" placeholder="Kraken -> Wise" bind:value={platform} />
          </div>
        </div>

        <div class="space-y-1.5">
          <label for="b-note" class="block font-body text-sm font-medium text-foreground">备注</label>
          <Textarea id="b-note" rows={2} placeholder="选填说明…" bind:value={note} />
        </div>
      </DialogBody>

      <DialogFooter error={formError}>
        <Button type="button" variant="outline" disabled={submitting} onclick={() => (open = false)}>
          取消
        </Button>
        <Button type="submit" disabled={submitting}>
          {#if submitting}<Spinner class="size-4" />{/if}
          <span>{editing ? "保存修改" : "保存批次"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
