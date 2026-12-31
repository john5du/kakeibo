<script lang="ts">
  import { RefreshCw } from "@lucide/svelte";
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
  import { formatUSDTUsageLabel } from "@/components/kakeibo/offramp/formatters";
  import { batchCreateOfframpUSDTUsages, saveOfframpUSDTUsage } from "@/lib/api";
  import { formatCNY, formatCentsToDecimal, ledgerToday, parseDecimalToCents } from "@/lib/format";
  import { findMatchingUSDTUsage, formatSyncSegmentNote } from "@/lib/offramp-sync";
  import { emitToast } from "@/lib/toast";
  import type {
    Account,
    ComputedUSDTUsage,
    OfframpCashbackRule,
    OfframpChannel,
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
    onSaved
  }: {
    open?: boolean;
    editing?: ComputedUSDTUsage | null;
    existingUsages?: ComputedUSDTUsage[];
    cashbackRules?: OfframpCashbackRule[];
    channels?: OfframpChannel[];
    accounts?: Account[];
    onSaved: () => void;
  } = $props();

  const usdtChannels = $derived(channels.filter((c) => c.usageScope === "usdt"));

  let periodInput = $state("");
  let channelCode = $state("ether.fi");
  let spendCny = $state("");
  let feeCny = $state("");
  let grossUsdc = $state("");
  let lockedCashbackRate = $state("");
  let ledgerTxCount = $state<number | null>(null);
  let markLedgerSynced = $state(false);
  let note = $state("");
  let submitting = $state(false);
  let batchSaving = $state(false);
  let formError = $state<string | null>(null);
  let lastAutoNote = "";

  const selectedChannel = $derived(usdtChannels.find((c) => c.code === channelCode) ?? null);
  const selectedCurrency = $derived(selectedChannel?.currency?.trim().toUpperCase() || "USDC");
  const matchedExisting = $derived(
    !editing ? findMatchingUSDTUsage(existingUsages, cashbackRules, channelCode, periodInput) : null
  );
  const grossSpendPreview = $derived.by(() => {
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
      periodInput = editing.periodInput;
      channelCode = editing.channelCode;
      spendCny = editing.spendCny;
      feeCny = (parseDecimalToCents(editing.feeCny ?? "0") ?? 0) > 0 ? editing.feeCny : "";
      grossUsdc = editing.grossUsdc;
      lockedCashbackRate = editing.lockedCashbackRate
        ? String(Number((Number(editing.lockedCashbackRate) * 100).toFixed(4)))
        : "";
      ledgerTxCount = editing.ledgerTxCount ?? null;
      note = editing.note;
    } else {
      const today = ledgerToday();
      periodInput = `${today.year}-${String(today.month).padStart(2, "0")}`;
      channelCode = usdtChannels[0]?.code ?? "ether.fi";
      spendCny = "";
      feeCny = "";
      grossUsdc = "";
      lockedCashbackRate = "";
      ledgerTxCount = null;
      note = "";
    }
  });

  function applySegment(
    segment: OfframpLedgerSyncSegment,
    preview: OfframpLedgerSyncPreview,
    usedRange: boolean
  ) {
    periodInput = segment.periodInput;
    spendCny = segment.matchedCnyTotal;
    feeCny = (parseDecimalToCents(segment.matchedFeeCnyTotal ?? "0") ?? 0) > 0 ? (segment.matchedFeeCnyTotal ?? "") : "";
    grossUsdc = segment.matchedForeignTotal;
    ledgerTxCount = segment.matchedCount;
    markLedgerSynced = true;
    const nextAutoNote = formatSyncSegmentNote(segment, preview.hasMultipleSegments || usedRange);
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
    if (!preview.hasMultipleSegments || editing) return;
    formError = null;
    batchSaving = true;
    try {
      const ratePct = lockedCashbackRate.trim();
      const lockedRatePayload = ratePct ? `${ratePct}%` : null;
      const customNotePrefix = note.trim() && note.trim() !== lastAutoNote ? `${note.trim()} · ` : "";
      const usedUpdateIds = new Set<number>();
      const toCreate: {
        periodInput: string;
        channelCode: string;
        spendCny: string;
        feeCny: string;
        grossUsdc: string;
        lockedCashbackRate: string | null;
        ledgerTxCount: number;
        markLedgerSynced: boolean;
        note: string;
      }[] = [];
      const toUpdate: { id: number; payload: (typeof toCreate)[number] }[] = [];

      for (const seg of preview.segments) {
        const segNote = `${customNotePrefix}${formatSyncSegmentNote(seg, true)}`;
        const payload = {
          periodInput: seg.periodInput,
          channelCode,
          spendCny: seg.matchedCnyTotal,
          feeCny: seg.matchedFeeCnyTotal ?? "0.00",
          grossUsdc: seg.matchedForeignTotal,
          lockedCashbackRate: lockedRatePayload,
          ledgerTxCount: seg.matchedCount,
          markLedgerSynced: true,
          note: segNote
        };
        const match = findMatchingUSDTUsage(existingUsages, cashbackRules, channelCode, seg.periodInput);
        if (match && !usedUpdateIds.has(match.id)) {
          usedUpdateIds.add(match.id);
          toUpdate.push({ id: match.id, payload });
        } else {
          toCreate.push(payload);
        }
      }

      for (const item of toUpdate) {
        await saveOfframpUSDTUsage(item.payload, item.id);
      }
      if (toCreate.length > 0) {
        await batchCreateOfframpUSDTUsages(toCreate);
      }

      const message =
        toCreate.length > 0 && toUpdate.length > 0
          ? `已同步 ${preview.segments.length} 段：新增 ${toCreate.length} 条、刷新 ${toUpdate.length} 条`
          : toUpdate.length > 0
            ? `已刷新 ${toUpdate.length} 条 USDT 去向记录`
            : `已按分段保存 ${toCreate.length} 条 USDT 去向记录`;
      emitToast({ level: "success", message });
      open = false;
      onSaved();
    } catch (err) {
      formError = err instanceof Error ? err.message : "分条保存失败，请重试";
    } finally {
      batchSaving = false;
    }
  }

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    formError = null;
    submitting = true;
    try {
      const ratePct = lockedCashbackRate.trim();
      const targetId = editing?.id ?? matchedExisting?.id;
      await saveOfframpUSDTUsage(
        {
          periodInput: periodInput.trim(),
          channelCode,
          spendCny: spendCny.trim(),
          feeCny: feeCny.trim() || "0.00",
          grossUsdc: grossUsdc.trim(),
          lockedCashbackRate: ratePct ? `${ratePct}%` : null,
          ledgerTxCount,
          markLedgerSynced,
          note: note.trim() || (!editing && matchedExisting ? matchedExisting.note : "")
        },
        targetId
      );
      emitToast({
        level: "success",
        message: editing
          ? "已更新 USDT 去向记录"
          : matchedExisting
            ? "已刷新同月同档 USDT 去向记录"
            : "已新增 USDT 去向记录"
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
      <DialogTitle>{editing ? `编辑 USDT 去向 · ${formatUSDTUsageLabel(editing)}` : "新增 USDT 去向"}</DialogTitle>
      <DialogDescription>
        记录 USDT 消费去向，按消费月上月末原池均价结转成本；支持从主账本 + 旅行明细一键同步，跨月或跨返现生效日将自动分段。
      </DialogDescription>
    </DialogHeader>

    <form onsubmit={handleSubmit} oninput={() => (formError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div class="space-y-1.5">
            <label for="us-period" class="block font-body text-sm font-medium text-foreground">消费月份 / 日期</label>
            <Input
              id="us-period"
              type="text"
              placeholder="2026-12 或 2026-12-15"
              bind:value={periodInput}
              class="num"
              required
            />
          </div>

          <div class="space-y-1.5">
            <span class="block font-body text-sm font-medium text-foreground">消费渠道</span>
            <Select bind:value={channelCode}>
              <SelectTrigger aria-label="选择消费渠道">
                <span>
                  {selectedChannel ? `${selectedChannel.code}${selectedChannel.accountName ? `（${selectedChannel.accountName}）` : ""}` : channelCode}
                </span>
              </SelectTrigger>
              <SelectContent>
                {#each usdtChannels as ch (ch.code)}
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
            <label for="us-rate" class="block font-body text-sm font-medium text-foreground">锁定返现率 %（选填）</label>
            <Input
              id="us-rate"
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
              已有 <span class="num font-mono font-medium">{matchedExisting.periodInput}</span>「{matchedExisting.channelCode}」同月同档记录（<span class="num font-mono">{formatCNY(matchedExisting.spendCny)}</span> / <span class="num font-mono">{matchedExisting.grossUsdc} {selectedCurrency}</span>），保存时将自动覆盖刷新。
            </p>
          </div>
        {/if}

        <LedgerSyncPanel
          dialogOpen={open}
          {channelCode}
          {periodInput}
          {accounts}
          currencyLabel={selectedCurrency}
          allowDateRange={true}
          description="聚合主账本 + 旅行明细中的 USD/USDC/USDT 消费，按月界与返现生效日自动分段，填入后可手工微调。"
          unmatchedLabel="未填外币原额或币种非 USD/USDC/USDT，未计入上述汇总。"
          showItemCurrency={true}
          autoSync={!editing}
          hasBoundAccount={Boolean(selectedChannel?.accountId)}
          canBatchSave={!editing}
          {batchSaving}
          disableBatchSave={submitting}
          onApplySegment={applySegment}
          onSaveAllSegments={saveAllSegments}
        />

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="us-usdc" class="block font-body text-sm font-medium text-foreground">毛额 {selectedCurrency}（返现前，最多 3 位小数）</label>
            <Input id="us-usdc" type="text" inputmode="decimal" placeholder="0.000" bind:value={grossUsdc} class="num" required />
          </div>
          <div class="space-y-1.5">
            <label for="us-cny" class="block font-body text-sm font-medium text-foreground">消费 CNY（已扣手续费）</label>
            <Input id="us-cny" type="text" inputmode="decimal" placeholder="0.00" bind:value={spendCny} class="num" required />
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 sm:items-end">
          <div class="space-y-1.5">
            <label for="us-fee" class="block font-body text-sm font-medium text-foreground">支付手续费 CNY（选填）</label>
            <Input id="us-fee" type="text" inputmode="decimal" placeholder="0.00" bind:value={feeCny} class="num" />
          </div>
          <div class="pb-1.5 font-body text-xs text-muted-foreground">
            {#if grossSpendPreview}
              含费实付总额 <span class="num font-mono font-medium text-foreground">{formatCNY(grossSpendPreview)}</span>，用于对照展示不含手续费的汇率与成本差。
            {:else}
              默认 0；填写后可在资金去向对照查看不含手续费的汇率与成本差。
            {/if}
          </div>
        </div>

        <div class="space-y-1.5">
          <label for="us-note" class="block font-body text-sm font-medium text-foreground">备注</label>
          <Textarea id="us-note" rows={2} placeholder="选填说明…" bind:value={note} />
        </div>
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
