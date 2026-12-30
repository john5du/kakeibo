<script lang="ts">
  import { untrack } from "svelte";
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
  import {
    saveOfframpCashbackRule,
    saveOfframpChannel,
    saveOfframpReconciliation
  } from "@/lib/api";
  import { ledgerToday } from "@/lib/format";
  import {
    defaultChannelCurrenciesForScope,
    validateChannelSyncCurrencies
  } from "@/lib/offramp-sync";
  import { emitToast } from "@/lib/toast";
  import type {
    Account,
    ComputedReconciliation,
    OfframpCashbackRule,
    OfframpChannel,
    OfframpUsageScope
  } from "@/lib/types";

  let {
    channelDialogOpen = $bindable(false),
    editingChannel = null,
    ruleDialogOpen = $bindable(false),
    editingRule = null,
    presetRuleChannel = null,
    reconDialogOpen = $bindable(false),
    editingRecon = null,
    channels = [],
    accounts = [],
    onSaved
  }: {
    channelDialogOpen?: boolean;
    editingChannel?: OfframpChannel | null;
    ruleDialogOpen?: boolean;
    editingRule?: OfframpCashbackRule | null;
    presetRuleChannel?: string | null;
    reconDialogOpen?: boolean;
    editingRecon?: ComputedReconciliation | null;
    channels?: OfframpChannel[];
    accounts?: Account[];
    onSaved: () => void;
  } = $props();

  // --- Channel form ---
  let chCode = $state("");
  let chName = $state("");
  let chScope = $state<OfframpUsageScope>("hkd");
  let chCurrency = $state("HKD");
  let chSyncCurrencies = $state("HKD");
  let chAccountId = $state("none");
  let chBusy = $state(false);
  let chError = $state<string | null>(null);
  let lastChScope: OfframpUsageScope = "hkd";

  $effect(() => {
    if (!channelDialogOpen) return;
    chError = null;
    chBusy = false;
    if (editingChannel) {
      chCode = editingChannel.code;
      chName = editingChannel.name;
      chScope = editingChannel.usageScope;
      lastChScope = editingChannel.usageScope;
      chCurrency = editingChannel.currency;
      chSyncCurrencies = editingChannel.syncCurrencies;
      chAccountId = editingChannel.accountId ? String(editingChannel.accountId) : "none";
    } else {
      chCode = "";
      chName = "";
      chScope = "hkd";
      lastChScope = "hkd";
      chCurrency = "HKD";
      chSyncCurrencies = "HKD";
      chAccountId = "none";
    }
  });

  $effect(() => {
    if (!channelDialogOpen) return;
    const scope = chScope;
    untrack(() => {
      if (scope !== lastChScope) {
        lastChScope = scope;
        const defaults = defaultChannelCurrenciesForScope(scope);
        chCurrency = defaults.currency;
        chSyncCurrencies = defaults.syncCurrencies;
      }
    });
  });

  async function submitChannel(e: SubmitEvent) {
    e.preventDefault();
    chError = null;
    const curErr = validateChannelSyncCurrencies(chScope, chSyncCurrencies);
    if (curErr) {
      chError = curErr;
      return;
    }
    const defaults = defaultChannelCurrenciesForScope(chScope);
    const resolvedCurrency = chCurrency.trim().toUpperCase() || defaults.currency;
    const resolvedSync = chSyncCurrencies.trim().toUpperCase() || defaults.syncCurrencies;
    chBusy = true;
    try {
      await saveOfframpChannel(
        {
          code: chCode.trim(),
          name: chName.trim() || chCode.trim(),
          usageScope: chScope,
          currency: resolvedCurrency,
          syncCurrencies: resolvedSync,
          accountId: chAccountId === "none" ? null : Number(chAccountId)
        },
        editingChannel?.id
      );
      emitToast({ level: "success", message: editingChannel ? "渠道配置已更新" : "已新增渠道" });
      channelDialogOpen = false;
      onSaved();
    } catch (err) {
      chError = err instanceof Error ? err.message : "保存失败";
    } finally {
      chBusy = false;
    }
  }

  // --- Cashback rule form ---
  let rChannel = $state("ether.fi");
  let rDate = $state("");
  let rRatePct = $state("");
  let rNote = $state("");
  let rBusy = $state(false);
  let rError = $state<string | null>(null);

  $effect(() => {
    if (!ruleDialogOpen) return;
    rError = null;
    rBusy = false;
    if (editingRule) {
      rChannel = editingRule.channelCode;
      rDate = editingRule.effectiveDate;
      rRatePct = String(Number((Number(editingRule.rate) * 100).toFixed(4)));
      rNote = editingRule.note;
    } else {
      const today = ledgerToday();
      rChannel =
        presetRuleChannel ??
        channels.find((c) => c.code === "ether.fi")?.code ??
        channels[0]?.code ??
        "ether.fi";
      rDate = `${today.year}-${String(today.month).padStart(2, "0")}-${String(today.day).padStart(2, "0")}`;
      rRatePct = "";
      rNote = "";
    }
  });

  async function submitRule(e: SubmitEvent) {
    e.preventDefault();
    rError = null;
    rBusy = true;
    try {
      await saveOfframpCashbackRule(
        {
          channelCode: rChannel,
          effectiveDate: rDate.trim(),
          rate: `${rRatePct.trim()}%`,
          note: rNote.trim()
        },
        editingRule?.id
      );
      emitToast({ level: "success", message: editingRule ? "返现规则已更新" : "已新增返现规则" });
      ruleDialogOpen = false;
      onSaved();
    } catch (err) {
      rError = err instanceof Error ? err.message : "保存失败";
    } finally {
      rBusy = false;
    }
  }

  // --- Reconciliation form ---
  const reconChannels = $derived.by(() => {
    const usdt = channels.filter((c) => c.usageScope === "usdt");
    return usdt.length > 0 ? usdt : channels;
  });
  let recChannel = $state("ether.fi");
  let recDate = $state("");
  let recAppUsd = $state("");
  let recRedeemedUsdc = $state("");
  let recUnredeemedUsd = $state("");
  let recTokenQty = $state("");
  let recNote = $state("");
  let recBusy = $state(false);
  let recError = $state<string | null>(null);

  $effect(() => {
    if (!reconDialogOpen) return;
    recError = null;
    recBusy = false;
    if (editingRecon) {
      recChannel = editingRecon.channelCode;
      recDate = editingRecon.reconcileDate;
      recAppUsd = editingRecon.appTotalCashbackUsd;
      recRedeemedUsdc = editingRecon.redeemedUsdc;
      recUnredeemedUsd = editingRecon.unredeemedUsd;
      recTokenQty = editingRecon.redeemedTokenQty ?? "";
      recNote = editingRecon.note;
    } else {
      const today = ledgerToday();
      recChannel = reconChannels.find((c) => c.code === "ether.fi")?.code ?? reconChannels[0]?.code ?? "ether.fi";
      recDate = `${today.year}-${String(today.month).padStart(2, "0")}-${String(today.day).padStart(2, "0")}`;
      recAppUsd = "";
      recRedeemedUsdc = "";
      recUnredeemedUsd = "";
      recTokenQty = "";
      recNote = "";
    }
  });

  async function submitRecon(e: SubmitEvent) {
    e.preventDefault();
    recError = null;
    recBusy = true;
    try {
      await saveOfframpReconciliation(
        {
          channelCode: recChannel,
          reconcileDate: recDate.trim(),
          appTotalCashbackUsd: recAppUsd.trim(),
          redeemedUsdc: recRedeemedUsdc.trim(),
          unredeemedUsd: recUnredeemedUsd.trim(),
          redeemedTokenQty: recTokenQty.trim() || null,
          note: recNote.trim()
        },
        editingRecon?.id
      );
      emitToast({ level: "success", message: editingRecon ? "核对记录已更新" : "已记录返现兑换快照" });
      reconDialogOpen = false;
      onSaved();
    } catch (err) {
      recError = err instanceof Error ? err.message : "保存失败";
    } finally {
      recBusy = false;
    }
  }
</script>

<!-- 1. Channel Binding / Create Dialog -->
<Dialog bind:open={channelDialogOpen}>
  <DialogContent size="sm">
    <DialogHeader>
      <DialogTitle>{editingChannel ? `配置渠道 ${editingChannel.code}` : "新增出金消费渠道"}</DialogTitle>
      <DialogDescription>
        绑定 Kakeibo 外币账户后，在新增资金去向时可一键同步主账本 + 旅行明细消费汇总。
      </DialogDescription>
    </DialogHeader>
    <form onsubmit={submitChannel} oninput={() => (chError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="grid grid-cols-2 gap-3">
          <div class="space-y-1.5">
            <label for="ch-code" class="block font-body text-sm font-medium text-foreground">渠道标识</label>
            <Input id="ch-code" type="text" placeholder="HSBC" bind:value={chCode} required />
          </div>
          <div class="space-y-1.5">
            <label for="ch-name" class="block font-body text-sm font-medium text-foreground">显示名称</label>
            <Input id="ch-name" type="text" placeholder="汇丰借记卡" bind:value={chName} required />
          </div>
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div class="space-y-1.5">
            <span class="block font-body text-sm font-medium text-foreground">归属池类型</span>
            <Select bind:value={chScope}>
              <SelectTrigger><span>{chScope === "hkd" ? "HKD 池" : "USDT 直刷"}</span></SelectTrigger>
              <SelectContent>
                <SelectItem value="hkd" label="HKD 池">HKD 池</SelectItem>
                <SelectItem value="usdt" label="USDT 直刷">USDT 直刷</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div class="space-y-1.5">
            <label for="ch-cur" class="block font-body text-sm font-medium text-foreground">同步匹配币种</label>
            <Input
              id="ch-cur"
              type="text"
              placeholder={chScope === "hkd" ? "HKD" : "USD,USDC,USDT"}
              bind:value={chSyncCurrencies}
              class="num"
            />
            <p class="font-body text-[11px] text-muted-foreground">
              {chScope === "hkd" ? "HKD 池仅支持匹配 HKD" : "仅支持等值币种：USD, USDC, USDT"}
            </p>
          </div>
        </div>

        <div class="space-y-1.5">
          <span class="block font-body text-sm font-medium text-foreground">绑定 Kakeibo 记账账户</span>
          <Select bind:value={chAccountId}>
            <SelectTrigger>
              <span>
                {chAccountId === "none"
                  ? "暂不绑定"
                  : accounts.find((a) => String(a.id) === chAccountId)?.name ?? "选择账户"}
              </span>
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="none" label="暂不绑定">暂不绑定</SelectItem>
              {#each accounts as acc (acc.id)}
                <SelectItem value={String(acc.id)} label={acc.name}>
                  {acc.name}（{acc.defaultCurrency}）
                </SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>
      </DialogBody>
      <DialogFooter error={chError}>
        <Button type="button" variant="outline" disabled={chBusy} onclick={() => (channelDialogOpen = false)}>取消</Button>
        <Button type="submit" disabled={chBusy}>
          {#if chBusy}<Spinner class="size-4" />{/if}
          <span>保存配置</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>

<!-- 2. Cashback Rate Rule Dialog -->
<Dialog bind:open={ruleDialogOpen}>
  <DialogContent size="sm">
    <DialogHeader>
      <DialogTitle>{editingRule ? "编辑返现规则" : "新增返现规则"}</DialogTitle>
      <DialogDescription>
        调整返现率时请保留历史记录并按新日期追加，系统将自动按生效日期分段核算。
      </DialogDescription>
    </DialogHeader>
    <form onsubmit={submitRule} oninput={() => (rError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="space-y-1.5">
          <span class="block font-body text-sm font-medium text-foreground">渠道</span>
          <Select bind:value={rChannel}>
            <SelectTrigger><span>{rChannel}</span></SelectTrigger>
            <SelectContent>
              {#each channels as ch (ch.code)}
                <SelectItem value={ch.code} label={ch.code}>{ch.code}（{ch.name}）</SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div class="space-y-1.5">
            <label for="rule-date" class="block font-body text-sm font-medium text-foreground">生效日期</label>
            <Input id="rule-date" type="date" bind:value={rDate} class="num" required />
          </div>
          <div class="space-y-1.5">
            <label for="rule-pct" class="block font-body text-sm font-medium text-foreground">返现率（%）</label>
            <Input id="rule-pct" type="text" inputmode="decimal" placeholder="例如 3 或 1.5" bind:value={rRatePct} class="num" required />
          </div>
        </div>
        <div class="space-y-1.5">
          <label for="rule-note" class="block font-body text-sm font-medium text-foreground">备注</label>
          <Input id="rule-note" type="text" placeholder="选填说明…" bind:value={rNote} />
        </div>
      </DialogBody>
      <DialogFooter error={rError}>
        <Button type="button" variant="outline" disabled={rBusy} onclick={() => (ruleDialogOpen = false)}>取消</Button>
        <Button type="submit" disabled={rBusy}>
          {#if rBusy}<Spinner class="size-4" />{/if}
          <span>保存规则</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>

<!-- 3. Cashback Redemption Reconciliation Dialog -->
<Dialog bind:open={reconDialogOpen}>
  <DialogContent size="sm">
    <DialogHeader>
      <DialogTitle>{editingRecon ? "编辑返现兑换核对" : "新增返现兑换核对快照"}</DialogTitle>
      <DialogDescription>
        按渠道独立核对代币返现兑换实得与未兑换折合差额，不反写原池库存。
      </DialogDescription>
    </DialogHeader>
    <form onsubmit={submitRecon} oninput={() => (recError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="space-y-1.5">
          <span class="block font-body text-sm font-medium text-foreground">渠道</span>
          <Select bind:value={recChannel}>
            <SelectTrigger><span>{recChannel}</span></SelectTrigger>
            <SelectContent>
              {#each reconChannels as ch (ch.code)}
                <SelectItem value={ch.code} label={ch.code}>{ch.code}（{ch.name}）</SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div class="space-y-1.5">
            <label for="rec-date" class="block font-body text-sm font-medium text-foreground">核对日期</label>
            <Input id="rec-date" type="date" bind:value={recDate} class="num" required />
          </div>
          <div class="space-y-1.5">
            <label for="rec-app" class="block font-body text-sm font-medium text-foreground">App 累计返现 (USD)</label>
            <Input id="rec-app" type="text" inputmode="decimal" placeholder="0.00" bind:value={recAppUsd} class="num" required />
          </div>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div class="space-y-1.5">
            <label for="rec-red" class="block font-body text-sm font-medium text-foreground">累计兑换实得 USDC</label>
            <Input id="rec-red" type="text" inputmode="decimal" placeholder="0.00" bind:value={recRedeemedUsdc} class="num" required />
          </div>
          <div class="space-y-1.5">
            <label for="rec-unred" class="block font-body text-sm font-medium text-foreground">未兑换折合 (USD)</label>
            <Input id="rec-unred" type="text" inputmode="decimal" placeholder="0.00" bind:value={recUnredeemedUsd} class="num" required />
          </div>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div class="space-y-1.5">
            <label for="rec-tok" class="block font-body text-sm font-medium text-foreground">累计已兑换代币数（选填）</label>
            <Input id="rec-tok" type="text" inputmode="decimal" placeholder="0.0000" bind:value={recTokenQty} class="num" />
          </div>
          <div class="space-y-1.5">
            <label for="rec-note" class="block font-body text-sm font-medium text-foreground">备注</label>
            <Input id="rec-note" type="text" placeholder="选填…" bind:value={recNote} />
          </div>
        </div>
      </DialogBody>
      <DialogFooter error={recError}>
        <Button type="button" variant="outline" disabled={recBusy} onclick={() => (reconDialogOpen = false)}>取消</Button>
        <Button type="submit" disabled={recBusy}>
          {#if recBusy}<Spinner class="size-4" />{/if}
          <span>保存快照</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
