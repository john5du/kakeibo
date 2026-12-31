import {
  batchCreateOfframpHKDUsages,
  batchCreateOfframpUSDTUsages,
  saveOfframpHKDUsage,
  saveOfframpUSDTUsage
} from "@/lib/api";
import {
  findMatchingHKDUsage,
  findMatchingUSDTUsage,
  formatSyncSegmentNote,
  isSyncActionable,
  lockedRatePayload,
  type MonthlySyncPlanItem
} from "@/lib/offramp-sync";
import type {
  ComputedHKDUsage,
  ComputedUSDTUsage,
  OfframpCashbackRule,
  OfframpLedgerSyncSegment,
  OfframpUsageScope,
  SaveOfframpHKDUsagePayload,
  SaveOfframpUSDTUsagePayload
} from "@/lib/types";

interface SyncWrite {
  id?: number;
  scope: OfframpUsageScope;
  segment: OfframpLedgerSyncSegment;
  channelCode: string;
  lockedCashbackRate: string | null;
  note: string;
  auditNote?: string;
}

function commonFields({ segment, channelCode, lockedCashbackRate, note }: SyncWrite) {
  return {
    periodInput: segment.periodInput,
    channelCode,
    spendCny: segment.matchedCnyTotal,
    feeCny: segment.matchedFeeCnyTotal ?? "0.00",
    lockedCashbackRate,
    ledgerTxCount: segment.matchedCount,
    markLedgerSynced: true,
    note
  };
}

// Preserve the write order: update existing rows before creating a batch in each pool.
async function saveWrites(writes: SyncWrite[]) {
  const usdtCreates: SaveOfframpUSDTUsagePayload[] = [];
  for (const write of writes) {
    if (write.scope !== "usdt") continue;
    const payload = { ...commonFields(write), grossUsdc: write.segment.matchedForeignTotal };
    if (write.id) await saveOfframpUSDTUsage(payload, write.id);
    else usdtCreates.push(payload);
  }
  if (usdtCreates.length) await batchCreateOfframpUSDTUsages(usdtCreates);

  const hkdCreates: SaveOfframpHKDUsagePayload[] = [];
  for (const write of writes) {
    if (write.scope !== "hkd") continue;
    const payload: SaveOfframpHKDUsagePayload = {
      ...commonFields(write),
      entryMode: "auto",
      usageType: "card_spend",
      usedHkd: write.segment.matchedForeignTotal,
      fxReceivedCny: null,
      pinnedBatchCode: "",
      pinnedSplits: [],
      auditNote: write.auditNote ?? ""
    };
    if (write.id) await saveOfframpHKDUsage(payload, write.id);
    else hkdCreates.push(payload);
  }
  if (hkdCreates.length) await batchCreateOfframpHKDUsages(hkdCreates);

  const created = usdtCreates.length + hkdCreates.length;
  return { created, updated: writes.length - created };
}

export function saveMonthlySync(items: MonthlySyncPlanItem[]) {
  return saveWrites(items.filter(isSyncActionable).map((item) => ({
    id: item.action === "update" ? item.existingId : undefined,
    scope: item.channel.usageScope,
    segment: item.segment,
    channelCode: item.channel.code,
    lockedCashbackRate: item.existingLockedCashbackRate ?? null,
    note: item.note,
    auditNote: item.existingAuditNote
  })));
}

type SegmentInput = {
  segments: OfframpLedgerSyncSegment[];
  channelCode: string;
  cashbackRules: OfframpCashbackRule[];
  lockedCashbackRate: string;
  note: string;
  lastAutoNote: string;
} & (
  | { scope: "usdt"; existingUsages: ComputedUSDTUsage[] }
  | { scope: "hkd"; existingUsages: ComputedHKDUsage[]; auditNote: string }
);

export async function saveUsageSegments(input: SegmentInput): Promise<string> {
  const { scope, segments, channelCode, cashbackRules } = input;
  const note = input.note.trim();
  const prefix = note && note !== input.lastAutoNote ? `${note} · ` : "";
  const lockedCashbackRate = lockedRatePayload(input.lockedCashbackRate);
  const auditNote = input.scope === "hkd" ? input.auditNote.trim() : undefined;
  const usedUpdateIds = new Set<number>();
  const writes = segments.map((segment): SyncWrite => {
    const match = input.scope === "usdt"
      ? findMatchingUSDTUsage(input.existingUsages, cashbackRules, channelCode, segment.periodInput)
      : findMatchingHKDUsage(input.existingUsages, cashbackRules, {
          entryMode: "auto", usageType: "card_spend", channelCode, periodInput: segment.periodInput
        });
    const id = match && !usedUpdateIds.has(match.id) ? match.id : undefined;
    if (id) usedUpdateIds.add(id);
    return {
      id, scope, segment, channelCode,
      lockedCashbackRate,
      note: prefix + formatSyncSegmentNote(segment, true),
      auditNote
    };
  });
  const { created, updated } = await saveWrites(writes);
  const label = scope.toUpperCase();
  if (created && updated) return `已同步 ${segments.length} 段：新增 ${created} 条、刷新 ${updated} 条`;
  return updated
    ? `已刷新 ${updated} 条 ${label} 去向记录`
    : `已按分段保存 ${created} 条 ${label} 去向记录`;
}
