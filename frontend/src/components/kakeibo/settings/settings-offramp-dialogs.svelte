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
    saveOfframpChannel
  } from "@/lib/api";
  import { ledgerToday } from "@/lib/format";
  import {
    defaultChannelCurrenciesForScope,
    validateChannelSyncCurrencies
  } from "@/lib/offramp-sync";
  import { emitToast } from "@/lib/toast";
  import type {
    Account,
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
    channels = [],
    accounts = [],
    onSaved
  }: {
    channelDialogOpen?: boolean;
    editingChannel?: OfframpChannel | null;
    ruleDialogOpen?: boolean;
    editingRule?: OfframpCashbackRule | null;
    presetRuleChannel?: string | null;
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

  const boundChannelByAccountId = $derived.by(() => {
    const map = new Map<number, OfframpChannel>();
    for (const ch of channels) {
      if (ch.accountId != null && ch.id !== editingChannel?.id) {
        map.set(ch.accountId, ch);
      }
    }
    return map;
  });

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
    if (chAccountId !== "none") {
      const boundBy = boundChannelByAccountId.get(Number(chAccountId));
      if (boundBy) {
        chError = `该记账账户已绑定渠道「${boundBy.code}」，一个记账账户只能绑定一个渠道`;
        return;
      }
    }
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
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="ch-code" class="block font-body text-sm font-medium text-foreground">渠道标识</label>
            <Input id="ch-code" type="text" placeholder="HSBC" bind:value={chCode} required />
          </div>
          <div class="space-y-1.5">
            <label for="ch-name" class="block font-body text-sm font-medium text-foreground">显示名称</label>
            <Input id="ch-name" type="text" placeholder="汇丰借记卡" bind:value={chName} required />
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <span class="block font-body text-sm font-medium text-foreground">归属池类型</span>
            <Select bind:value={chScope}>
              <SelectTrigger aria-label="选择归属池类型"><span>{chScope === "hkd" ? "HKD 池" : "USDT 直刷"}</span></SelectTrigger>
              <SelectContent>
                <SelectItem value="hkd" label="HKD 池">HKD 池</SelectItem>
                <SelectItem value="usdt" label="USDT 直刷">USDT 直刷</SelectItem>
              </SelectContent>
            </Select>
          </div>
          {#if chScope === "usdt"}
            <div class="space-y-1.5">
              <span class="block font-body text-sm font-medium text-foreground">结算币种</span>
              <Select bind:value={chCurrency}>
                <SelectTrigger aria-label="选择结算币种"><span class="font-mono">{chCurrency}</span></SelectTrigger>
                <SelectContent>
                  <SelectItem value="USDT" label="USDT"><span class="font-mono">USDT</span></SelectItem>
                  <SelectItem value="USDC" label="USDC"><span class="font-mono">USDC</span></SelectItem>
                  <SelectItem value="USD" label="USD"><span class="font-mono">USD</span></SelectItem>
                </SelectContent>
              </Select>
            </div>
          {/if}
          <div class={chScope === "usdt" ? "space-y-1.5 sm:col-span-2" : "space-y-1.5"}>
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
            <SelectTrigger aria-label="选择绑定记账账户">
              <span>
                {chAccountId === "none"
                  ? "暂不绑定"
                  : accounts.find((a) => String(a.id) === chAccountId)?.name ?? "选择账户"}
              </span>
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="none" label="暂不绑定">暂不绑定</SelectItem>
              {#each accounts as acc (acc.id)}
                {const boundBy = $derived(boundChannelByAccountId.get(acc.id))}
                <SelectItem value={String(acc.id)} label={acc.name} disabled={Boolean(boundBy)}>
                  {acc.name}（{acc.defaultCurrency}）{#if boundBy}（已绑定 {boundBy.code}）{/if}
                </SelectItem>
              {/each}
            </SelectContent>
          </Select>
          <p class="font-body text-[11px] text-muted-foreground">
            每个记账账户仅可绑定一个出金渠道，避免同步当月去向时重复计入。
          </p>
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
            <SelectTrigger aria-label="选择渠道"><span>{rChannel}</span></SelectTrigger>
            <SelectContent>
              {#each channels as ch (ch.code)}
                <SelectItem value={ch.code} label={ch.code}>{ch.code}（{ch.name}）</SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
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
