<script lang="ts">
  import { ChevronDown, ChevronRight, Link2, Pencil, Plus, Trash2 } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import Spinner from "@/components/ui/spinner.svelte";
  import {
    formatCashbackRatePct,
    formatQty,
    formatRate
  } from "@/components/kakeibo/offramp/formatters";
  import { updateOfframpSettings } from "@/lib/api";
  import { ledgerToday } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type {
    ComputedReconciliation,
    OfframpCashbackRule,
    OfframpChannel,
    OfframpSettings
  } from "@/lib/types";

  let {
    settings,
    channels = [],
    cashbackRules = [],
    reconciliations = [],
    onSettingsSaved,
    onAddChannel,
    onEditChannel,
    onDeleteChannel,
    onAddRule,
    onEditRule,
    onDeleteRule,
    onAddRecon,
    onEditRecon,
    onDeleteRecon
  }: {
    settings: OfframpSettings;
    channels: OfframpChannel[];
    cashbackRules: OfframpCashbackRule[];
    reconciliations: ComputedReconciliation[];
    onSettingsSaved: () => void;
    onAddChannel: () => void;
    onEditChannel: (ch: OfframpChannel) => void;
    onDeleteChannel: (ch: OfframpChannel) => void;
    onAddRule: (channelCode?: string) => void;
    onEditRule: (r: OfframpCashbackRule) => void;
    onDeleteRule: (r: OfframpCashbackRule) => void;
    onAddRecon: () => void;
    onEditRecon: (rec: ComputedReconciliation) => void;
    onDeleteRecon: (rec: ComputedReconciliation) => void;
  } = $props();

  let allowanceInput = $state("");
  let savingAllowance = $state(false);
  let expandedChannels = $state<Record<string, boolean>>({});
  let showReconHistory = $state(false);

  $effect(() => {
    allowanceInput = settings.monthlyFxLossAllowanceCny;
  });

  const allowanceDirty = $derived(allowanceInput.trim() !== settings.monthlyFxLossAllowanceCny);
  const reversedReconciliations = $derived([...reconciliations].reverse());
  const latestRecon = $derived(reversedReconciliations[0] ?? null);
  const olderRecons = $derived(reversedReconciliations.slice(1));

  const todayStr = $derived.by(() => {
    const t = ledgerToday();
    return `${t.year}-${String(t.month).padStart(2, "0")}-${String(t.day).padStart(2, "0")}`;
  });

  const rulesByChannel = $derived.by(() => {
    const map = new Map<string, OfframpCashbackRule[]>();
    for (const r of cashbackRules) {
      const list = map.get(r.channelCode);
      if (list) list.push(r);
      else map.set(r.channelCode, [r]);
    }
    for (const list of map.values()) {
      list.sort((a, b) => b.effectiveDate.localeCompare(a.effectiveDate) || b.id - a.id);
    }
    return map;
  });

  const orphanRules = $derived.by(() => {
    const codes = new Set(channels.map((c) => c.code));
    return [...cashbackRules]
      .filter((r) => !codes.has(r.channelCode))
      .sort((a, b) => b.effectiveDate.localeCompare(a.effectiveDate) || b.id - a.id);
  });

  function getActiveRule(channelCode: string): OfframpCashbackRule | null {
    const list = rulesByChannel.get(channelCode);
    if (!list || list.length === 0) return null;
    return list.find((r) => r.effectiveDate <= todayStr) ?? list[0];
  }

  function toggleChannelRules(code: string) {
    expandedChannels = { ...expandedChannels, [code]: !expandedChannels[code] };
  }

  async function saveAllowance(e: SubmitEvent) {
    e.preventDefault();
    savingAllowance = true;
    try {
      await updateOfframpSettings(allowanceInput.trim());
      emitToast({ level: "success", message: "每月汇损额度已更新" });
      onSettingsSaved();
    } catch (err) {
      emitToast({ level: "error", message: err instanceof Error ? err.message : "保存失败" });
    } finally {
      savingAllowance = false;
    }
  }
</script>

<div class="space-y-4 sm:space-y-6">
  <!-- 1. Global FX Loss Allowance -->
  <div class="almanac-sheet p-4 sm:p-6">
    <form onsubmit={saveAllowance} class="flex flex-wrap items-end justify-between gap-4">
      <div class="space-y-1">
        <h2 class="font-display text-base font-semibold">汇损额度参数</h2>
        <p class="font-body text-xs text-muted-foreground">
          每个有效买入月（投入与入池均大于 0）累加一次月度汇损额度，用于跟踪整体出金磨损预算。
        </p>
      </div>
      <div class="flex items-end gap-2">
        <div class="space-y-1">
          <label for="fx-allowance" class="block font-body text-xs text-muted-foreground">单月汇损额度 (CNY)</label>
          <Input id="fx-allowance" type="text" inputmode="decimal" bind:value={allowanceInput} class="num w-36" />
        </div>
        <Button type="submit" variant="outline" disabled={!allowanceDirty || savingAllowance}>
          {#if savingAllowance}<Spinner class="size-3.5" />{/if}
          <span>保存</span>
        </Button>
      </div>
    </form>
  </div>

  <!-- 2. Merged Channels & Effective-Dated Cashback Rules Cards -->
  <div class="almanac-sheet overflow-hidden">
    <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
      <div class="space-y-0.5">
        <h2 class="font-display text-base font-semibold">消费渠道与返现规则</h2>
        <p class="font-body text-xs text-muted-foreground">
          绑定 Kakeibo 外币卡账户可一键拉取消费汇总；返现率变动请保留旧记录并按新生效日期追加。
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button type="button" variant="outline" size="sm" onclick={onAddChannel}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>新增渠道</span>
        </Button>
        <Button type="button" variant="outline" size="sm" onclick={() => onAddRule()}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>新增返现规则</span>
        </Button>
      </div>
    </div>

    {#if channels.length === 0 && orphanRules.length === 0}
      <p class="px-6 py-10 text-center font-body text-sm text-muted-foreground">暂无消费渠道配置。</p>
    {:else}
      <div class="space-y-4 p-4 sm:p-6">
        {#if channels.length > 0}
          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            {#each channels as ch (ch.id)}
              {const rules = $derived(rulesByChannel.get(ch.code) ?? [])}
              {const activeRule = $derived(getActiveRule(ch.code))}
              {const isExpanded = $derived(Boolean(expandedChannels[ch.code]))}
              <div class="flex flex-col border border-border bg-card">
                <!-- Card Header -->
                <div class="flex items-start justify-between gap-2 border-b border-border bg-surface-subtle/40 px-4 py-3">
                  <div class="min-w-0 space-y-1">
                    <div class="flex flex-wrap items-center gap-2">
                      <span class="font-mono text-sm font-semibold text-foreground">{ch.code}</span>
                      <Badge variant={ch.usageScope === "hkd" ? "info" : "default"} class="text-[11px]">
                        {ch.usageScope === "hkd" ? "HKD 池" : "USDT 直刷"}
                      </Badge>
                    </div>
                    <p class="font-body text-xs text-muted-foreground">{ch.name}</p>
                  </div>

                  <div class="inline-flex shrink-0 items-center gap-1">
                    <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditChannel(ch)} aria-label={`编辑 ${ch.code}`}>
                      <Pencil class="size-3.5" aria-hidden="true" />
                    </Button>
                    <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteChannel(ch)} aria-label={`删除 ${ch.code}`}>
                      <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
                    </Button>
                  </div>
                </div>

                <!-- Card Body: Account Mapping & Active Rate -->
                <div class="grid flex-1 grid-cols-1 gap-4 px-4 py-3.5 sm:grid-cols-2">
                  <div class="space-y-2">
                    <div class="space-y-0.5">
                      <p class="font-body text-[11px] text-muted-foreground">绑定记账账户</p>
                      {#if ch.accountName}
                        <p class="inline-flex items-center gap-1 font-body text-sm text-foreground">
                          <Link2 class="size-3.5 shrink-0 text-success-muted" aria-hidden="true" />
                          <span>{ch.accountName}</span>
                        </p>
                      {:else}
                        <button
                          type="button"
                          onclick={() => onEditChannel(ch)}
                          class="focus-ring font-body text-xs text-primary-signal hover:underline"
                        >
                          未绑定，点击关联账户
                        </button>
                      {/if}
                    </div>
                    <div class="space-y-0.5">
                      <p class="font-body text-[11px] text-muted-foreground">匹配币种</p>
                      <p class="num font-mono text-xs text-foreground">{ch.syncCurrencies || ch.currency}</p>
                    </div>
                  </div>

                  <div class="flex flex-col justify-between gap-2 sm:items-end sm:text-right">
                    <div class="space-y-0.5">
                      <p class="font-body text-[11px] text-muted-foreground">当前生效返现率</p>
                      {#if activeRule}
                        <p class="num font-mono text-xl font-medium tracking-tight text-foreground">
                          {formatCashbackRatePct(activeRule.rate)}
                        </p>
                        <p class="num font-mono text-[11px] text-muted-foreground">
                          {activeRule.effectiveDate} 起
                          {#if activeRule.effectiveDate > todayStr}（待生效）{/if}
                        </p>
                      {:else}
                        <p class="font-body text-sm text-muted-foreground">未配置</p>
                      {/if}
                    </div>
                    <button
                      type="button"
                      onclick={() => onAddRule(ch.code)}
                      class="focus-ring self-start font-display text-xs font-medium text-primary-signal hover:underline sm:self-end"
                    >
                      + 新增规则
                    </button>
                  </div>
                </div>

                <!-- Card Footer: Rate History Timeline -->
                {#if rules.length === 1}
                  {const only = $derived(rules[0])}
                  <div class="flex items-center justify-between gap-2 border-t border-border bg-paper-2/60 px-4 py-2 text-xs">
                    <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
                      <span class="num font-mono text-muted-foreground">{only.effectiveDate}</span>
                      <span class="num font-mono font-medium text-foreground">{formatCashbackRatePct(only.rate)}</span>
                      {#if only.note}
                        <span class="truncate font-body text-muted-foreground" title={only.note}>{only.note}</span>
                      {/if}
                    </div>
                    <div class="inline-flex shrink-0 items-center gap-0.5">
                      <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditRule(only)} aria-label="编辑返现规则">
                        <Pencil class="size-3" aria-hidden="true" />
                      </Button>
                      <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteRule(only)} aria-label="删除返现规则">
                        <Trash2 class="size-3 text-destructive-muted" aria-hidden="true" />
                      </Button>
                    </div>
                  </div>
                {:else if rules.length > 1}
                  <div class="border-t border-border bg-paper-2/60">
                    <button
                      type="button"
                      onclick={() => toggleChannelRules(ch.code)}
                      class="focus-ring-inset flex w-full items-center justify-between px-4 py-2 text-left text-xs hover:bg-surface-subtle/60"
                    >
                      <span class="inline-flex items-center gap-1.5 font-display font-medium text-foreground">
                        {#if isExpanded}
                          <ChevronDown class="size-3.5 text-muted-foreground" aria-hidden="true" />
                        {:else}
                          <ChevronRight class="size-3.5 text-muted-foreground" aria-hidden="true" />
                        {/if}
                        <span>返现率历史（{rules.length} 条）</span>
                      </span>
                      <span class="font-body text-muted-foreground">{isExpanded ? "收起" : "展开"}</span>
                    </button>

                    {#if isExpanded}
                      <div class="divide-y divide-border border-t border-border">
                        {#each rules as r (r.id)}
                          <div class="flex items-center justify-between gap-2 px-4 py-2 text-xs">
                            <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
                              <span class="num font-mono text-muted-foreground">{r.effectiveDate}</span>
                              <span class="num font-mono font-medium text-foreground">{formatCashbackRatePct(r.rate)}</span>
                              {#if activeRule?.id === r.id}
                                <Badge variant="success" class="px-1.5 py-0 text-[10px]">当前</Badge>
                              {/if}
                              {#if r.note}
                                <span class="truncate font-body text-muted-foreground" title={r.note}>{r.note}</span>
                              {/if}
                            </div>
                            <div class="inline-flex shrink-0 items-center gap-0.5">
                              <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditRule(r)} aria-label="编辑返现规则">
                                <Pencil class="size-3" aria-hidden="true" />
                              </Button>
                              <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteRule(r)} aria-label="删除返现规则">
                                <Trash2 class="size-3 text-destructive-muted" aria-hidden="true" />
                              </Button>
                            </div>
                          </div>
                        {/each}
                      </div>
                    {/if}
                  </div>
                {/if}
              </div>
            {/each}
          </div>
        {/if}

        <!-- Orphan rules fallback -->
        {#if orphanRules.length > 0}
          <div class="border border-border bg-card">
            <div class="border-b border-border bg-surface-subtle/40 px-4 py-2 text-xs font-display font-medium text-muted-foreground">
              未关联渠道的返现规则（{orphanRules.length} 条）
            </div>
            <div class="divide-y divide-border">
              {#each orphanRules as r (r.id)}
                <div class="flex items-center justify-between gap-2 px-4 py-2 text-xs">
                  <div class="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-0.5">
                    <span class="font-mono font-medium text-foreground">{r.channelCode}</span>
                    <span class="num font-mono text-muted-foreground">{r.effectiveDate}</span>
                    <span class="num font-mono font-medium text-foreground">{formatCashbackRatePct(r.rate)}</span>
                    {#if r.note}
                      <span class="truncate font-body text-muted-foreground" title={r.note}>{r.note}</span>
                    {/if}
                  </div>
                  <div class="inline-flex shrink-0 items-center gap-0.5">
                    <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditRule(r)} aria-label="编辑返现规则">
                      <Pencil class="size-3.5" aria-hidden="true" />
                    </Button>
                    <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteRule(r)} aria-label="删除返现规则">
                      <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
                    </Button>
                  </div>
                </div>
              {/each}
            </div>
          </div>
        {/if}
      </div>
    {/if}
  </div>

  <!-- 3. Independent Cashback Redemption Reconciliation (Latest Summary + Collapsible History) -->
  <div class="almanac-sheet overflow-hidden">
    <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
      <div class="space-y-0.5">
        <h2 class="font-display text-base font-semibold">返现代币兑换核对</h2>
        <p class="font-body text-xs text-muted-foreground">
          每次核对新增一条累计快照，按渠道独立跟踪代币兑换磨损与平均兑换价格，不反写原池库存。
        </p>
      </div>
      <Button type="button" variant="outline" size="sm" onclick={onAddRecon}>
        <Plus class="size-3.5" aria-hidden="true" />
        <span>新增核对快照</span>
      </Button>
    </div>

    {#if !latestRecon}
      <div class="flex flex-col items-center justify-center gap-3 px-6 py-10 text-center">
        <p class="font-body text-sm text-muted-foreground">暂无返现兑换核对记录。</p>
        <Button type="button" variant="outline" size="sm" onclick={onAddRecon}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>新增核对快照</span>
        </Button>
      </div>
    {:else}
      <!-- Latest Snapshot Summary -->
      <div class="space-y-3 p-4 sm:p-6">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex flex-wrap items-center gap-2">
            <Badge variant="info" class="text-[11px]">最新快照</Badge>
            <span class="num font-mono text-sm font-semibold text-foreground">{latestRecon.reconcileDate}</span>
            <span class="font-mono text-xs text-muted-foreground">{latestRecon.channelCode}</span>
            {#if latestRecon.note}
              <span class="font-body text-xs text-muted-foreground">· {latestRecon.note}</span>
            {/if}
          </div>
          <div class="inline-flex items-center gap-1">
            <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditRecon(latestRecon)} aria-label="编辑核对快照">
              <Pencil class="size-3.5" aria-hidden="true" />
            </Button>
            <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteRecon(latestRecon)} aria-label="删除核对快照">
              <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
            </Button>
          </div>
        </div>

        <div class="grid grid-cols-1 gap-px border border-border bg-border sm:grid-cols-2 lg:grid-cols-4">
          <div class="space-y-1 bg-card p-3.5">
            <p class="font-body text-[11px] text-muted-foreground">App 累计返现 (USD)</p>
            <p class="num font-mono text-lg font-medium text-foreground">{formatQty(latestRecon.appTotalCashbackUsd, 2)}</p>
          </div>
          <div class="space-y-1 bg-card p-3.5">
            <p class="font-body text-[11px] text-muted-foreground">累计实得 USDC / 未兑换</p>
            <p class="num font-mono text-lg font-medium text-foreground">{formatQty(latestRecon.redeemedUsdc, 2)}</p>
            <p class="num font-mono text-xs text-muted-foreground">未兑 {formatQty(latestRecon.unredeemedUsd, 2)} USD</p>
          </div>
          <div class="space-y-1 bg-card p-3.5">
            <p class="font-body text-[11px] text-muted-foreground">差额 (USD) / 较基准</p>
            <p class="num font-mono text-lg font-medium text-foreground">{formatQty(latestRecon.diffUsd, 2)}</p>
            <p class="num font-mono text-xs text-muted-foreground">较基准 {formatQty(latestRecon.diffFromBaselineUsd, 2)}</p>
          </div>
          <div class="space-y-1 bg-card p-3.5">
            <p class="font-body text-[11px] text-muted-foreground">已兑换代币 / 均价</p>
            <p class="num font-mono text-lg font-medium text-foreground">
              {latestRecon.redeemedTokenQty ? formatQty(latestRecon.redeemedTokenQty, 2) : "—"}
            </p>
            <p class="num font-mono text-xs text-muted-foreground">
              {latestRecon.avgRedeemPriceUsdc ? `${formatRate(latestRecon.avgRedeemPriceUsdc, 4)} USDC` : "—"}
            </p>
          </div>
        </div>
      </div>

      <!-- Older Snapshots Collapsible Timeline -->
      {#if olderRecons.length > 0}
        <div class="border-t border-border">
          <button
            type="button"
            onclick={() => (showReconHistory = !showReconHistory)}
            class="focus-ring-inset flex w-full items-center justify-between bg-surface-subtle/35 px-4 py-2.5 text-left text-xs hover:bg-surface-subtle/60 sm:px-6"
          >
            <span class="inline-flex items-center gap-1.5 font-display font-medium text-foreground">
              {#if showReconHistory}
                <ChevronDown class="size-3.5 text-muted-foreground" aria-hidden="true" />
              {:else}
                <ChevronRight class="size-3.5 text-muted-foreground" aria-hidden="true" />
              {/if}
              <span>历史核对快照（{olderRecons.length} 条）</span>
            </span>
            <span class="font-body text-muted-foreground">{showReconHistory ? "收起" : "展开查看"}</span>
          </button>

          {#if showReconHistory}
            <div class="divide-y divide-border border-t border-border">
              {#each olderRecons as rec (rec.id)}
                <div class="flex flex-col gap-2 px-4 py-3 text-xs hover:bg-surface-subtle/35 sm:px-6 lg:flex-row lg:items-center lg:justify-between">
                  <div class="min-w-0 space-y-0.5">
                    <div class="flex flex-wrap items-center gap-2">
                      <span class="num font-mono text-sm font-medium text-foreground">{rec.reconcileDate}</span>
                      <span class="font-mono text-muted-foreground">{rec.channelCode}</span>
                    </div>
                    {#if rec.note}
                      <p class="font-body text-muted-foreground">{rec.note}</p>
                    {/if}
                  </div>

                  <div class="flex shrink-0 flex-wrap items-center justify-between gap-4 lg:flex-nowrap lg:justify-end">
                    <div class="grid w-full grid-cols-2 items-start gap-x-4 gap-y-2 text-right sm:grid-cols-4 md:w-auto md:grid-cols-[6.5rem_9.5rem_9rem_9rem] md:gap-x-5">
                      <div>
                        <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">App 累计 USD</p>
                        <p class="num font-mono whitespace-nowrap text-foreground">{formatQty(rec.appTotalCashbackUsd, 2)}</p>
                      </div>
                      <div>
                        <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">实得 / 未兑</p>
                        <p class="num font-mono whitespace-nowrap text-foreground">{formatQty(rec.redeemedUsdc, 2)} / {formatQty(rec.unredeemedUsd, 2)}</p>
                      </div>
                      <div>
                        <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">差额 / 基准</p>
                        <p class="num font-mono font-medium whitespace-nowrap text-foreground">{formatQty(rec.diffUsd, 2)} <span class="font-normal text-muted-foreground">({formatQty(rec.diffFromBaselineUsd, 2)})</span></p>
                      </div>
                      <div>
                        <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">代币 / 均价</p>
                        <p class="num font-mono whitespace-nowrap text-foreground">
                          {rec.redeemedTokenQty ? formatQty(rec.redeemedTokenQty, 2) : "—"}
                          {#if rec.avgRedeemPriceUsdc}
                            <span class="text-muted-foreground"> · {formatRate(rec.avgRedeemPriceUsdc, 4)}</span>
                          {/if}
                        </p>
                      </div>
                    </div>

                    <div class="inline-flex shrink-0 items-center gap-0.5">
                      <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditRecon(rec)} aria-label="编辑核对快照">
                        <Pencil class="size-3.5" aria-hidden="true" />
                      </Button>
                      <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteRecon(rec)} aria-label="删除核对快照">
                        <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
                      </Button>
                    </div>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>
      {/if}
    {/if}
  </div>
</div>
