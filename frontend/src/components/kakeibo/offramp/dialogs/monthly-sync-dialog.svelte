<script lang="ts">
  import { untrack } from "svelte";
  import { AlertTriangle, ChevronLeft, ChevronRight, RefreshCw } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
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
  import { formatCashbackRatePct, formatQty } from "@/components/kakeibo/offramp/formatters";
  import {
    batchCreateOfframpHKDUsages,
    batchCreateOfframpUSDTUsages,
    fetchOfframpLedgerSync,
    saveOfframpHKDUsage,
    saveOfframpUSDTUsage
  } from "@/lib/api";
  import { shiftCalendarMonth } from "@/lib/entry";
  import { formatCNY, formatForeign, ledgerToday, parseDecimalToCents } from "@/lib/format";
  import {
    planMonthlyChannelSync,
    type MonthlyChannelSyncPlan,
    type MonthlySyncItemAction,
    type MonthlySyncPlanItem
  } from "@/lib/offramp-sync";
  import { emitToast } from "@/lib/toast";
  import type {
    ComputedCostPeriod,
    ComputedHKDUsage,
    ComputedUSDTUsage,
    OfframpCashbackRule,
    OfframpChannel,
    SaveOfframpHKDUsagePayload,
    SaveOfframpUSDTUsagePayload
  } from "@/lib/types";

  type ChannelEntry =
    | { channel: OfframpChannel; kind: "ok"; plan: MonthlyChannelSyncPlan }
    | { channel: OfframpChannel; kind: "error"; error: string };

  let {
    open = $bindable(false),
    channels = [],
    costPeriods = [],
    cashbackRules = [],
    usdtUsages = [],
    hkdUsages = [],
    onSaved
  }: {
    open?: boolean;
    channels?: OfframpChannel[];
    costPeriods?: ComputedCostPeriod[];
    cashbackRules?: OfframpCashbackRule[];
    usdtUsages?: ComputedUSDTUsage[];
    hkdUsages?: ComputedHKDUsage[];
    onSaved: () => void;
  } = $props();

  let targetMonth = $state("");
  let includeTrips = $state(true);
  let loading = $state(false);
  let submitting = $state(false);
  let submitError = $state<string | null>(null);
  let entries = $state<ChannelEntry[]>([]);
  let selectedKeys = $state<Record<string, boolean>>({});

  let fetchAbort: AbortController | null = null;
  let fetchSeq = 0;

  const isValidMonth = $derived(/^\d{4}-(0[1-9]|1[0-2])$/.test(targetMonth.trim()));

  const boundChannels = $derived(
    channels
      .filter((c) => c.isActive && c.accountId != null)
      .sort((a, b) => {
        if (a.usageScope !== b.usageScope) return a.usageScope === "usdt" ? -1 : 1;
        if (a.sortOrder !== b.sortOrder) return a.sortOrder - b.sortOrder;
        return a.id - b.id;
      })
  );

  const unboundChannels = $derived(channels.filter((c) => c.isActive && c.accountId == null));

  const usdtEntries = $derived(entries.filter((e) => e.channel.usageScope === "usdt"));
  const hkdEntries = $derived(entries.filter((e) => e.channel.usageScope === "hkd"));

  const allItems = $derived(
    entries.flatMap((e) => (e.kind === "ok" ? e.plan.items : []))
  );

  const selectedItems = $derived(
    allItems.filter(
      (it) =>
        (it.action === "create" || it.action === "update") &&
        Boolean(selectedKeys[it.key])
    )
  );

  const selectedCreateCount = $derived(
    selectedItems.filter((it) => it.action === "create").length
  );
  const selectedUpdateCount = $derived(
    selectedItems.filter((it) => it.action === "update").length
  );

  const expectedCostCode = $derived.by(() => {
    const trimmed = targetMonth.trim();
    if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(trimmed)) return "";
    return `COST-${trimmed.slice(0, 4)}${trimmed.slice(5, 7)}`;
  });

  const missingCostPeriod = $derived(
    expectedCostCode !== "" &&
      selectedItems.some((it) => it.channel.usageScope === "usdt") &&
      !costPeriods.some((p) => p.periodCode === expectedCostCode)
  );

  function currentMonthStr(): string {
    const today = ledgerToday();
    return `${today.year}-${String(today.month).padStart(2, "0")}`;
  }

  function shiftMonth(delta: number) {
    const trimmed = targetMonth.trim();
    const m = /^(\d{4})-(0[1-9]|1[0-2])$/.exec(trimmed);
    const base = m ? { year: Number(m[1]), month: Number(m[2]) } : ledgerToday();
    const next = shiftCalendarMonth(base.year, base.month, delta);
    targetMonth = `${next.year}-${String(next.month).padStart(2, "0")}`;
  }

  function cancelFetch() {
    if (fetchAbort) {
      fetchAbort.abort();
      fetchAbort = null;
    }
  }

  async function loadPreviews() {
    cancelFetch();
    const month = targetMonth.trim();
    if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(month) || boundChannels.length === 0) {
      entries = [];
      selectedKeys = {};
      loading = false;
      return;
    }

    const seq = ++fetchSeq;
    const controller = new AbortController();
    fetchAbort = controller;
    loading = true;
    submitError = null;

    const settled = await Promise.allSettled(
      boundChannels.map((ch) =>
        fetchOfframpLedgerSync(
          {
            channelCode: ch.code,
            period: month,
            includeTrips
          },
          controller.signal
        )
      )
    );

    if (seq !== fetchSeq || controller.signal.aborted) return;

    const nextEntries: ChannelEntry[] = [];
    const nextSelected: Record<string, boolean> = {};

    for (let i = 0; i < boundChannels.length; i += 1) {
      const channel = boundChannels[i];
      const res = settled[i];
      if (res.status === "fulfilled") {
        const plan = planMonthlyChannelSync({
          channel,
          preview: res.value,
          cashbackRules,
          usdtUsages,
          hkdUsages
        });
        for (const item of plan.items) {
          if (item.action === "create" || item.action === "update") {
            nextSelected[item.key] = true;
          }
        }
        nextEntries.push({ channel, kind: "ok", plan });
      } else {
        const reason = res.reason instanceof Error ? res.reason.message : "拉取失败";
        nextEntries.push({ channel, kind: "error", error: reason });
      }
    }

    entries = nextEntries;
    selectedKeys = nextSelected;
    loading = false;
  }

  $effect(() => {
    if (!open) {
      cancelFetch();
      return;
    }
    untrack(() => {
      submitError = null;
      submitting = false;
      targetMonth = currentMonthStr();
      includeTrips = true;
    });
    return () => cancelFetch();
  });

  $effect(() => {
    if (!open) return;
    const month = targetMonth.trim();
    void includeTrips;
    if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(month)) {
      cancelFetch();
      entries = [];
      selectedKeys = {};
      loading = false;
      return;
    }
    untrack(() => {
      void loadPreviews();
    });
  });

  function toggleItem(key: string, checked: boolean) {
    selectedKeys = { ...selectedKeys, [key]: checked };
  }

  function channelBadge(entry: ChannelEntry): {
    label: string;
    variant: "success" | "info" | "secondary" | "warning" | "destructive" | "outline";
  } {
    if (entry.kind === "error") return { label: "拉取失败", variant: "destructive" };
    switch (entry.plan.status) {
      case "empty":
        return { label: "本月无消费", variant: "secondary" };
      case "unchanged":
        return { label: "已是最新", variant: "outline" };
      case "blocked":
        return { label: "已跳过", variant: "warning" };
      default: {
        const hasCreate = entry.plan.items.some((i) => i.action === "create");
        const hasUpdate = entry.plan.items.some((i) => i.action === "update");
        if (hasCreate && hasUpdate) return { label: "新增 / 刷新", variant: "info" };
        if (hasCreate) return { label: "待新增", variant: "success" };
        return { label: "待刷新", variant: "info" };
      }
    }
  }

  function itemBadge(action: MonthlySyncItemAction): {
    label: string;
    variant: "success" | "info" | "secondary" | "warning" | "destructive" | "outline";
  } {
    switch (action) {
      case "create":
        return { label: "新增", variant: "success" };
      case "update":
        return { label: "刷新", variant: "info" };
      case "unchanged":
        return { label: "无变化", variant: "outline" };
      case "skip_pinned":
        return { label: "原批次跳过", variant: "warning" };
      default:
        return { label: "需手动处理", variant: "destructive" };
    }
  }

  function hasFee(raw?: string | null): boolean {
    return (parseDecimalToCents(raw ?? "0") ?? 0) > 0;
  }

  async function handleConfirm() {
    if (selectedItems.length === 0) return;
    submitting = true;
    submitError = null;
    try {
      const usdtCreates: SaveOfframpUSDTUsagePayload[] = [];
      const usdtUpdates: { id: number; payload: SaveOfframpUSDTUsagePayload }[] = [];
      const hkdCreates: SaveOfframpHKDUsagePayload[] = [];
      const hkdUpdates: { id: number; payload: SaveOfframpHKDUsagePayload }[] = [];

      for (const item of selectedItems) {
        const seg = item.segment;
        if (item.channel.usageScope === "usdt") {
          const payload: SaveOfframpUSDTUsagePayload = {
            periodInput: seg.periodInput,
            channelCode: item.channel.code,
            spendCny: seg.matchedCnyTotal,
            feeCny: seg.matchedFeeCnyTotal ?? "0.00",
            grossUsdc: seg.matchedForeignTotal,
            lockedCashbackRate: item.existingLockedCashbackRate ?? null,
            ledgerTxCount: seg.matchedCount,
            markLedgerSynced: true,
            note: item.note
          };
          if (item.action === "update" && item.existingId) {
            usdtUpdates.push({ id: item.existingId, payload });
          } else {
            usdtCreates.push(payload);
          }
        } else {
          const payload: SaveOfframpHKDUsagePayload = {
            entryMode: "auto",
            periodInput: seg.periodInput,
            usageType: "card_spend",
            channelCode: item.channel.code,
            usedHkd: seg.matchedForeignTotal,
            spendCny: seg.matchedCnyTotal,
            feeCny: seg.matchedFeeCnyTotal ?? "0.00",
            fxReceivedCny: null,
            lockedCashbackRate: item.existingLockedCashbackRate ?? null,
            pinnedBatchCode: "",
            pinnedSplits: [],
            ledgerTxCount: seg.matchedCount,
            markLedgerSynced: true,
            note: item.note,
            auditNote: item.existingAuditNote ?? ""
          };
          if (item.action === "update" && item.existingId) {
            hkdUpdates.push({ id: item.existingId, payload });
          } else {
            hkdCreates.push(payload);
          }
        }
      }

      for (const u of usdtUpdates) {
        await saveOfframpUSDTUsage(u.payload, u.id);
      }
      if (usdtCreates.length > 0) {
        await batchCreateOfframpUSDTUsages(usdtCreates);
      }
      for (const u of hkdUpdates) {
        await saveOfframpHKDUsage(u.payload, u.id);
      }
      if (hkdCreates.length > 0) {
        await batchCreateOfframpHKDUsages(hkdCreates);
      }

      const created = usdtCreates.length + hkdCreates.length;
      const updated = usdtUpdates.length + hkdUpdates.length;
      const monthLabel = targetMonth.trim();
      const message =
        created > 0 && updated > 0
          ? `已同步 ${monthLabel}：新增 ${created} 条、刷新 ${updated} 条`
          : created > 0
            ? `已同步 ${monthLabel}：新增 ${created} 条去向记录`
            : `已同步 ${monthLabel}：刷新 ${updated} 条去向记录`;
      emitToast({ level: "success", message });
      open = false;
      onSaved();
    } catch (err) {
      submitError = err instanceof Error ? err.message : "同步失败，请重试";
    } finally {
      submitting = false;
    }
  }
</script>

{#snippet renderPlanItem(item: MonthlySyncPlanItem)}
  {const badge = $derived(itemBadge(item.action))}
  {const actionable = $derived(item.action === "create" || item.action === "update")}
  <div class="flex items-start gap-2 px-3 py-2.5">
    {#if actionable}
      <label class="-mt-2 -mr-1 -ml-3 flex size-11 shrink-0 cursor-pointer items-center justify-center">
        <input
          type="checkbox"
          aria-label={`选择同步 ${item.channel.code} ${item.segment.periodInput}`}
          checked={Boolean(selectedKeys[item.key])}
          onchange={(e) => toggleItem(item.key, (e.currentTarget as HTMLInputElement).checked)}
          class="size-4 accent-[var(--color-accent)]"
        />
      </label>
    {:else}
      <span class="w-7 shrink-0" aria-hidden="true"></span>
    {/if}

    <div class="min-w-0 flex-1 space-y-1 text-xs">
      <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
        <span class="num font-mono font-semibold text-foreground">{item.segment.periodInput}</span>
        <Badge variant={badge.variant} class="text-[10px]">{badge.label}</Badge>
        <span class="text-muted-foreground">
          账本 <span class="num font-mono text-foreground">{item.segment.matchedCount}</span> 笔
          {#if item.segment.tripExpenseCount > 0}
            （含旅行 <span class="num font-mono text-foreground">{item.segment.tripExpenseCount}</span> 笔）
          {/if}
        </span>
        {#if item.segment.cashbackRate}
          <span class="text-muted-foreground">
            返现 <span class="num font-mono text-foreground">{formatCashbackRatePct(item.segment.cashbackRate)}</span>
          </span>
        {/if}
        {#if item.existingIsRateLocked}
          <Badge variant="secondary" class="text-[10px]">保留锁定返现率</Badge>
        {/if}
      </div>

      {#if item.action === "update"}
        <div class="num grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-baseline gap-x-1 gap-y-0.5 text-muted-foreground">
          <span>{formatCNY(item.existingSpendCny ?? "0.00")}</span>
          <span>→</span>
          <span class="text-right font-medium text-foreground">{formatCNY(item.segment.matchedCnyTotal)}</span>
          <span>{formatQty(item.existingForeign ?? "0", 3)} {item.currency}</span>
          <span>→</span>
          <span class="text-right font-medium text-foreground">{formatForeign(item.segment.matchedForeignTotal, item.currency)}</span>
          {#if hasFee(item.segment.matchedFeeCnyTotal) || hasFee(item.existingFeeCny)}
            <span>费 {formatCNY(item.existingFeeCny ?? "0.00")}</span>
            <span>→</span>
            <span class="text-right text-warning-muted">{formatCNY(item.segment.matchedFeeCnyTotal ?? "0.00")}</span>
          {/if}
        </div>
      {:else if item.action === "create" || item.action === "unchanged"}
        <p class="num flex flex-wrap gap-x-3 gap-y-1">
          <span>{formatCNY(item.segment.matchedCnyTotal)}</span>
          <span>{formatForeign(item.segment.matchedForeignTotal, item.currency)}</span>
          {#if hasFee(item.segment.matchedFeeCnyTotal)}
            <span>手续费 <span class="text-warning-muted">{formatCNY(item.segment.matchedFeeCnyTotal ?? "0.00")}</span></span>
          {/if}
        </p>
      {/if}

      {#if item.reason}
        <p class="font-body text-muted-foreground">{item.reason}</p>
      {/if}
    </div>
  </div>
{/snippet}

{#snippet renderChannelGroup(title: string, groupEntries: ChannelEntry[])}
  {#if groupEntries.length > 0}
    <div class="space-y-2">
      <h3 class="font-display text-xs font-semibold tracking-wide text-muted-foreground">{title}</h3>
      <div class="divide-y divide-border border border-border bg-card">
        {#each groupEntries as entry (entry.channel.id)}
          {const badge = $derived(channelBadge(entry))}
          <div>
            <div class="flex flex-wrap items-center justify-between gap-2 bg-surface-subtle/40 px-3.5 py-2.5">
              <div class="flex min-w-0 flex-wrap items-center gap-2">
                <span class="font-mono text-sm font-semibold text-foreground">{entry.channel.code}</span>
                {#if entry.channel.name && entry.channel.name !== entry.channel.code}
                  <span class="font-body text-xs text-muted-foreground">{entry.channel.name}</span>
                {/if}
                <Badge variant="outline" class="num font-mono text-[10px]">{entry.channel.currency}</Badge>
                {#if entry.channel.accountName}
                  <span class="font-body text-xs text-muted-foreground">← {entry.channel.accountName}</span>
                {/if}
              </div>
              <Badge variant={badge.variant} class="text-[11px]">{badge.label}</Badge>
            </div>

            {#if entry.kind === "error"}
              <p class="surface-status-destructive border-t px-3.5 py-2 font-body text-xs">{entry.error}</p>
            {:else if entry.plan.status === "empty"}
              <p class="border-t border-border/70 px-3.5 py-2.5 font-body text-xs text-muted-foreground">
                本月无匹配消费，不生成去向记录。
              </p>
            {:else}
              <div class="divide-y divide-border/70 border-t border-border/70">
                {#each entry.plan.items as item (item.key)}
                  {@render renderPlanItem(item)}
                {/each}
              </div>
            {/if}

            {#if entry.kind === "ok" && entry.plan.unmatchedCount > 0}
              <div class="surface-status-warning flex items-start gap-2 border-t px-3.5 py-2 font-body text-xs">
                <AlertTriangle class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
                <span>
                  另有 <span class="num font-mono font-medium">{entry.plan.unmatchedCount}</span> 笔未填外币或币种不匹配（合计 <span class="num font-mono">{formatCNY(entry.plan.unmatchedCnyTotal)}</span>），未计入汇总。
                </span>
              </div>
            {/if}
          </div>
        {/each}
      </div>
    </div>
  {/if}
{/snippet}

<Dialog bind:open>
  <DialogContent size="md">
    <DialogHeader>
      <DialogTitle>同步当月去向</DialogTitle>
      <DialogDescription>
        按月核对已绑定账户的消费。确认后更新已有记录，跳过无消费的渠道。
      </DialogDescription>
    </DialogHeader>

    <DialogBody class="space-y-4 [overflow-wrap:anywhere]">
      <!-- Month & options toolbar -->
      <div class="flex flex-wrap items-center justify-between gap-2.5 border border-border bg-surface-subtle/40 px-3 py-2.5">
        <div class="flex w-full items-center gap-1.5 sm:w-auto">
          <Button type="button" variant="outline" size="icon-sm" onclick={() => shiftMonth(-1)} aria-label="上个月">
            <ChevronLeft class="size-4" aria-hidden="true" />
          </Button>
          <Input
            type="text"
            maxlength={7}
            placeholder="YYYY-MM"
            bind:value={targetMonth}
            class="num flex-1 text-center font-mono text-sm sm:w-28 sm:flex-none"
            aria-label="同步月份"
          />
          <Button type="button" variant="outline" size="icon-sm" onclick={() => shiftMonth(1)} aria-label="下个月">
            <ChevronRight class="size-4" aria-hidden="true" />
          </Button>
        </div>

        <div class="flex w-full flex-wrap items-center justify-between gap-3 sm:w-auto">
          <label class="inline-flex cursor-pointer pointer-coarse:min-h-11 items-center gap-1.5 font-body text-xs text-foreground select-none">
            <input type="checkbox" bind:checked={includeTrips} class="size-3.5 accent-[var(--color-accent)]" />
            <span>含旅行明细</span>
          </label>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={loading || !isValidMonth || boundChannels.length === 0}
            onclick={() => void loadPreviews()}
          >
            {#if loading}
              <Spinner class="size-3.5" />
            {:else}
              <RefreshCw class="size-3.5" aria-hidden="true" />
            {/if}
            <span>重新拉取</span>
          </Button>
        </div>
      </div>

      {#if !isValidMonth}
        <p class="font-body text-xs text-destructive-muted">请输入有效的月份（格式 YYYY-MM，如 2026-12）。</p>
      {:else if boundChannels.length === 0}
        <div class="border border-dashed border-border px-4 py-8 text-center font-body text-sm text-muted-foreground">
          暂无已绑定记账账户的消费渠道，请先前往「设置 → 出金设置」为渠道绑定账户。
        </div>
      {:else if loading && entries.length === 0}
        <div role="status" class="min-h-[16rem] space-y-3 py-1">
          <div class="flex items-center gap-2 font-body text-xs text-muted-foreground">
            <Spinner class="size-3.5" />
            <span>正在拉取 {boundChannels.length} 个渠道的账本汇总…</span>
          </div>
          {#each [1, 2] as card (card)}
            <div class="space-y-2.5 border border-border bg-surface-subtle/40 p-3.5">
              <div class="flex items-center justify-between gap-2">
                <div class="almanac-skeleton h-4 w-28"></div>
                <div class="almanac-skeleton h-5 w-16 rounded-pill"></div>
              </div>
              <div class="almanac-skeleton h-10 w-full"></div>
            </div>
          {/each}
        </div>
      {:else}
        {#if missingCostPeriod}
          <div class="surface-status-warning flex items-start gap-2 border px-3 py-2 font-body text-xs">
            <AlertTriangle class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
            <span>
              成本池尚未创建 <span class="num font-mono font-medium">{expectedCostCode}</span>，同步后对应 USDT 记录将提示「请补消费月成本期次」，可同步后再前往成本池补录。
            </span>
          </div>
        {/if}

        <div class="min-h-[16rem] space-y-4">
          {@render renderChannelGroup("USDT 渠道", usdtEntries)}
          {@render renderChannelGroup("HKD 渠道", hkdEntries)}
        </div>
      {/if}

      {#if unboundChannels.length > 0}
        <p class="font-body text-xs text-muted-foreground">
          未绑定账户、本次未参与自动同步：{unboundChannels.map((c) => c.code).join("、")}。
        </p>
      {/if}
    </DialogBody>

    <DialogFooter error={submitError}>
      <Button type="button" variant="outline" disabled={submitting} onclick={() => (open = false)}>
        取消
      </Button>
      <Button
        type="button"
        disabled={loading || submitting || selectedItems.length === 0}
        onclick={() => void handleConfirm()}
      >
        {#if submitting}
          <Spinner class="size-4" />
        {:else}
          <RefreshCw class="size-3.5" aria-hidden="true" />
        {/if}
        <span>
          {#if selectedItems.length === 0}
            无需同步
          {:else if selectedCreateCount > 0 && selectedUpdateCount > 0}
            <span class="sm:hidden">确认同步（{selectedItems.length} 条）</span>
            <span class="hidden sm:inline">确认同步（新增 {selectedCreateCount} / 刷新 {selectedUpdateCount}）</span>
          {:else if selectedCreateCount > 0}
            确认新增（{selectedCreateCount} 条）
          {:else}
            确认刷新（{selectedUpdateCount} 条）
          {/if}
        </span>
      </Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
