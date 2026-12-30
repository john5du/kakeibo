<script lang="ts">
  import { AlertTriangle, Check, Plus, RefreshCw, Trash2 } from "@lucide/svelte";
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
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import Textarea from "@/components/ui/textarea.svelte";
  import {
    HKD_ENTRY_MODE_LABELS,
    HKD_USAGE_TYPE_LABELS
  } from "@/components/kakeibo/offramp/formatters";
  import { fetchOfframpLedgerSync, saveOfframpHKDUsage } from "@/lib/api";
  import { formatCNY, formatDateOnly, formatForeign, ledgerToday } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type {
    Account,
    ComputedBatch,
    ComputedHKDUsage,
    OfframpChannel,
    OfframpHKDEntryMode,
    OfframpHKDUsageType,
    OfframpLedgerSyncPreview
  } from "@/lib/types";

  let {
    open = $bindable(false),
    editing = null,
    channels = [],
    accounts = [],
    batches = [],
    onSaved
  }: {
    open?: boolean;
    editing?: ComputedHKDUsage | null;
    channels?: OfframpChannel[];
    accounts?: Account[];
    batches?: ComputedBatch[];
    onSaved: () => void;
  } = $props();

  const hkdChannels = $derived(channels.filter((c) => c.usageScope === "hkd"));
  const hkdPoolBatches = $derived(batches.filter((b) => b.poolCurrency === "HKD"));

  let entryMode = $state<OfframpHKDEntryMode>("auto");
  let periodInput = $state("");
  let usageType = $state<OfframpHKDUsageType>("card_spend");
  let channelCode = $state("HSBC");
  let usedHkd = $state("");
  let spendCny = $state("");
  let fxReceivedCny = $state("");
  let lockedCashbackRate = $state("");
  let pinnedBatchCode = $state("");
  let pinnedSplits = $state<{ batchCode: string; allocatedHkd: string }[]>([]);
  let ledgerTxCount = $state<number | null>(null);
  let markLedgerSynced = $state(false);
  let note = $state("");
  let auditNote = $state("");
  let submitting = $state(false);
  let formError = $state<string | null>(null);

  // Ledger Sync state
  let syncOpen = $state(false);
  let syncAccountOverride = $state<string>("auto");
  let syncIncludeTrips = $state(true);
  let syncLoading = $state(false);
  let syncError = $state<string | null>(null);
  let syncPreview = $state<OfframpLedgerSyncPreview | null>(null);

  const selectedChannel = $derived(hkdChannels.find((c) => c.code === channelCode) ?? null);

  $effect(() => {
    if (!open) return;
    formError = null;
    submitting = false;
    syncOpen = false;
    syncPreview = null;
    syncError = null;
    syncAccountOverride = "auto";
    syncIncludeTrips = true;
    markLedgerSynced = false;

    if (editing) {
      entryMode = editing.entryMode;
      periodInput = editing.periodInput;
      usageType = editing.usageType;
      channelCode = editing.channelCode || (hkdChannels[0]?.code ?? "HSBC");
      usedHkd = editing.usedHkd ?? "";
      spendCny = editing.spendCny ?? "";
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
      fxReceivedCny = "";
      lockedCashbackRate = "";
      pinnedBatchCode = "";
      pinnedSplits = [];
      ledgerTxCount = null;
      note = "";
      auditNote = "";
    }
  });

  async function runLedgerSync() {
    syncError = null;
    const p = periodInput.trim();
    if (!p) {
      syncError = "请先填写月份（YYYY-MM）或日期（YYYY-MM-DD）再同步流水。";
      return;
    }
    syncLoading = true;
    try {
      const overrideId = syncAccountOverride !== "auto" ? Number(syncAccountOverride) : undefined;
      syncPreview = await fetchOfframpLedgerSync({
        channelCode,
        accountId: overrideId,
        period: p,
        includeTrips: syncIncludeTrips
      });
      syncOpen = true;
    } catch (err) {
      syncError = err instanceof Error ? err.message : "拉取记账流水失败";
      syncOpen = true;
    } finally {
      syncLoading = false;
    }
  }

  function applySyncPreview() {
    if (!syncPreview) return;
    usedHkd = syncPreview.matchedForeignTotal;
    spendCny = syncPreview.matchedCnyTotal;
    ledgerTxCount = syncPreview.matchedCount;
    markLedgerSynced = true;
    if (!note.trim()) {
      const tripSuffix = syncPreview.tripExpenseCount > 0 ? `（含旅行 ${syncPreview.tripExpenseCount} 笔）` : "";
      note = `记账本 ${syncPreview.matchedCount} 笔${tripSuffix}`;
    }
    emitToast({ level: "success", message: `已填入 ${syncPreview.matchedCount} 笔流水汇总，可继续微调` });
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

      await saveOfframpHKDUsage(
        {
          entryMode,
          periodInput: periodInput.trim(),
          usageType,
          channelCode: usageType === "card_spend" ? channelCode : "",
          usedHkd: usedHkd.trim() || null,
          spendCny: usageType === "card_spend" ? spendCny.trim() || null : null,
          fxReceivedCny: usageType === "card_spend" ? null : fxReceivedCny.trim() || null,
          lockedCashbackRate: usageType === "card_spend" ? lockedRatePayload : null,
          pinnedBatchCode: entryMode === "pinned" || entryMode === "pending_audit" ? pinnedBatchCode.trim() : "",
          pinnedSplits: entryMode === "pinned" ? pinnedSplits.filter((s) => s.batchCode.trim() && s.allocatedHkd.trim()) : [],
          ledgerTxCount,
          markLedgerSynced,
          note: note.trim(),
          auditNote: auditNote.trim()
        },
        editing?.id
      );
      emitToast({
        level: "success",
        message: editing ? `已更新 ${editing.usageCode}` : "已新增 HKD 去向记录"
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
      <DialogTitle>{editing ? `编辑 HKD 去向 ${editing.usageCode}` : "新增 HKD 去向"}</DialogTitle>
      <DialogDescription>
        支持刷卡消费（可一键从主账+旅行账本流水同步）、换成 CNY 及计划换汇，默认自动按入池时间 FIFO 分摊。
      </DialogDescription>
    </DialogHeader>

    <form onsubmit={handleSubmit} oninput={() => (formError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div class="space-y-1.5">
            <span class="block font-body text-sm font-medium text-foreground">去向类型</span>
            <Select bind:value={usageType}>
              <SelectTrigger><span>{HKD_USAGE_TYPE_LABELS[usageType]}</span></SelectTrigger>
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
              <SelectTrigger><span>{HKD_ENTRY_MODE_LABELS[entryMode]}</span></SelectTrigger>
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
              {usageType === "card_spend" ? "消费月份/日期" : "换汇日期/月份"}
            </label>
            <Input
              id="hk-period"
              type="text"
              placeholder={usageType === "card_spend" ? "2026-12" : "2026-12-30"}
              bind:value={periodInput}
              class="num"
            />
          </div>
        </div>

        {#if usageType === "card_spend"}
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div class="space-y-1.5">
              <span class="block font-body text-sm font-medium text-foreground">返现卡渠道</span>
              <Select bind:value={channelCode}>
                <SelectTrigger>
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
                placeholder="留空按参数表自动计算"
                bind:value={lockedCashbackRate}
                class="num"
              />
            </div>
          </div>

          <!-- Built-in Ledger Sync Panel -->
          <div class="almanac-well space-y-3 p-3.5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div>
                <p class="font-display text-sm font-semibold text-foreground">从记账流水同步汇总</p>
                <p class="font-body text-xs text-muted-foreground">
                  聚合主账本支出 + 旅行账本明细（自动排除旅行结账重复），填入后仍可手工微调。
                </p>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={syncLoading}
                onclick={runLedgerSync}
              >
                {#if syncLoading}
                  <Spinner class="size-3.5" />
                {:else}
                  <RefreshCw class="size-3.5" aria-hidden="true" />
                {/if}
                <span>拉取流水</span>
              </Button>
            </div>

            <div class="flex flex-wrap items-center gap-3 text-xs">
              <div class="flex items-center gap-1.5">
                <span class="font-body text-muted-foreground">账户</span>
                <div class="w-40">
                  <Select bind:value={syncAccountOverride}>
                    <SelectTrigger size="sm">
                      <span>
                        {syncAccountOverride === "auto"
                          ? selectedChannel?.accountName
                            ? `默认（${selectedChannel.accountName}）`
                            : "未绑定（请选择）"
                          : accounts.find((a) => String(a.id) === syncAccountOverride)?.name ?? "选择账户"}
                      </span>
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="auto" label="使用渠道绑定账户">使用渠道绑定账户</SelectItem>
                      {#each accounts as acc (acc.id)}
                        <SelectItem value={String(acc.id)} label={acc.name}>
                          {acc.name}（{acc.defaultCurrency}）
                        </SelectItem>
                      {/each}
                    </SelectContent>
                  </Select>
                </div>
              </div>

              <label class="inline-flex cursor-pointer items-center gap-1.5 font-body text-foreground">
                <input type="checkbox" bind:checked={syncIncludeTrips} class="size-4 accent-[var(--color-accent)]" />
                <span>包含旅行明细消费</span>
              </label>
            </div>

            {#if syncOpen}
              {#if syncError}
                <div class="surface-status-destructive border px-3 py-2 font-body text-xs">
                  {syncError}
                </div>
              {:else if syncPreview}
                <div class="space-y-2.5 border-t border-border pt-2.5">
                  <div class="flex flex-wrap items-center justify-between gap-2">
                    <div class="space-y-0.5 text-xs">
                      <p class="font-body text-foreground">
                        账户 <span class="font-medium">{syncPreview.accountName}</span>（<span class="num">{syncPreview.startDate} ~ {syncPreview.endDate}</span>）
                      </p>
                      <p class="text-muted-foreground">
                        匹配 <span class="num font-medium text-foreground">{syncPreview.matchedCount}</span> 笔
                        （主账 <span class="num">{syncPreview.mainLedgerCount}</span> + 旅行 <span class="num">{syncPreview.tripExpenseCount}</span>）·
                        合计 <span class="num font-medium text-foreground">{formatForeign(syncPreview.matchedForeignTotal, "HKD")}</span> /
                        <span class="num font-medium text-foreground">{formatCNY(syncPreview.matchedCnyTotal)}</span>
                      </p>
                    </div>
                    <Button
                      type="button"
                      size="sm"
                      disabled={syncPreview.matchedCount === 0}
                      onclick={applySyncPreview}
                    >
                      <Check class="size-3.5" aria-hidden="true" />
                      <span>填入表单</span>
                    </Button>
                  </div>

                  {#if syncPreview.unmatchedCount > 0}
                    <div class="surface-status-warning flex items-start gap-2 border px-2.5 py-2 text-xs">
                      <AlertTriangle class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
                      <div>
                        另有 <span class="num font-medium">{syncPreview.unmatchedCount}</span> 笔该账户支出（共 <span class="num">{formatCNY(syncPreview.unmatchedCnyTotal)}</span>）未填港币原额或币种非 HKD，未计入上述汇总。
                      </div>
                    </div>
                  {/if}

                  {#if syncPreview.items.length > 0}
                    <div class="max-h-36 overflow-y-auto border border-border bg-card">
                      <table class="w-full text-left text-xs">
                        <thead class="border-b border-border bg-surface-subtle/60 font-body text-muted-foreground">
                          <tr>
                            <th class="px-2 py-1">日期</th>
                            <th class="px-2 py-1">来源 / 备注</th>
                            <th class="px-2 py-1 text-right">HKD</th>
                            <th class="px-2 py-1 text-right">CNY</th>
                          </tr>
                        </thead>
                        <tbody class="divide-y divide-border">
                          {#each syncPreview.items as it (`${it.source}-${it.id}`)}
                            <tr>
                              <td class="num px-2 py-1 whitespace-nowrap text-muted-foreground">{formatDateOnly(it.occurredAt)}</td>
                              <td class="px-2 py-1">
                                {#if it.source === "trip_expense"}
                                  <Badge variant="info" class="mr-1 px-1 py-0 text-[10px]">旅行</Badge>
                                {/if}
                                <span class="text-foreground">{it.note || `${it.categoryEmoji}${it.categoryName}`}</span>
                              </td>
                              <td class="num px-2 py-1 text-right whitespace-nowrap">{it.foreignAmount ?? "—"}</td>
                              <td class="num px-2 py-1 text-right whitespace-nowrap">{it.amountCny}</td>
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
        {/if}

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="hk-used" class="block font-body text-sm font-medium text-foreground">使用 HKD（返现前）</label>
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
              <label for="hk-cny" class="block font-body text-sm font-medium text-foreground">消费 CNY 金额</label>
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
                {usageType === "planned_fx" ? "换汇 CNY 到账（计划阶段留空）" : "换汇 CNY 到账"}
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

        {#if entryMode === "pinned" || entryMode === "pending_audit"}
          <div class="space-y-3 border border-border bg-surface-subtle/40 p-3.5">
            <div class="space-y-1.5">
              <label for="hk-pinned" class="block font-body text-sm font-medium text-foreground">
                {entryMode === "pinned" ? "指定原出金批次" : "关联参考批次（选填）"}
              </label>
              {#if hkdPoolBatches.length > 0}
                <Select bind:value={pinnedBatchCode}>
                  <SelectTrigger><span class="num">{pinnedBatchCode || "选择批次"}</span></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="" label="留空">留空</SelectItem>
                    {#each hkdPoolBatches as b (b.batchCode)}
                      <SelectItem value={b.batchCode} label={b.batchCode}>
                        <span class="num">{b.batchCode}</span>
                        <span class="ml-2 text-xs text-muted-foreground">({b.resolvedPoolDate})</span>
                      </SelectItem>
                    {/each}
                  </SelectContent>
                </Select>
              {:else}
                <Input id="hk-pinned" type="text" placeholder="WD-20250618-01" bind:value={pinnedBatchCode} class="num" />
              {/if}
            </div>

            {#if entryMode === "pinned"}
              <div class="space-y-2">
                <div class="flex items-center justify-between">
                  <span class="font-body text-xs text-muted-foreground">
                    跨多个原批次拆分（如仅归属单批则无需添加）
                  </span>
                  <Button type="button" variant="outline" size="sm" onclick={addPinnedSplit}>
                    <Plus class="size-3.5" aria-hidden="true" />
                    <span>添加拆分配额</span>
                  </Button>
                </div>
                {#each pinnedSplits as sp, idx (idx)}
                  <div class="flex items-center gap-2">
                    <Input type="text" placeholder="批次号 WD-..." bind:value={sp.batchCode} class="num flex-1" />
                    <Input type="text" inputmode="decimal" placeholder="分摊净HKD" bind:value={sp.allocatedHkd} class="num w-32" />
                    <Button type="button" variant="ghost" size="icon-sm" onclick={() => removePinnedSplit(idx)} aria-label="移除拆分">
                      <Trash2 class="size-4 text-destructive-muted" aria-hidden="true" />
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
        <Button type="button" variant="outline" disabled={submitting} onclick={() => (open = false)}>
          取消
        </Button>
        <Button type="submit" disabled={submitting}>
          {#if submitting}<Spinner class="size-4" />{/if}
          <span>{editing ? "保存修改" : "保存记录"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
