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
  import Spinner from "@/components/ui/spinner.svelte";
  import Textarea from "@/components/ui/textarea.svelte";
  import UsageChannelFields from "@/components/kakeibo/offramp/dialogs/usage-channel-fields.svelte";
  import UsagePaymentFields from "@/components/kakeibo/offramp/dialogs/usage-payment-fields.svelte";
  import LedgerSyncPanel from "@/components/kakeibo/offramp/dialogs/ledger-sync-panel.svelte";
  import { formatUSDTUsageLabel } from "@/components/kakeibo/offramp/formatters";
  import { saveOfframpUSDTUsage } from "@/lib/api";
  import { getMonthGroupKey, hasPaymentFee } from "@/lib/format";
  import { cashbackRateInput, findMatchingUSDTUsage, formatSyncSegmentNote, lockedRatePayload } from "@/lib/offramp-sync";
  import { saveUsageSegments } from "@/lib/offramp-sync-save";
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
      feeCny = hasPaymentFee(editing.feeCny) ? editing.feeCny : "";
      grossUsdc = editing.grossUsdc;
      lockedCashbackRate = cashbackRateInput(editing.lockedCashbackRate);
      ledgerTxCount = editing.ledgerTxCount ?? null;
      note = editing.note;
    } else {
      periodInput = getMonthGroupKey(new Date());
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
    feeCny = hasPaymentFee(segment.matchedFeeCnyTotal) ? (segment.matchedFeeCnyTotal ?? "") : "";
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
      const message = await saveUsageSegments({
        scope: "usdt",
        segments: preview.segments,
        channelCode,
        existingUsages,
        cashbackRules,
        lockedCashbackRate,
        note,
        lastAutoNote
      });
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
      const targetId = editing?.id ?? matchedExisting?.id;
      await saveOfframpUSDTUsage(
        {
          periodInput: periodInput.trim(),
          channelCode,
          spendCny: spendCny.trim(),
          feeCny: feeCny.trim() || "0.00",
          grossUsdc: grossUsdc.trim(),
          lockedCashbackRate: lockedRatePayload(lockedCashbackRate),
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
        记录 USDT 直刷消费，按上月末原池均价结转。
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

          <UsageChannelFields
            channels={usdtChannels}
            accountName={selectedChannel?.accountName}
            rateId="us-rate"
            bind:channelCode
            bind:lockedCashbackRate
          />
        </div>

        <LedgerSyncPanel
          {matchedExisting}
          dialogOpen={open}
          {channelCode}
          {periodInput}
          {accounts}
          currencyLabel={selectedCurrency}
          allowDateRange={true}
          description="拉取主账本与旅行 USD/U 消费，填入后可微调。"
          unmatchedLabel="未填外币或币种不匹配，未计入。"
          showItemCurrency={true}
          autoSync={!editing}
          hasBoundAccount={Boolean(selectedChannel?.accountId)}
          canBatchSave={!editing}
          {batchSaving}
          disableBatchSave={submitting}
          onApplySegment={applySegment}
          onSaveAllSegments={saveAllSegments}
        />

        <UsagePaymentFields
          scope="usdt"
          currency={selectedCurrency}
          bind:foreignAmount={grossUsdc}
          bind:spendCny
          bind:feeCny
        />

        <div class="space-y-1.5">
          <label for="us-note" class="block font-body text-sm font-medium text-foreground">备注</label>
          <Textarea id="us-note" rows={2} placeholder="选填" bind:value={note} />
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
