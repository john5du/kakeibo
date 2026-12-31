<script lang="ts">
  import { Plus, RefreshCw, Trash2 } from "@lucide/svelte";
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
  import LedgerSyncPanel from "@/components/kakeibo/offramp/dialogs/ledger-sync-panel.svelte";
  import {
    formatBatchLabel,
    formatBatchRefLabel,
    formatHKDUsageLabel,
    formatQty,
    HKD_ENTRY_MODE_LABELS,
    HKD_USAGE_TYPE_LABELS
  } from "@/components/kakeibo/offramp/formatters";
  import { batchCreateOfframpHKDUsages, saveOfframpHKDUsage } from "@/lib/api";
  import { formatCNY, formatCentsToDecimal, ledgerToday, parseDecimalToCents } from "@/lib/format";
  import { findMatchingHKDUsage, formatSyncSegmentNote } from "@/lib/offramp-sync";
  import { emitToast } from "@/lib/toast";
  import type {
    Account,
    ComputedBatch,
    ComputedHKDUsage,
    OfframpCashbackRule,
    OfframpChannel,
    OfframpHKDEntryMode,
    OfframpHKDUsageType,
    OfframpLedgerSyncPreview,
    OfframpLedgerSyncSegment
  } from "@/lib/types";

  let {
    open = $bindable(false),
    editing = null,
    existingUsages = [],
    cashbackRules = [],
    channels = [],
    accounts = [],
    batches = [],
    onSaved
  }: {
    open?: boolean;
    editing?: ComputedHKDUsage | null;
    existingUsages?: ComputedHKDUsage[];
    cashbackRules?: OfframpCashbackRule[];
    channels?: OfframpChannel[];
    accounts?: Account[];
    batches?: ComputedBatch[];
    onSaved: () => void;
  } = $props();

  const hkdChannels = $derived(channels.filter((c) => c.usageScope === "hkd"));
  const hkdPoolBatches = $derived(batches.filter((b) => b.poolCurrency === "HKD"));
  const batchByCode = $derived(new Map(batches.map((b) => [b.batchCode, b])));

  function formatBatchOptionLabel(code: string): string {
    const trimmed = code.trim();
    if (!trimmed) return "选择批次";
    const batch = batchByCode.get(trimmed);
    if (!batch) return formatBatchRefLabel(undefined, trimmed);
    const base = formatBatchLabel(batch, { includeAmount: true });
    return batch.resolvedPoolDate && batch.resolvedPoolDate !== batch.withdrawalDate
      ? `${base}（入池 ${batch.resolvedPoolDate}）`
      : base;
  }

  let entryMode = $state<OfframpHKDEntryMode>("auto");
  let periodInput = $state("");
  let usageType = $state<OfframpHKDUsageType>("card_spend");
  let channelCode = $state("HSBC");
  let usedHkd = $state("");
  let spendCny = $state("");
  let feeCny = $state("");
  let fxReceivedCny = $state("");
  let lockedCashbackRate = $state("");
  let pinnedBatchCode = $state("");
  let pinnedSplits = $state<{ batchCode: string; allocatedHkd: string }[]>([]);
  let ledgerTxCount = $state<number | null>(null);
  let markLedgerSynced = $state(false);
  let note = $state("");
  let auditNote = $state("");
  let submitting = $state(false);
  let batchSaving = $state(false);
  let formError = $state<string | null>(null);
  let lastAutoNote = "";

  const selectedChannel = $derived(hkdChannels.find((c) => c.code === channelCode) ?? null);
  const matchedExisting = $derived(
    !editing
      ? findMatchingHKDUsage(existingUsages, cashbackRules, {
          entryMode,
          usageType,
          channelCode,
          periodInput
        })
      : null
  );
  const grossSpendPreview = $derived.by(() => {
    if (usageType !== "card_spend") return null;
    const spendCents = parseDecimalToCents(spendCny);
    const feeCents = feeCny.trim() ? parseDecimalToCents(feeCny) : 0;
    if (spendCents === null || spendCents <= 0 || feeCents === null || feeCents <= 0) {
      return null;
    }
    return formatCentsToDecimal(spendCents + feeCents);
  });

  $effect(() => {
    if (!open) return;
    formError = null;
    submitting = false;
    batchSaving = false;
    markLedgerSynced = false;
    lastAutoNote = "";

    if (editing) {
      entryMode = editing.entryMode;
      periodInput = editing.periodInput;
      usageType = editing.usageType;
      channelCode = editing.channelCode || (hkdChannels[0]?.code ?? "HSBC");
      usedHkd = editing.usedHkd ?? "";
      spendCny = editing.spendCny ?? "";
      feeCny = (parseDecimalToCents(editing.feeCny ?? "0") ?? 0) > 0 ? editing.feeCny : "";
      fxReceivedCny = editing.fxReceivedCny ?? "";
      lockedCashbackRate = editing.lockedCashbackRate
        ? String(Number((Number(editing.lockedCashbackRate) * 100).toFixed(4)))
        : "";
      pinnedBatchCode = editing.pinnedBatchCode;
      pinnedSplits = (editing.pinnedSplits ?? []).map((sp) => ({
        batchCode: sp.batchCode,
        allocatedHkd: sp.allocatedHkd
      }));
      ledgerTxCount = editing.ledgerTxCount ?? null;
      note = editing.note;
      auditNote = editing.auditNote;
    } else {
      const today = ledgerToday();
      entryMode = "auto";
      periodInput = `${today.year}-${String(today.month).padStart(2, "0")}`;
      usageType = "card_spend";
      channelCode = hkdChannels[0]?.code ?? "HSBC";
      usedHkd = "";
      spendCny = "";
      feeCny = "";
      fxReceivedCny = "";
      lockedCashbackRate = "";
      pinnedBatchCode = "";
      pinnedSplits = [];
      ledgerTxCount = null;
      note = "";
      auditNote = "";
    }
  });

  function applySegment(segment: OfframpLedgerSyncSegment, preview: OfframpLedgerSyncPreview) {
    periodInput = segment.periodInput;
    usedHkd = segment.matchedForeignTotal;
    spendCny = segment.matchedCnyTotal;
    feeCny = (parseDecimalToCents(segment.matchedFeeCnyTotal ?? "0") ?? 0) > 0 ? (segment.matchedFeeCnyTotal ?? "") : "";
    ledgerTxCount = segment.matchedCount;
    markLedgerSynced = true;
    const nextAutoNote = formatSyncSegmentNote(segment, preview.hasMultipleSegments);
    if (!note.trim() || note.trim() === lastAutoNote) {
      note = nextAutoNote;
      lastAutoNote = nextAutoNote;
    }
    emitToast({
      level: "success",
      message: `已填入 ${segment.periodInput}（${segment.matchedCount} 笔），可继续微调`
    });
  }

  async function saveAllSegments(preview: OfframpLedgerSyncPreview) {
    if (!preview.hasMultipleSegments || editing || entryMode !== "auto" || usageType !== "card_spend") {
      return;
    }
    formError = null;
    batchSaving = true;
    try {
      const ratePct = lockedCashbackRate.trim();
      const lockedRatePayload = ratePct ? `${ratePct}%` : null;
      const customNotePrefix = note.trim() && note.trim() !== lastAutoNote ? `${note.trim()} · ` : "";
      const usedUpdateIds = new Set<number>();
      const toCreate: {
        entryMode: "auto";
        periodInput: string;
        usageType: "card_spend";
        channelCode: string;
        usedHkd: string;
        spendCny: string;
        feeCny: string;
        fxReceivedCny: null;
        lockedCashbackRate: string | null;
        pinnedBatchCode: string;
        pinnedSplits: never[];
        ledgerTxCount: number;
        markLedgerSynced: boolean;
        note: string;
        auditNote: string;
      }[] = [];
      const toUpdate: { id: number; payload: (typeof toCreate)[number] }[] = [];

      for (const seg of preview.segments) {
        const payload = {
          entryMode: "auto" as const,
          periodInput: seg.periodInput,
          usageType: "card_spend" as const,
          channelCode,
          usedHkd: seg.matchedForeignTotal,
          spendCny: seg.matchedCnyTotal,
          feeCny: seg.matchedFeeCnyTotal ?? "0.00",
          fxReceivedCny: null,
          lockedCashbackRate: lockedRatePayload,
          pinnedBatchCode: "",
          pinnedSplits: [],
          ledgerTxCount: seg.matchedCount,
          markLedgerSynced: true,
          note: `${customNotePrefix}${formatSyncSegmentNote(seg, true)}`,
          auditNote: auditNote.trim()
        };
        const match = findMatchingHKDUsage(existingUsages, cashbackRules, {
          entryMode: "auto",
          usageType: "card_spend",
          channelCode,
          periodInput: seg.periodInput
        });
        if (match && !usedUpdateIds.has(match.id)) {
          usedUpdateIds.add(match.id);
          toUpdate.push({ id: match.id, payload });
        } else {
          toCreate.push(payload);
        }
      }

      for (const item of toUpdate) {
        await saveOfframpHKDUsage(item.payload, item.id);
      }
      if (toCreate.length > 0) {
        await batchCreateOfframpHKDUsages(toCreate);
      }

      const message =
        toCreate.length > 0 && toUpdate.length > 0
          ? `已同步 ${preview.segments.length} 段：新增 ${toCreate.length} 条、刷新 ${toUpdate.length} 条`
          : toUpdate.length > 0
            ? `已刷新 ${toUpdate.length} 条 HKD 去向记录`
            : `已按分段保存 ${toCreate.length} 条 HKD 去向记录`;
      emitToast({ level: "success", message });
      open = false;
      onSaved();
    } catch (err) {
      formError = err instanceof Error ? err.message : "分条保存失败，请重试";
    } finally {
      batchSaving = false;
    }
  }

  function addPinnedSplit() {
    pinnedSplits = [
      ...pinnedSplits,
      { batchCode: hkdPoolBatches[0]?.batchCode ?? "", allocatedHkd: "" }
    ];
  }

  function removePinnedSplit(index: number) {
    pinnedSplits = pinnedSplits.filter((_, idx) => idx !== index);
  }

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    formError = null;
    submitting = true;
    try {
      const ratePct = lockedCashbackRate.trim();
      const lockedRatePayload = ratePct ? `${ratePct}%` : null;
      const targetId = editing?.id ?? matchedExisting?.id;

      await saveOfframpHKDUsage(
        {
          entryMode,
          periodInput: periodInput.trim(),
          usageType,
          channelCode: usageType === "card_spend" ? channelCode : "",
          usedHkd: usedHkd.trim() || null,
          spendCny: usageType === "card_spend" ? spendCny.trim() || null : null,
          feeCny: usageType === "card_spend" ? feeCny.trim() || "0.00" : "0.00",
          fxReceivedCny: usageType === "card_spend" ? null : fxReceivedCny.trim() || null,
          lockedCashbackRate: usageType === "card_spend" ? lockedRatePayload : null,
          pinnedBatchCode: entryMode === "pinned" || entryMode === "pending_audit" ? pinnedBatchCode.trim() : "",
          pinnedSplits: entryMode === "pinned" ? pinnedSplits.filter((s) => s.batchCode.trim() && s.allocatedHkd.trim()) : [],
          ledgerTxCount,
          markLedgerSynced,
          note: note.trim() || (!editing && matchedExisting ? matchedExisting.note : ""),
          auditNote: auditNote.trim()
        },
        targetId
      );
      emitToast({
        level: "success",
        message: editing
          ? "已更新 HKD 去向记录"
          : matchedExisting
            ? "已刷新同月同档 HKD 去向记录"
            : "已新增 HKD 去向记录"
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
      <DialogTitle>{editing ? `编辑 HKD 去向 · ${formatHKDUsageLabel(editing)}` : "新增 HKD 去向"}</DialogTitle>
      <DialogDescription>
        记录 HKD 池刷卡消费、换成 CNY 或计划换汇；消费支持从主账本 + 旅行明细一键同步，默认按入池顺序 FIFO 分摊。
      </DialogDescription>
    </DialogHeader>

    <form onsubmit={handleSubmit} oninput={() => (formError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div class="space-y-1.5">
            <span class="block font-body text-sm font-medium text-foreground">去向类型</span>
            <Select bind:value={usageType}>
              <SelectTrigger aria-label="选择去向类型"><span>{HKD_USAGE_TYPE_LABELS[usageType]}</span></SelectTrigger>
              <SelectContent>
                <SelectItem value="card_spend" label="刷卡消费">刷卡消费</SelectItem>
                <SelectItem value="fx_to_cny" label="换成 CNY">换成 CNY</SelectItem>
                <SelectItem value="planned_fx" label="计划换汇">计划换汇</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div class="space-y-1.5">
            <span class="block font-body text-sm font-medium text-foreground">入账方式</span>
            <Select bind:value={entryMode}>
              <SelectTrigger aria-label="选择入账方式"><span>{HKD_ENTRY_MODE_LABELS[entryMode]}</span></SelectTrigger>
              <SelectContent>
                <SelectItem value="auto" label="自动 FIFO">自动 FIFO</SelectItem>
                <SelectItem value="pinned" label="原批次">原批次（历史指定）</SelectItem>
                <SelectItem value="pending_audit" label="待核">待核（暂不扣池）</SelectItem>
                <SelectItem value="excluded" label="不计入">不计入</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div class="space-y-1.5">
            <label for="hk-period" class="block font-body text-sm font-medium text-foreground">
              {usageType === "card_spend" ? "消费月份 / 日期" : "换汇日期 / 月份"}
            </label>
            <Input
              id="hk-period"
              type="text"
              placeholder={usageType === "card_spend" ? "2026-12 或 2026-12-15" : "2026-12-30"}
              bind:value={periodInput}
              class="num"
            />
          </div>
        </div>

        {#if usageType === "card_spend"}
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div class="space-y-1.5">
              <span class="block font-body text-sm font-medium text-foreground">消费渠道</span>
              <Select bind:value={channelCode}>
                <SelectTrigger aria-label="选择消费渠道">
                  <span>
                    {selectedChannel ? `${selectedChannel.code}${selectedChannel.accountName ? `（${selectedChannel.accountName}）` : ""}` : channelCode}
                  </span>
                </SelectTrigger>
                <SelectContent>
                  {#each hkdChannels as ch (ch.code)}
                    <SelectItem value={ch.code} label={ch.code}>
                      {ch.code}
                      {#if ch.accountName}
                        <span class="ml-1.5 text-xs text-muted-foreground">→ {ch.accountName}</span>
                      {/if}
                    </SelectItem>
                  {/each}
                </SelectContent>
              </Select>
            </div>

            <div class="space-y-1.5">
              <label for="hk-lockrate" class="block font-body text-sm font-medium text-foreground">
                锁定返现率 %（选填）
              </label>
              <Input
                id="hk-lockrate"
                type="text"
                inputmode="decimal"
                placeholder="留空按返现规则自动计算"
                bind:value={lockedCashbackRate}
                class="num"
              />
            </div>
          </div>

          {#if matchedExisting}
            <div class="flex items-start gap-2 border border-info-border bg-info-soft px-3 py-2 font-body text-xs text-info-muted">
              <RefreshCw class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
              <p class="leading-relaxed">
                已有 <span class="num font-mono font-medium">{matchedExisting.periodInput}</span>「{matchedExisting.channelCode}」同月同档记录（<span class="num font-mono">{formatCNY(matchedExisting.spendCny ?? "0.00")}</span> / <span class="num font-mono">{matchedExisting.usedHkd ?? "0.00"} HKD</span>），保存时将自动覆盖刷新。
              </p>
            </div>
          {/if}

          <LedgerSyncPanel
            dialogOpen={open}
            {channelCode}
            {periodInput}
            {accounts}
            currencyLabel="HKD"
            description="聚合主账本 + 旅行明细中的 HKD 消费，按月界与返现生效日自动分段，填入后可手工微调。"
            unmatchedLabel="未填外币原额或币种非 HKD，未计入上述汇总。"
            autoSync={!editing}
            hasBoundAccount={Boolean(selectedChannel?.accountId)}
            canBatchSave={!editing && entryMode === "auto" && usageType === "card_spend"}
            {batchSaving}
            disableBatchSave={submitting}
            onApplySegment={applySegment}
            onSaveAllSegments={saveAllSegments}
          />
        {/if}

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="hk-used" class="block font-body text-sm font-medium text-foreground">
              {usageType === "card_spend" ? "毛额 HKD（返现前）" : "使用 HKD"}
            </label>
            <Input
              id="hk-used"
              type="text"
              inputmode="decimal"
              placeholder="0.00"
              bind:value={usedHkd}
              class="num"
            />
          </div>

          {#if usageType === "card_spend"}
            <div class="space-y-1.5">
              <label for="hk-cny" class="block font-body text-sm font-medium text-foreground">消费 CNY（已扣手续费）</label>
              <Input
                id="hk-cny"
                type="text"
                inputmode="decimal"
                placeholder="0.00"
                bind:value={spendCny}
                class="num"
              />
            </div>
          {:else}
            <div class="space-y-1.5">
              <label for="hk-fxcny" class="block font-body text-sm font-medium text-foreground">
                {usageType === "planned_fx" ? "换汇到账 CNY（计划阶段留空）" : "换汇到账 CNY"}
              </label>
              <Input
                id="hk-fxcny"
                type="text"
                inputmode="decimal"
                placeholder={usageType === "planned_fx" ? "计划执行后再填" : "0.00"}
                bind:value={fxReceivedCny}
                class="num"
              />
            </div>
          {/if}
        </div>

        {#if usageType === "card_spend"}
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 sm:items-end">
            <div class="space-y-1.5">
              <label for="hk-fee" class="block font-body text-sm font-medium text-foreground">支付手续费 CNY（选填）</label>
              <Input
                id="hk-fee"
                type="text"
                inputmode="decimal"
                placeholder="0.00"
                bind:value={feeCny}
                class="num"
              />
            </div>
            <div class="pb-1.5 font-body text-xs text-muted-foreground">
              {#if grossSpendPreview}
                含费实付总额 <span class="num font-mono font-medium text-foreground">{formatCNY(grossSpendPreview)}</span>，用于对照展示不含手续费的汇率与成本差。
              {:else}
                默认 0；填写后可在资金去向对照查看不含手续费的汇率与成本差。
              {/if}
            </div>
          </div>
        {/if}

        {#if entryMode === "pinned" || entryMode === "pending_audit"}
          <div class="space-y-3 border border-border bg-surface-subtle/40 p-3.5">
            <div class="space-y-1.5">
              <span class="block font-body text-sm font-medium text-foreground">
                {entryMode === "pinned" ? "指定原出金批次" : "关联参考批次（选填）"}
              </span>
              {#if hkdPoolBatches.length > 0 || pinnedBatchCode}
                <Select bind:value={pinnedBatchCode}>
                  <SelectTrigger aria-label={entryMode === "pinned" ? "选择指定原出金批次" : "选择关联参考批次"}>
                    <span class="num truncate">
                      {pinnedBatchCode ? formatBatchOptionLabel(pinnedBatchCode) : "选择批次"}
                    </span>
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="" label="留空">留空</SelectItem>
                    {#if pinnedBatchCode && !hkdPoolBatches.some((b) => b.batchCode === pinnedBatchCode)}
                      <SelectItem value={pinnedBatchCode} label={formatBatchOptionLabel(pinnedBatchCode)}>
                        <span class="num">{formatBatchOptionLabel(pinnedBatchCode)}</span>
                      </SelectItem>
                    {/if}
                    {#each hkdPoolBatches as b (b.batchCode)}
                      <SelectItem value={b.batchCode} label={formatBatchOptionLabel(b.batchCode)}>
                        <span class="num">{b.withdrawalDate}</span>
                        <span class="ml-1.5">{b.routeSource}</span>
                        <span class="ml-1.5 text-xs text-muted-foreground num">{formatQty(b.startUsdt, 2)} USDT</span>
                        {#if b.resolvedPoolDate && b.resolvedPoolDate !== b.withdrawalDate}
                          <span class="ml-1.5 text-xs text-muted-foreground num">（入池 {b.resolvedPoolDate}）</span>
                        {/if}
                      </SelectItem>
                    {/each}
                  </SelectContent>
                </Select>
              {:else}
                <p class="font-body text-xs text-muted-foreground">暂无可用的已入池 HKD 出金批次。</p>
              {/if}
            </div>

            {#if entryMode === "pinned"}
              <div class="space-y-2">
                <div class="flex items-center justify-between">
                  <span class="font-body text-xs text-muted-foreground">
                    跨多个原批次拆分（如仅归属单批则无需添加）
                  </span>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={hkdPoolBatches.length === 0}
                    onclick={addPinnedSplit}
                  >
                    <Plus class="size-3.5" aria-hidden="true" />
                    <span>添加拆分配额</span>
                  </Button>
                </div>
                {#each pinnedSplits as sp, idx (idx)}
                  <div class="flex items-center gap-2">
                    <div class="min-w-0 flex-1">
                      <Select bind:value={sp.batchCode}>
                        <SelectTrigger aria-label="选择拆分出金批次">
                          <span class="num truncate">
                            {sp.batchCode ? formatBatchOptionLabel(sp.batchCode) : "选择出金批次"}
                          </span>
                        </SelectTrigger>
                        <SelectContent>
                          {#if sp.batchCode && !hkdPoolBatches.some((b) => b.batchCode === sp.batchCode)}
                            <SelectItem value={sp.batchCode} label={formatBatchOptionLabel(sp.batchCode)}>
                              <span class="num">{formatBatchOptionLabel(sp.batchCode)}</span>
                            </SelectItem>
                          {/if}
                          {#each hkdPoolBatches as b (b.batchCode)}
                            <SelectItem value={b.batchCode} label={formatBatchOptionLabel(b.batchCode)}>
                              <span class="num">{b.withdrawalDate}</span>
                              <span class="ml-1.5">{b.routeSource}</span>
                              <span class="ml-1.5 text-xs text-muted-foreground num">{formatQty(b.startUsdt, 2)} USDT</span>
                            </SelectItem>
                          {/each}
                        </SelectContent>
                      </Select>
                    </div>
                    <Input type="text" inputmode="decimal" placeholder="分摊净 HKD" bind:value={sp.allocatedHkd} class="num w-24 sm:w-32" />
                    <Button type="button" variant="ghost" size="icon-sm" class="text-muted-foreground hover:text-destructive-muted" onclick={() => removePinnedSplit(idx)} aria-label="移除拆分">
                      <Trash2 class="size-3.5" aria-hidden="true" />
                    </Button>
                  </div>
                {/each}
              </div>
            {/if}
          </div>
        {/if}

        <div class="space-y-1.5">
          <label for="hk-note" class="block font-body text-sm font-medium text-foreground">备注</label>
          <Textarea id="hk-note" rows={2} placeholder="选填说明…" bind:value={note} />
        </div>

        {#if entryMode === "pending_audit" || auditNote}
          <div class="space-y-1.5">
            <label for="hk-audit" class="block font-body text-sm font-medium text-foreground">待核说明</label>
            <Input id="hk-audit" type="text" placeholder="需要核对的事项…" bind:value={auditNote} />
          </div>
        {/if}
      </DialogBody>

      <DialogFooter error={formError}>
        <Button type="button" variant="outline" disabled={submitting || batchSaving} onclick={() => (open = false)}>
          取消
        </Button>
        <Button type="submit" disabled={submitting || batchSaving}>
          {#if submitting}<Spinner class="size-4" />{/if}
          <span>{editing ? "保存修改" : matchedExisting ? "刷新已有记录" : "保存记录"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
