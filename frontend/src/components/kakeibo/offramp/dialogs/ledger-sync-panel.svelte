<script lang="ts">
  import { untrack } from "svelte";
  import { AlertTriangle, Check, Layers, RefreshCw } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import { formatCashbackRatePct } from "@/components/kakeibo/offramp/formatters";
  import { fetchOfframpLedgerSync } from "@/lib/api";
  import { formatCNY, formatDateOnly, formatForeign, hasPaymentFee } from "@/lib/format";
  import {
    buildLedgerSyncQueryKey,
    isLedgerSyncPreviewFresh,
    parsePeriodMonthAndDate,
    resolveSingleSyncSegment
  } from "@/lib/offramp-sync";
  import type {
    Account,
    ComputedHKDUsage,
    ComputedUSDTUsage,
    OfframpLedgerSyncPreview,
    OfframpLedgerSyncSegment
  } from "@/lib/types";

  let {
    dialogOpen,
    matchedExisting,
    channelCode,
    periodInput,
    accounts = [],
    currencyLabel,
    allowDateRange = false,
    description = "聚合主账本 + 旅行明细中的消费，按月界与返现生效日自动分段，填入后可手工微调。",
    unmatchedLabel = "未填外币原额或币种不匹配，未计入上述汇总。",
    showItemCurrency = false,
    autoSync = false,
    hasBoundAccount = true,
    canBatchSave = false,
    batchSaving = false,
    disableBatchSave = false,
    onApplySegment,
    onSaveAllSegments
  }: {
    dialogOpen: boolean;
    matchedExisting: ComputedHKDUsage | ComputedUSDTUsage | null;
    channelCode: string;
    periodInput: string;
    accounts?: Account[];
    currencyLabel: string;
    allowDateRange?: boolean;
    description?: string;
    unmatchedLabel?: string;
    showItemCurrency?: boolean;
    autoSync?: boolean;
    hasBoundAccount?: boolean;
    canBatchSave?: boolean;
    batchSaving?: boolean;
    disableBatchSave?: boolean;
    onApplySegment: (segment: OfframpLedgerSyncSegment, preview: OfframpLedgerSyncPreview, usedRange: boolean) => void;
    onSaveAllSegments?: (preview: OfframpLedgerSyncPreview) => void;
  } = $props();

  let syncOpen = $state(false);
  let syncAccountOverride = $state<string>("auto");
  let syncUseRange = $state(false);
  let syncStartDate = $state("");
  let syncEndDate = $state("");
  let syncIncludeTrips = $state(true);
  let syncLoading = $state(false);
  let syncError = $state<string | null>(null);
  let syncPreview = $state<OfframpLedgerSyncPreview | null>(null);
  let syncPreviewQueryKey = $state<string | null>(null);
  let syncStaleNotice = $state(false);
  let syncReqSeq = 0;
  let syncAbort: AbortController | null = null;
  let lastSyncQueryKey = "";

  const canAutoFetch = $derived.by(() => {
    if (!channelCode.trim()) return false;
    if (syncAccountOverride === "auto" && !hasBoundAccount) return false;
    if (allowDateRange && syncUseRange) {
      const start = syncStartDate.trim();
      const end = syncEndDate.trim();
      return Boolean(start && end && start <= end);
    }
    return parsePeriodMonthAndDate(periodInput) !== null;
  });

  function cancelSync() {
    if (syncAbort) {
      syncAbort.abort();
      syncAbort = null;
    }
  }

  const syncQueryKey = $derived(
    buildLedgerSyncQueryKey({
      channelCode,
      accountOverride: syncAccountOverride,
      includeTrips: syncIncludeTrips,
      useRange: allowDateRange && syncUseRange,
      periodInput,
      startDate: allowDateRange ? syncStartDate : "",
      endDate: allowDateRange ? syncEndDate : ""
    })
  );

  const activePreview = $derived(
    isLedgerSyncPreviewFresh(syncPreview, syncPreviewQueryKey, syncQueryKey) ? syncPreview : null
  );

  const singleSegment = $derived(activePreview ? resolveSingleSyncSegment(activePreview) : null);

  $effect(() => {
    if (!dialogOpen) {
      cancelSync();
      return;
    }
    syncOpen = false;
    syncPreview = null;
    syncPreviewQueryKey = null;
    syncStaleNotice = false;
    syncError = null;
    syncAccountOverride = "auto";
    syncUseRange = false;
    syncStartDate = "";
    syncEndDate = "";
    syncIncludeTrips = true;
    syncLoading = false;
    syncReqSeq++;
    cancelSync();
    lastSyncQueryKey = "";
    return () => cancelSync();
  });

  $effect(() => {
    if (!dialogOpen) return;
    const key = syncQueryKey;
    const shouldAuto = autoSync;
    const ready = canAutoFetch;
    let timer: ReturnType<typeof setTimeout> | null = null;

    untrack(() => {
      const isInitialOpen = lastSyncQueryKey === "";
      const changed = lastSyncQueryKey !== key;
      if (changed) {
        syncReqSeq++;
        cancelSync();
        if (syncPreview !== null || syncError !== null) {
          syncPreview = null;
          syncPreviewQueryKey = null;
          syncError = null;
          if (!shouldAuto) {
            syncStaleNotice = true;
          }
        }
        lastSyncQueryKey = key;
      }

      if (shouldAuto) {
        if (ready) {
          syncStaleNotice = false;
          if (isInitialOpen) {
            syncOpen = true;
            syncLoading = true;
            void runLedgerSync();
          } else {
            timer = setTimeout(() => {
              void runLedgerSync();
            }, 150);
          }
        } else {
          syncPreview = null;
          syncPreviewQueryKey = null;
          syncError = null;
          syncStaleNotice = false;
          syncOpen = false;
          syncLoading = false;
        }
      }
    });

    return () => {
      if (timer !== null) {
        clearTimeout(timer);
      }
    };
  });

  async function runLedgerSync() {
    cancelSync();
    syncError = null;
    syncStaleNotice = false;
    const useRange = allowDateRange && syncUseRange;
    if (!useRange && !periodInput.trim()) {
      syncError = "请先填写月份或日期。";
      syncOpen = true;
      return;
    }
    if (useRange && (!syncStartDate.trim() || !syncEndDate.trim())) {
      syncError = "请填写完整日期区间。";
      syncOpen = true;
      return;
    }

    const reqSeq = ++syncReqSeq;
    const queryKey = syncQueryKey;
    const controller = new AbortController();
    syncAbort = controller;
    syncLoading = true;
    try {
      const overrideId = syncAccountOverride !== "auto" ? Number(syncAccountOverride) : undefined;
      const preview = await fetchOfframpLedgerSync(
        {
          channelCode,
          accountId: overrideId,
          period: useRange ? undefined : periodInput.trim(),
          startDate: useRange ? syncStartDate.trim() : undefined,
          endDate: useRange ? syncEndDate.trim() : undefined,
          includeTrips: syncIncludeTrips
        },
        controller.signal
      );
      if (controller.signal.aborted || reqSeq !== syncReqSeq || queryKey !== syncQueryKey || !dialogOpen) {
        return;
      }
      syncPreview = preview;
      syncPreviewQueryKey = queryKey;
      syncOpen = true;
    } catch (err) {
      if (controller.signal.aborted || reqSeq !== syncReqSeq || queryKey !== syncQueryKey || !dialogOpen) {
        return;
      }
      syncPreview = null;
      syncPreviewQueryKey = null;
      syncError = err instanceof Error ? err.message : "拉取记账流水失败";
      syncOpen = true;
    } finally {
      if (reqSeq === syncReqSeq) {
        syncLoading = false;
        if (syncAbort === controller) {
          syncAbort = null;
        }
      }
    }
  }
</script>

{#if matchedExisting}
  {const amount = $derived("entryMode" in matchedExisting ? matchedExisting.usedHkd ?? "0.00" : matchedExisting.grossUsdc)}
  <div class="flex items-start gap-2 rounded-card border border-info-border bg-info-soft px-3 py-2 font-body text-xs text-info-muted">
    <RefreshCw class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
    <p class="leading-relaxed">
      已有 <span class="num font-mono font-medium">{matchedExisting.periodInput}</span>「{matchedExisting.channelCode}」同月同档记录（<span class="num font-mono">{formatCNY(matchedExisting.spendCny ?? "0.00")}</span> / <span class="num font-mono">{amount} {currencyLabel}</span>），保存将覆盖。
    </p>
  </div>
{/if}

<div class="almanac-well space-y-2 p-2.5 sm:space-y-3 sm:p-3.5 [overflow-wrap:anywhere]">
  <div class="flex items-center justify-between gap-2">
    <div class="min-w-0">
      <p class="font-display text-sm font-semibold text-foreground">同步记账流水</p>
      <p class="font-body text-xs text-pretty text-muted-foreground">{description}</p>
    </div>
    <Button type="button" variant="outline" size="sm" class="shrink-0 max-sm:gap-1 max-sm:px-2" onclick={runLedgerSync} disabled={syncLoading}>
      {#if syncLoading}
        <Spinner class="size-3.5" />
      {:else}
        <RefreshCw class="size-3.5" aria-hidden="true" />
      {/if}
      <span>拉取流水</span>
    </Button>
  </div>

  <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
    <div class={["flex min-w-0 items-center gap-2 sm:flex-1", allowDateRange ? "w-full sm:w-auto" : "flex-1"]}>
      <span class="shrink-0 text-muted-foreground">账户</span>
      <div class="min-w-0 flex-1">
        <Select bind:value={syncAccountOverride}>
          <SelectTrigger size="sm" aria-label="选择同步账户" class="text-xs">
            <span>
              {syncAccountOverride === "auto"
                ? "渠道绑定账户"
                : accounts.find((a) => String(a.id) === syncAccountOverride)?.name ?? "选择账户"}
            </span>
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="auto" label="渠道绑定账户">使用渠道绑定账户</SelectItem>
            {#each accounts as acc (acc.id)}
              <SelectItem value={String(acc.id)} label={acc.name}>
                {acc.name}（{acc.defaultCurrency}）
              </SelectItem>
            {/each}
          </SelectContent>
        </Select>
      </div>
    </div>

    {#if allowDateRange}
      <label class="inline-flex cursor-pointer items-center gap-1.5 font-body text-foreground pointer-coarse:min-h-11">
        <input type="checkbox" bind:checked={syncUseRange} class="size-4 accent-[var(--color-accent)]" />
        <span>按日期区间</span>
      </label>
    {/if}

    <label class="inline-flex cursor-pointer items-center gap-1.5 font-body text-foreground pointer-coarse:min-h-11">
      <input type="checkbox" bind:checked={syncIncludeTrips} class="size-4 accent-[var(--color-accent)]" />
      <span>含旅行明细</span>
    </label>
  </div>

  {#if allowDateRange && syncUseRange}
    <div class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,10.5rem),1fr))] gap-2">
      <label class="grid min-w-0 gap-1 text-xs text-muted-foreground">
        开始日期
        <Input type="date" size="sm" aria-label="同步开始日期" bind:value={syncStartDate} class="num text-xs" />
      </label>
      <label class="grid min-w-0 gap-1 text-xs text-muted-foreground">
        结束日期
        <Input type="date" size="sm" aria-label="同步结束日期" bind:value={syncEndDate} class="num text-xs" />
      </label>
    </div>
  {/if}

  {#if syncStaleNotice && !activePreview && !syncError}
    <div class="rounded-card border border-border bg-card px-3 py-2 font-body text-xs text-muted-foreground">
      条件已变，请重新拉取。
    </div>
  {/if}

  {#if syncOpen}
    {#if syncError}
      <div class="surface-status-destructive rounded-card border px-3 py-2 font-body text-xs">{syncError}</div>
    {:else if syncLoading && !activePreview}
      <div
        role="status"
        class="flex min-h-[4.5rem] items-center gap-2 border-t border-border pt-2.5 font-body text-xs text-muted-foreground"
      >
        <Spinner class="size-3.5" />
        <span>正在拉取流水…</span>
      </div>
    {:else if activePreview}
      <div class="space-y-2.5 border-t border-border pt-2.5">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="min-w-0 space-y-1 text-xs">
            <p class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
              <span>账户 <span class="font-medium">{activePreview.accountName}</span></span>
              <span class="num text-muted-foreground">{activePreview.startDate} 至 {activePreview.endDate}</span>
            </p>
            <p class="text-muted-foreground">
              匹配 <span class="num font-medium text-foreground">{activePreview.matchedCount}</span> 笔
              （主账 <span class="num">{activePreview.mainLedgerCount}</span> + 旅行 <span class="num">{activePreview.tripExpenseCount}</span>）
            </p>
            <p class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 text-muted-foreground">
              <span>合计 <span class="num font-medium text-foreground">{formatForeign(activePreview.matchedForeignTotal, currencyLabel)}</span></span>
              <span class="num font-medium text-foreground">{formatCNY(activePreview.matchedCnyTotal)}</span>
              {#if hasPaymentFee(activePreview.matchedFeeCnyTotal)}
                <span class="text-warning-muted">已扣手续费 <span class="num">{formatCNY(activePreview.matchedFeeCnyTotal ?? "0")}</span></span>
              {/if}
            </p>
          </div>
          {#if singleSegment}
            <Button
              type="button"
              size="sm"
              disabled={activePreview.matchedCount === 0}
              onclick={() => onApplySegment(singleSegment, activePreview, allowDateRange && syncUseRange)}
            >
              <Check class="size-3.5" aria-hidden="true" />
              <span>填入表单</span>
            </Button>
          {/if}
        </div>

        {#if activePreview.hasMultipleSegments}
          <div class="surface-status-warning space-y-2.5 rounded-card border px-3 py-2.5 text-xs">
            <div class="flex flex-col items-start justify-between gap-2 sm:flex-row">
              <div class="flex items-start gap-2">
                <AlertTriangle class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
                <div>
                  <p class="font-medium">
                    {#if activePreview.crossesMonth && activePreview.crossesRateChange}
                      跨月且跨返现生效日，已拆分为 {activePreview.segments.length} 段
                    {:else if activePreview.crossesRateChange}
                      跨返现生效日，已拆分为 {activePreview.segments.length} 段
                    {:else}
                      跨自然月，已拆分为 {activePreview.segments.length} 段
                    {/if}
                  </p>
                  <p class="mt-0.5 opacity-90">
                    逐段填入，{canBatchSave ? "或一键分条保存。" : "或手动锁定返现率。"}
                  </p>
                </div>
              </div>
              {#if canBatchSave && onSaveAllSegments}
                <Button
                  type="button"
                  size="sm"
                  disabled={disableBatchSave || batchSaving}
                  onclick={() => onSaveAllSegments(activePreview)}
                  class="shrink-0"
                >
                  {#if batchSaving}
                    <Spinner class="size-3.5" />
                  {:else}
                    <Layers class="size-3.5" aria-hidden="true" />
                  {/if}
                  <span>分条保存 ({activePreview.segments.length})</span>
                </Button>
              {/if}
            </div>

            <div class="divide-y divide-border overflow-clip rounded-card border border-border bg-card text-foreground">
              {#each activePreview.segments as seg (`${seg.startDate}-${seg.endDate}`)}
                <div class="flex flex-wrap items-center justify-between gap-2 px-2.5 py-2">
                  <div class="min-w-0 space-y-1">
                    <p class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 font-medium">
                      <span class="num">{seg.startDate} 至 {seg.endDate}</span>
                      <span class="text-muted-foreground">入账 <span class="num">{seg.periodInput}</span></span>
                    </p>
                    <p class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
                      <span class="text-muted-foreground">{seg.matchedCount} 笔</span>
                      <span class="num">{formatForeign(seg.matchedForeignTotal, currencyLabel)}</span>
                      <span class="num">{formatCNY(seg.matchedCnyTotal)}</span>
                    </p>
                    <p class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 text-muted-foreground empty:hidden">
                      {#if hasPaymentFee(seg.matchedFeeCnyTotal)}
                        <span>扣手续费 <span class="num text-warning-muted">{formatCNY(seg.matchedFeeCnyTotal ?? "0")}</span></span>
                      {/if}
                      {#if seg.cashbackRate}
                        <span>返现 <span class="num text-foreground">{formatCashbackRatePct(seg.cashbackRate)}</span></span>
                      {/if}
                    </p>
                  </div>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onclick={() => onApplySegment(seg, activePreview, allowDateRange && syncUseRange)}
                  >
                    <Check class="size-3" aria-hidden="true" />
                    <span>填入此段</span>
                  </Button>
                </div>
              {/each}
            </div>
          </div>
        {:else if singleSegment && (activePreview.crossesRateChange || activePreview.crossesMonth)}
          <div class="rounded-card border border-border bg-card px-2.5 py-1.5 font-body text-xs text-muted-foreground">
            仅 <span class="num text-foreground">{singleSegment.startDate} ~ {singleSegment.endDate}</span> 有匹配消费，日期将设为 <span class="num font-medium text-foreground">{singleSegment.periodInput}</span>。
          </div>
        {/if}

        {#if activePreview.unmatchedCount > 0}
          <div class="surface-status-warning flex items-start gap-2 rounded-card border px-2.5 py-2 text-xs">
            <AlertTriangle class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
            <span>
              另有 <span class="num font-medium">{activePreview.unmatchedCount}</span> 笔（共 <span class="num">{formatCNY(activePreview.unmatchedCnyTotal)}</span>）{unmatchedLabel}
            </span>
          </div>
        {/if}

        {#if activePreview.items.length > 0}
          <div class="sync-items max-h-52 overflow-y-auto overscroll-contain rounded-card border border-border bg-card sm:max-h-40">
            <table class="w-full text-left text-xs" aria-label="匹配的记账流水">
              <thead class="sticky top-0 border-b border-border bg-card font-body text-muted-foreground [&_th]:font-medium">
                <tr>
                  <th class="px-2 py-1">日期</th>
                  <th class="w-full px-2 py-1">来源 / 备注</th>
                  <th class="px-2 py-1 text-right whitespace-nowrap">{showItemCurrency ? "外币" : currencyLabel}</th>
                  <th class="px-2 py-1 text-right whitespace-nowrap">已实现 CNY</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-border">
                {#each activePreview.items as it (`${it.source}-${it.id}`)}
                  <tr>
                    <td class="num px-2 py-1 whitespace-nowrap text-muted-foreground">{formatDateOnly(it.occurredAt)}</td>
                    <td class="px-2 py-1">
                      {#if it.source === "trip_expense"}
                        <Badge variant="info" class="mr-1 px-1 py-0 text-[10px]">旅行</Badge>
                      {/if}
                      <span class="text-foreground">{it.note || `${it.categoryEmoji}${it.categoryName}`}</span>
                    </td>
                    <td class="foreign num px-2 py-1 text-right whitespace-nowrap">
                      {it.foreignAmount ? formatForeign(it.foreignAmount) : "—"}
                      {#if showItemCurrency && it.foreignCurrency}
                        {it.foreignCurrency}
                      {:else}
                        <span class="unit">{currencyLabel}</span>
                      {/if}
                    </td>
                    <td class="num px-2 py-1 text-right whitespace-nowrap">
                      <span class="unit">¥</span>{formatCNY(it.netCny ?? it.amountCny, { symbol: false })}
                      {#if hasPaymentFee(it.feeCny)}
                        <div class="text-muted-foreground">含费 {it.amountCny}，费 {it.feeCny}</div>
                      {/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
    {/if}
  {/if}
</div>

<style>
  .sync-items { container-type: inline-size; }
  .unit { display: none; }

  @container (width < 30rem) {
    table, tbody { display: block; }
    thead {
      position: absolute;
      clip-path: inset(50%);
      width: 1px;
      height: 1px;
      overflow: hidden;
    }
    tbody tr {
      display: grid;
      grid-template-columns: minmax(0, 1fr) fit-content(61%);
      gap: var(--space-2xs) var(--space-xs);
      padding: var(--space-xs);
    }
    td {
      padding: 0;
      white-space: normal;
    }
    td:nth-child(2) { grid-area: 1 / 1; }
    td:first-child { text-align: right; }
    .foreign {
      text-align: left;
      color: var(--info-muted);
    }
    .unit { display: inline; }
  }
</style>
