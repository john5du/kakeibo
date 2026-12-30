<script lang="ts">
  import { AlertTriangle, Check, RefreshCw } from "@lucide/svelte";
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
  import { fetchOfframpLedgerSync, saveOfframpUSDTUsage } from "@/lib/api";
  import { formatCNY, formatDateOnly, formatForeign, ledgerToday } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type {
    Account,
    ComputedUSDTUsage,
    OfframpChannel,
    OfframpLedgerSyncPreview
  } from "@/lib/types";

  let {
    open = $bindable(false),
    editing = null,
    channels = [],
    accounts = [],
    onSaved
  }: {
    open?: boolean;
    editing?: ComputedUSDTUsage | null;
    channels?: OfframpChannel[];
    accounts?: Account[];
    onSaved: () => void;
  } = $props();

  const usdtChannels = $derived(channels.filter((c) => c.usageScope === "usdt"));

  let periodInput = $state("");
  let channelCode = $state("ether.fi");
  let spendCny = $state("");
  let grossUsdc = $state("");
  let lockedCashbackRate = $state("");
  let ledgerTxCount = $state<number | null>(null);
  let markLedgerSynced = $state(false);
  let note = $state("");
  let submitting = $state(false);
  let formError = $state<string | null>(null);

  // Sync panel state (supports both month sync and custom date-range split for mid-month rate changes!)
  let syncOpen = $state(false);
  let syncAccountOverride = $state<string>("auto");
  let syncUseRange = $state(false);
  let syncStartDate = $state("");
  let syncEndDate = $state("");
  let syncIncludeTrips = $state(true);
  let syncLoading = $state(false);
  let syncError = $state<string | null>(null);
  let syncPreview = $state<OfframpLedgerSyncPreview | null>(null);

  const selectedChannel = $derived(usdtChannels.find((c) => c.code === channelCode) ?? null);

  $effect(() => {
    if (!open) return;
    formError = null;
    submitting = false;
    syncOpen = false;
    syncPreview = null;
    syncError = null;
    syncAccountOverride = "auto";
    syncUseRange = false;
    syncStartDate = "";
    syncEndDate = "";
    syncIncludeTrips = true;
    markLedgerSynced = false;

    if (editing) {
      periodInput = editing.periodInput;
      channelCode = editing.channelCode;
      spendCny = editing.spendCny;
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
      grossUsdc = "";
      lockedCashbackRate = "";
      ledgerTxCount = null;
      note = "";
    }
  });

  async function runLedgerSync() {
    syncError = null;
    syncLoading = true;
    try {
      const overrideId = syncAccountOverride !== "auto" ? Number(syncAccountOverride) : undefined;
      syncPreview = await fetchOfframpLedgerSync({
        channelCode,
        accountId: overrideId,
        period: syncUseRange ? undefined : periodInput.trim(),
        startDate: syncUseRange ? syncStartDate.trim() : undefined,
        endDate: syncUseRange ? syncEndDate.trim() : undefined,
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
    spendCny = syncPreview.matchedCnyTotal;
    grossUsdc = syncPreview.matchedForeignTotal;
    ledgerTxCount = syncPreview.matchedCount;
    markLedgerSynced = true;
    if (syncUseRange && syncEndDate.trim()) {
      periodInput = syncEndDate.trim();
    }
    if (!note.trim()) {
      const tripSuffix = syncPreview.tripExpenseCount > 0 ? `（含旅行 ${syncPreview.tripExpenseCount} 笔）` : "";
      note = `记账本 ${syncPreview.matchedCount} 笔${tripSuffix}`;
    }
    emitToast({ level: "success", message: `已填入 ${syncPreview.matchedCount} 笔流水汇总，可继续微调` });
  }

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    formError = null;
    submitting = true;
    try {
      const ratePct = lockedCashbackRate.trim();
      await saveOfframpUSDTUsage(
        {
          periodInput: periodInput.trim(),
          channelCode,
          spendCny: spendCny.trim(),
          grossUsdc: grossUsdc.trim(),
          lockedCashbackRate: ratePct ? `${ratePct}%` : null,
          ledgerTxCount,
          markLedgerSynced,
          note: note.trim()
        },
        editing?.id
      );
      emitToast({
        level: "success",
        message: editing ? `已更新 ${editing.usageCode}` : "已新增 USDT 直刷消费"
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
      <DialogTitle>{editing ? `编辑直刷消费 ${editing.usageCode}` : "新增 USDT/USDC 直刷消费"}</DialogTitle>
      <DialogDescription>
        按上月末原池持仓均价在消费当月结转成本；若当月返现率发生月中调整，请按日期（YYYY-MM-DD）分段录入。
      </DialogDescription>
    </DialogHeader>

    <form onsubmit={handleSubmit} oninput={() => (formError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div class="space-y-1.5">
            <label for="us-period" class="block font-body text-sm font-medium text-foreground">消费月份或日期</label>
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
            <span class="block font-body text-sm font-medium text-foreground">渠道</span>
            <Select bind:value={channelCode}>
              <SelectTrigger>
                <span>{selectedChannel?.code ?? channelCode}</span>
              </SelectTrigger>
              <SelectContent>
                {#each usdtChannels as ch (ch.code)}
                  <SelectItem value={ch.code} label={ch.code}>{ch.code}</SelectItem>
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
              placeholder="留空按生效日期表"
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
                按月或自定义起止日期（用于月中返现率分段）聚合主账本 + 旅行明细外币消费。
              </p>
            </div>
            <Button type="button" variant="outline" size="sm" disabled={syncLoading} onclick={runLedgerSync}>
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
              <span>含旅行明细</span>
            </label>

            <label class="inline-flex cursor-pointer items-center gap-1.5 font-body text-foreground">
              <input type="checkbox" bind:checked={syncUseRange} class="size-4 accent-[var(--color-accent)]" />
              <span>自定义日期分段</span>
            </label>
          </div>

          {#if syncUseRange}
            <div class="grid grid-cols-2 gap-2">
              <Input type="date" bind:value={syncStartDate} class="num h-8 text-xs" />
              <Input type="date" bind:value={syncEndDate} class="num h-8 text-xs" />
            </div>
          {/if}

          {#if syncOpen}
            {#if syncError}
              <div class="surface-status-destructive border px-3 py-2 font-body text-xs">{syncError}</div>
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
                      合计 <span class="num font-medium text-foreground">{formatForeign(syncPreview.matchedForeignTotal, "USDC")}</span> /
                      <span class="num font-medium text-foreground">{formatCNY(syncPreview.matchedCnyTotal)}</span>
                    </p>
                  </div>
                  <Button type="button" size="sm" disabled={syncPreview.matchedCount === 0} onclick={applySyncPreview}>
                    <Check class="size-3.5" aria-hidden="true" />
                    <span>填入表单</span>
                  </Button>
                </div>

                {#if syncPreview.unmatchedCount > 0}
                  <div class="surface-status-warning flex items-start gap-2 border px-2.5 py-2 text-xs">
                    <AlertTriangle class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
                    <span>
                      另有 <span class="num font-medium">{syncPreview.unmatchedCount}</span> 笔（共 <span class="num">{formatCNY(syncPreview.unmatchedCnyTotal)}</span>）缺少外币金额或币种不匹配。
                    </span>
                  </div>
                {/if}

                {#if syncPreview.items.length > 0}
                  <div class="max-h-36 overflow-y-auto border border-border bg-card">
                    <table class="w-full text-left text-xs">
                      <thead class="border-b border-border bg-surface-subtle/60 font-body text-muted-foreground">
                        <tr>
                          <th class="px-2 py-1">日期</th>
                          <th class="px-2 py-1">来源 / 备注</th>
                          <th class="px-2 py-1 text-right">外币</th>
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
                            <td class="num px-2 py-1 text-right whitespace-nowrap">{it.foreignAmount ?? "—"} {it.foreignCurrency ?? ""}</td>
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

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="us-cny" class="block font-body text-sm font-medium text-foreground">消费 CNY 金额</label>
            <Input id="us-cny" type="text" inputmode="decimal" placeholder="0.00" bind:value={spendCny} class="num" required />
          </div>
          <div class="space-y-1.5">
            <label for="us-usdc" class="block font-body text-sm font-medium text-foreground">毛扣 USDC（最多 3 位小数）</label>
            <Input id="us-usdc" type="text" inputmode="decimal" placeholder="0.000" bind:value={grossUsdc} class="num" required />
          </div>
        </div>

        <div class="space-y-1.5">
          <label for="us-note" class="block font-body text-sm font-medium text-foreground">备注</label>
          <Textarea id="us-note" rows={2} placeholder="选填说明…" bind:value={note} />
        </div>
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
