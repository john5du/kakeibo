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
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import { saveOfframpReconciliation } from "@/lib/api";
  import { ledgerToday } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type { ComputedReconciliation, OfframpChannel } from "@/lib/types";

  let {
    open = $bindable(false),
    editing = null,
    channels = [],
    onSaved
  }: {
    open?: boolean;
    editing?: ComputedReconciliation | null;
    channels?: OfframpChannel[];
    onSaved: () => void;
  } = $props();

  const reconChannels = $derived.by(() => {
    const usdt = channels.filter((c) => c.usageScope === "usdt");
    return usdt.length > 0 ? usdt : channels;
  });

  let recChannel = $state("ether.fi");
  let recDate = $state("");
  let recAppUsd = $state("");
  let recRedeemedUsdc = $state("");
  let recUnredeemedUsd = $state("");
  let recTokenQty = $state("");
  let recNote = $state("");
  let recBusy = $state(false);
  let recError = $state<string | null>(null);

  $effect(() => {
    if (!open) return;
    recError = null;
    recBusy = false;
    if (editing) {
      recChannel = editing.channelCode;
      recDate = editing.reconcileDate;
      recAppUsd = editing.appTotalCashbackUsd;
      recRedeemedUsdc = editing.redeemedUsdc;
      recUnredeemedUsd = editing.unredeemedUsd;
      recTokenQty = editing.redeemedTokenQty ?? "";
      recNote = editing.note;
    } else {
      const today = ledgerToday();
      recChannel = reconChannels.find((c) => c.code === "ether.fi")?.code ?? reconChannels[0]?.code ?? "ether.fi";
      recDate = `${today.year}-${String(today.month).padStart(2, "0")}-${String(today.day).padStart(2, "0")}`;
      recAppUsd = "";
      recRedeemedUsdc = "";
      recUnredeemedUsd = "";
      recTokenQty = "";
      recNote = "";
    }
  });

  async function submitRecon(e: SubmitEvent) {
    e.preventDefault();
    recError = null;
    recBusy = true;
    try {
      await saveOfframpReconciliation(
        {
          channelCode: recChannel,
          reconcileDate: recDate.trim(),
          appTotalCashbackUsd: recAppUsd.trim(),
          redeemedUsdc: recRedeemedUsdc.trim(),
          unredeemedUsd: recUnredeemedUsd.trim(),
          redeemedTokenQty: recTokenQty.trim() || null,
          note: recNote.trim()
        },
        editing?.id
      );
      emitToast({ level: "success", message: editing ? "核对记录已更新" : "已记录返现兑换快照" });
      open = false;
      onSaved();
    } catch (err) {
      recError = err instanceof Error ? err.message : "保存失败";
    } finally {
      recBusy = false;
    }
  }
</script>

<Dialog bind:open>
  <DialogContent size="sm">
    <DialogHeader>
      <DialogTitle>{editing ? "编辑返现兑换核对" : "新增返现兑换核对快照"}</DialogTitle>
      <DialogDescription>
        按渠道独立核对代币返现兑换实得与未兑换折合差额，不反写原池库存。
      </DialogDescription>
    </DialogHeader>
    <form onsubmit={submitRecon} oninput={() => (recError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="space-y-1.5">
          <span class="block font-body text-sm font-medium text-foreground">渠道</span>
          <Select bind:value={recChannel}>
            <SelectTrigger aria-label="选择渠道"><span>{recChannel}</span></SelectTrigger>
            <SelectContent>
              {#each reconChannels as ch (ch.code)}
                <SelectItem value={ch.code} label={ch.code}>{ch.code}（{ch.name}）</SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="rec-date" class="block font-body text-sm font-medium text-foreground">核对日期</label>
            <Input id="rec-date" type="date" bind:value={recDate} class="num" required />
          </div>
          <div class="space-y-1.5">
            <label for="rec-app" class="block font-body text-sm font-medium text-foreground">App 累计返现 (USD)</label>
            <Input id="rec-app" type="text" inputmode="decimal" placeholder="0.00" bind:value={recAppUsd} class="num" required />
          </div>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="rec-red" class="block font-body text-sm font-medium text-foreground">累计兑换实得 USDC</label>
            <Input id="rec-red" type="text" inputmode="decimal" placeholder="0.00" bind:value={recRedeemedUsdc} class="num" required />
          </div>
          <div class="space-y-1.5">
            <label for="rec-unred" class="block font-body text-sm font-medium text-foreground">未兑换折合 (USD)</label>
            <Input id="rec-unred" type="text" inputmode="decimal" placeholder="0.00" bind:value={recUnredeemedUsd} class="num" required />
          </div>
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1.5">
            <label for="rec-tok" class="block font-body text-sm font-medium text-foreground">累计已兑换代币数（选填）</label>
            <Input id="rec-tok" type="text" inputmode="decimal" placeholder="0.0000" bind:value={recTokenQty} class="num" />
          </div>
          <div class="space-y-1.5">
            <label for="rec-note" class="block font-body text-sm font-medium text-foreground">备注</label>
            <Input id="rec-note" type="text" placeholder="选填…" bind:value={recNote} />
          </div>
        </div>
      </DialogBody>
      <DialogFooter error={recError}>
        <Button type="button" variant="outline" disabled={recBusy} onclick={() => (open = false)}>取消</Button>
        <Button type="submit" disabled={recBusy}>
          {#if recBusy}<Spinner class="size-4" />{/if}
          <span>保存快照</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
