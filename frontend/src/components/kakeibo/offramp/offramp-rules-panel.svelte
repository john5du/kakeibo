<script lang="ts">
  import { Link2, Pencil, Plus, Trash2 } from "@lucide/svelte";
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
    onAddRule: () => void;
    onEditRule: (r: OfframpCashbackRule) => void;
    onDeleteRule: (r: OfframpCashbackRule) => void;
    onAddRecon: () => void;
    onEditRecon: (rec: ComputedReconciliation) => void;
    onDeleteRecon: (rec: ComputedReconciliation) => void;
  } = $props();

  let allowanceInput = $state("");
  let savingAllowance = $state(false);

  $effect(() => {
    allowanceInput = settings.monthlyFxLossAllowanceCny;
  });

  const allowanceDirty = $derived(allowanceInput.trim() !== settings.monthlyFxLossAllowanceCny);
  const reversedReconciliations = $derived([...reconciliations].reverse());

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

  <!-- 2. Channels & Kakeibo Account Mapping -->
  <div class="almanac-sheet overflow-hidden">
    <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
      <div class="space-y-0.5">
        <h2 class="font-display text-base font-semibold">消费渠道与账本账户映射</h2>
        <p class="font-body text-xs text-muted-foreground">
          绑定 Kakeibo 对应外币卡账户后，在「资金去向」登记消费时可一键拉取主账本 + 旅行明细汇总。
        </p>
      </div>
      <Button type="button" variant="outline" size="sm" onclick={onAddChannel}>
        <Plus class="size-3.5" aria-hidden="true" />
        <span>新增渠道</span>
      </Button>
    </div>

    <div class="overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead class="border-b border-border bg-surface-subtle/50 font-body text-xs text-muted-foreground">
          <tr>
            <th class="px-4 py-2 sm:px-6">渠道</th>
            <th class="px-3 py-2">归属池</th>
            <th class="px-3 py-2">匹配币种</th>
            <th class="px-3 py-2">绑定记账账户</th>
            <th class="px-4 py-2 text-right sm:px-6">操作</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-border">
          {#each channels as ch (ch.id)}
            <tr class="hover:bg-surface-subtle/40">
              <td class="px-4 py-2.5 sm:px-6">
                <span class="font-mono font-medium text-foreground">{ch.code}</span>
                <span class="ml-2 font-body text-xs text-muted-foreground">{ch.name}</span>
              </td>
              <td class="px-3 py-2.5">
                <Badge variant={ch.usageScope === "hkd" ? "info" : "default"}>
                  {ch.usageScope === "hkd" ? "HKD 消费池" : "USDT 直刷"}
                </Badge>
              </td>
              <td class="num px-3 py-2.5 font-mono text-xs text-muted-foreground">{ch.syncCurrencies || ch.currency}</td>
              <td class="px-3 py-2.5">
                {#if ch.accountName}
                  <span class="inline-flex items-center gap-1 font-body text-sm text-foreground">
                    <Link2 class="size-3.5 text-success-muted" aria-hidden="true" />
                    {ch.accountName}
                  </span>
                {:else}
                  <button
                    type="button"
                    onclick={() => onEditChannel(ch)}
                    class="focus-ring font-body text-xs text-primary-signal hover:underline"
                  >
                    未绑定，点击关联账户
                  </button>
                {/if}
              </td>
              <td class="px-4 py-2.5 text-right sm:px-6">
                <div class="inline-flex items-center gap-1">
                  <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditChannel(ch)} aria-label={`编辑 ${ch.code}`}>
                    <Pencil class="size-3.5" aria-hidden="true" />
                  </Button>
                  <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteChannel(ch)} aria-label={`删除 ${ch.code}`}>
                    <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
                  </Button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  <!-- 3. Effective-Dated Cashback Rate History -->
  <div class="almanac-sheet overflow-hidden">
    <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
      <div class="space-y-0.5">
        <h2 class="font-display text-base font-semibold">返现率生效历史</h2>
        <p class="font-body text-xs text-muted-foreground">
          返现率变动时请保留旧记录并按新生效日期追加；月中生效时系统会自动提示按日期分段录入消费。
        </p>
      </div>
      <Button type="button" variant="outline" size="sm" onclick={onAddRule}>
        <Plus class="size-3.5" aria-hidden="true" />
        <span>追加返现率</span>
      </Button>
    </div>

    <div class="overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead class="border-b border-border bg-surface-subtle/50 font-body text-xs text-muted-foreground">
          <tr>
            <th class="px-4 py-2 sm:px-6">渠道</th>
            <th class="px-3 py-2">生效日期</th>
            <th class="px-3 py-2 text-right">返现率</th>
            <th class="px-3 py-2">备注</th>
            <th class="px-4 py-2 text-right sm:px-6">操作</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-border">
          {#each cashbackRules as r (r.id)}
            <tr class="hover:bg-surface-subtle/40">
              <td class="px-4 py-2.5 font-mono font-medium text-foreground sm:px-6">{r.channelCode}</td>
              <td class="num px-3 py-2.5 font-mono text-xs">{r.effectiveDate}</td>
              <td class="num px-3 py-2.5 text-right font-mono font-medium text-foreground">{formatCashbackRatePct(r.rate)}</td>
              <td class="px-3 py-2.5 font-body text-xs text-muted-foreground">{r.note || "—"}</td>
              <td class="px-4 py-2.5 text-right sm:px-6">
                <div class="inline-flex items-center gap-1">
                  <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditRule(r)} aria-label="编辑返现规则">
                    <Pencil class="size-3.5" aria-hidden="true" />
                  </Button>
                  <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteRule(r)} aria-label="删除返现规则">
                    <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
                  </Button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  <!-- 4. Independent Cashback Redemption Reconciliation Table -->
  <div class="almanac-sheet overflow-hidden">
    <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
      <div class="space-y-0.5">
        <h2 class="font-display text-base font-semibold">返现代币兑换核对台账</h2>
        <p class="font-body text-xs text-muted-foreground">
          每次核对新增一条累计快照，按渠道独立跟踪代币兑换磨损与平均兑换价格，不反写原池库存。
        </p>
      </div>
      <Button type="button" variant="outline" size="sm" onclick={onAddRecon}>
        <Plus class="size-3.5" aria-hidden="true" />
        <span>新增核对快照</span>
      </Button>
    </div>

    {#if reconciliations.length === 0}
      <p class="px-6 py-10 text-center font-body text-sm text-muted-foreground">暂无返现兑换核对记录。</p>
    {:else}
      <div class="overflow-x-auto">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-border bg-surface-subtle/50 font-body text-xs text-muted-foreground">
            <tr>
              <th class="px-4 py-2 sm:px-6">核对日期</th>
              <th class="px-2.5 py-2">渠道</th>
              <th class="px-2.5 py-2 text-right">App 累计返现 (USD)</th>
              <th class="px-2.5 py-2 text-right">累计实得 USDC</th>
              <th class="px-2.5 py-2 text-right">未兑换折合 (USD)</th>
              <th class="px-2.5 py-2 text-right">差额 (USD)</th>
              <th class="px-2.5 py-2 text-right">较基准变化</th>
              <th class="px-2.5 py-2 text-right">已兑换代币 / 均价</th>
              <th class="px-4 py-2 text-right sm:px-6">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            {#each reversedReconciliations as rec (rec.id)}
              <tr class="hover:bg-surface-subtle/40">
                <td class="num px-4 py-2.5 font-mono font-medium sm:px-6">{rec.reconcileDate}</td>
                <td class="px-2.5 py-2.5 font-mono text-xs text-foreground">{rec.channelCode}</td>
                <td class="num px-2.5 py-2.5 text-right font-mono">{formatQty(rec.appTotalCashbackUsd, 2)}</td>
                <td class="num px-2.5 py-2.5 text-right font-mono">{formatQty(rec.redeemedUsdc, 2)}</td>
                <td class="num px-2.5 py-2.5 text-right font-mono">{formatQty(rec.unredeemedUsd, 2)}</td>
                <td class="num px-2.5 py-2.5 text-right font-mono font-medium text-foreground">{formatQty(rec.diffUsd, 2)}</td>
                <td class="num px-2.5 py-2.5 text-right font-mono text-muted-foreground">{formatQty(rec.diffFromBaselineUsd, 2)}</td>
                <td class="num px-2.5 py-2.5 text-right font-mono text-xs">
                  <div>{rec.redeemedTokenQty ? formatQty(rec.redeemedTokenQty, 2) : "—"}</div>
                  <div class="text-muted-foreground">{rec.avgRedeemPriceUsdc ? `${formatRate(rec.avgRedeemPriceUsdc, 4)} USDC` : "—"}</div>
                </td>
                <td class="px-4 py-2.5 text-right sm:px-6">
                  <div class="inline-flex items-center gap-1">
                    <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditRecon(rec)} aria-label="编辑核对快照">
                      <Pencil class="size-3.5" aria-hidden="true" />
                    </Button>
                    <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteRecon(rec)} aria-label="删除核对快照">
                      <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
                    </Button>
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
</div>
