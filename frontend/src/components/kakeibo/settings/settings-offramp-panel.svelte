<script lang="ts">
  import { untrack } from "svelte";
  import { ChevronDown, ChevronRight, Link2, Pencil, Plus, Trash2 } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import { formatCashbackRatePct } from "@/components/kakeibo/offramp/formatters";
  import SettingsOfframpDialogs from "@/components/kakeibo/settings/settings-offramp-dialogs.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
  import { Input } from "@/components/ui/input";
  import Spinner from "@/components/ui/spinner.svelte";
  import {
    deleteOfframpCashbackRule,
    deleteOfframpChannel,
    fetchOfframpWorkspace,
    updateOfframpSettings
  } from "@/lib/api";
  import { ledgerToday } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import { getCachedOfframp, setCachedOfframp } from "@/lib/view-cache";
  import type {
    Account,
    OfframpCashbackRule,
    OfframpChannel,
    OfframpWorkspace
  } from "@/lib/types";

  let {
    accounts = [],
    refreshSignal = 0
  }: {
    accounts: Account[];
    refreshSignal?: number;
  } = $props();

  const initialWs = getCachedOfframp();
  let workspace = $state<OfframpWorkspace | null>(initialWs);
  let loading = $state(initialWs === null);
  let error = $state<string | null>(null);
  let requestSeq = 0;

  let allowanceInput = $state(initialWs?.settings.monthlyFxLossAllowanceCny ?? "");
  let savingAllowance = $state(false);
  let expandedChannels = $state<Record<string, boolean>>({});

  let channelDialogOpen = $state(false);
  let editingChannel = $state<OfframpChannel | null>(null);

  let ruleDialogOpen = $state(false);
  let editingRule = $state<OfframpCashbackRule | null>(null);
  let presetRuleChannel = $state<string | null>(null);

  let confirmOpen = $state(false);
  let confirmBusy = $state(false);
  let confirmTitle = $state("");
  let confirmDesc = $state("");
  let confirmAction = $state<(() => Promise<void>) | null>(null);

  const serverAllowance = $derived(workspace?.settings.monthlyFxLossAllowanceCny ?? "");
  const allowanceDirty = $derived(
    workspace !== null && allowanceInput.trim() !== workspace.settings.monthlyFxLossAllowanceCny
  );

  const channels = $derived(workspace?.channels ?? []);
  const cashbackRules = $derived(workspace?.cashbackRules ?? []);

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

  $effect(() => {
    allowanceInput = serverAllowance;
  });

  async function loadWorkspace(silent = false) {
    const seq = ++requestSeq;
    if (!silent && !workspace) {
      loading = true;
    }
    error = null;
    try {
      const next = await fetchOfframpWorkspace();
      if (seq !== requestSeq) return;
      setCachedOfframp(next);
      workspace = next;
    } catch (err) {
      if (seq !== requestSeq) return;
      error = err instanceof Error ? err.message : "加载出金设置失败";
    } finally {
      if (seq === requestSeq) {
        loading = false;
      }
    }
  }

  $effect(() => {
    void refreshSignal;
    untrack(() => {
      void loadWorkspace(Boolean(workspace));
    });
  });

  function getActiveRule(channelCode: string): OfframpCashbackRule | null {
    const list = rulesByChannel.get(channelCode);
    if (!list || list.length === 0) return null;
    return list.find((r) => r.effectiveDate <= todayStr) ?? list[0];
  }

  function toggleChannelRules(code: string) {
    expandedChannels = { ...expandedChannels, [code]: !expandedChannels[code] };
  }

  function openAddChannel() {
    editingChannel = null;
    channelDialogOpen = true;
  }

  function openEditChannel(ch: OfframpChannel) {
    editingChannel = ch;
    channelDialogOpen = true;
  }

  function openAddRule(channelCode?: string) {
    editingRule = null;
    presetRuleChannel = channelCode ?? null;
    ruleDialogOpen = true;
  }

  function openEditRule(r: OfframpCashbackRule) {
    editingRule = r;
    presetRuleChannel = null;
    ruleDialogOpen = true;
  }

  function requestConfirm(title: string, desc: string, fn: () => Promise<void>) {
    confirmTitle = title;
    confirmDesc = desc;
    confirmAction = fn;
    confirmOpen = true;
  }

  async function runConfirm() {
    if (!confirmAction) return;
    confirmBusy = true;
    try {
      await confirmAction();
      confirmOpen = false;
      confirmAction = null;
      await loadWorkspace(true);
    } catch (err) {
      emitToast({ level: "error", message: err instanceof Error ? err.message : "删除失败" });
    } finally {
      confirmBusy = false;
    }
  }

  async function saveAllowance(e: SubmitEvent) {
    e.preventDefault();
    savingAllowance = true;
    try {
      await updateOfframpSettings(allowanceInput.trim());
      emitToast({ level: "success", message: "每月汇损额度已更新" });
      await loadWorkspace(true);
    } catch (err) {
      emitToast({ level: "error", message: err instanceof Error ? err.message : "保存失败" });
    } finally {
      savingAllowance = false;
    }
  }
</script>

{#if loading && !workspace}
  <div role="status" aria-label="正在加载出金设置" class="space-y-6">
    <div class="almanac-sheet space-y-2 p-5">
      <div class="almanac-skeleton h-5 w-32"></div>
      <div class="almanac-skeleton h-9 w-full"></div>
    </div>
    <div class="almanac-sheet h-52 p-5">
      <div class="almanac-skeleton h-full w-full"></div>
    </div>
  </div>
{:else if error && !workspace}
  <ErrorPanel embedded {error} title="加载出金设置失败" reset={() => loadWorkspace(false)} />
{:else if workspace}
  <div class="space-y-6 sm:space-y-7">
    <!-- Section 1: Global FX Loss Allowance -->
    <section class="space-y-2.5">
      <div class="space-y-0.5">
        <h2 class="font-display text-base font-semibold text-foreground">汇损额度参数</h2>
        <p class="font-body text-xs text-muted-foreground">
          每个有效买入月（投入与入池均大于 0）累加一次月度汇损额度，用于跟踪整体出金磨损预算。
        </p>
      </div>

      <form onsubmit={saveAllowance} class="almanac-sheet divide-y divide-border">
        <div class="flex flex-col gap-2.5 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:px-5 sm:py-4">
          <label for="fx-allowance" class="min-w-0 font-display text-sm font-medium text-foreground">
            单月汇损额度 (CNY)
          </label>
          <div class="flex w-full shrink-0 items-center gap-2 sm:w-auto">
            <Input
              id="fx-allowance"
              type="text"
              inputmode="decimal"
              size="sm"
              bind:value={allowanceInput}
              class="num flex-1 font-mono sm:w-36 sm:flex-none"
            />
            <Button type="submit" variant="outline" size="sm" disabled={!allowanceDirty || savingAllowance}>
              {#if savingAllowance}<Spinner class="size-3.5" />{/if}
              <span>保存</span>
            </Button>
          </div>
        </div>
      </form>
    </section>

    <!-- Section 2: Channels & Effective-Dated Cashback Rules -->
    <section class="space-y-2.5">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="min-w-0 space-y-0.5">
          <div class="flex items-baseline gap-2">
            <h2 class="font-display text-base font-semibold text-foreground">消费渠道与返现规则</h2>
            <span class="num font-mono text-xs text-muted-foreground">{channels.length}</span>
          </div>
          <p class="font-body text-xs text-muted-foreground">
            绑定 Kakeibo 外币卡账户可一键拉取消费汇总；返现率变动请保留旧记录并按新生效日期追加。
          </p>
        </div>
        <div class="flex shrink-0 flex-wrap items-center gap-2">
          <Button type="button" variant="outline" size="sm" disabled={channels.length === 0} onclick={() => openAddRule()}>
            <Plus class="size-3.5" aria-hidden="true" />
            <span>新增返现规则</span>
          </Button>
          <Button type="button" size="sm" onclick={openAddChannel}>
            <Plus class="size-3.5" aria-hidden="true" />
            <span>新增渠道</span>
          </Button>
        </div>
      </div>

      <div class="almanac-sheet overflow-hidden">
        {#if channels.length === 0 && orphanRules.length === 0}
          <p class="px-6 py-10 text-center font-body text-sm text-muted-foreground">暂无消费渠道配置。</p>
        {:else}
          <div class="space-y-4 p-4 sm:p-5">
            {#if channels.length > 0}
              <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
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
                        <Button type="button" variant="ghost" size="icon-sm" onclick={() => openEditChannel(ch)} aria-label={`编辑 ${ch.code}`}>
                          <Pencil class="size-3.5" aria-hidden="true" />
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-sm"
                          onclick={() =>
                            requestConfirm(
                              `删除渠道「${ch.code}」？`,
                              "将同时删除该渠道关联的返现率规则历史，请确认无活跃记录依赖该渠道。",
                              async () => {
                                await deleteOfframpChannel(ch.id);
                                emitToast({ level: "success", message: `已删除渠道 ${ch.code}` });
                              }
                            )}
                          aria-label={`删除 ${ch.code}`}
                        >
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
                              onclick={() => openEditChannel(ch)}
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
                          onclick={() => openAddRule(ch.code)}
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
                          <Button type="button" variant="ghost" size="icon-sm" onclick={() => openEditRule(only)} aria-label="编辑返现规则">
                            <Pencil class="size-3" aria-hidden="true" />
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon-sm"
                            onclick={() =>
                              requestConfirm(
                                `删除「${only.channelCode}」${only.effectiveDate} 的返现规则？`,
                                "删除后未锁定返现率的历史记录将按剩余规则重新核算。",
                                async () => {
                                  await deleteOfframpCashbackRule(only.id);
                                  emitToast({ level: "success", message: "已删除返现规则" });
                                }
                              )}
                            aria-label="删除返现规则"
                          >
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
                                  <Button type="button" variant="ghost" size="icon-sm" onclick={() => openEditRule(r)} aria-label="编辑返现规则">
                                    <Pencil class="size-3" aria-hidden="true" />
                                  </Button>
                                  <Button
                                    type="button"
                                    variant="ghost"
                                    size="icon-sm"
                                    onclick={() =>
                                      requestConfirm(
                                        `删除「${r.channelCode}」${r.effectiveDate} 的返现规则？`,
                                        "删除后未锁定返现率的历史记录将按剩余规则重新核算。",
                                        async () => {
                                          await deleteOfframpCashbackRule(r.id);
                                          emitToast({ level: "success", message: "已删除返现规则" });
                                        }
                                      )}
                                    aria-label="删除返现规则"
                                  >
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
                <div class="border-b border-border bg-surface-subtle/40 px-4 py-2 font-display text-xs font-medium text-muted-foreground">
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
                        <Button type="button" variant="ghost" size="icon-sm" onclick={() => openEditRule(r)} aria-label="编辑返现规则">
                          <Pencil class="size-3.5" aria-hidden="true" />
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-sm"
                          onclick={() =>
                            requestConfirm(
                              `删除「${r.channelCode}」${r.effectiveDate} 的返现规则？`,
                              "删除后未锁定返现率的历史记录将按剩余规则重新核算。",
                              async () => {
                                await deleteOfframpCashbackRule(r.id);
                                emitToast({ level: "success", message: "已删除返现规则" });
                              }
                            )}
                          aria-label="删除返现规则"
                        >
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
    </section>
  </div>
{/if}

<SettingsOfframpDialogs
  bind:channelDialogOpen
  {editingChannel}
  bind:ruleDialogOpen
  {editingRule}
  {presetRuleChannel}
  {channels}
  {accounts}
  onSaved={() => void loadWorkspace(true)}
/>

<ConfirmDialog
  bind:open={confirmOpen}
  title={confirmTitle}
  description={confirmDesc}
  confirmLabel="确认删除"
  variant="destructive"
  busy={confirmBusy}
  onConfirm={runConfirm}
/>
