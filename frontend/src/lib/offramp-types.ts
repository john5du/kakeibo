export type OfframpUsageScope = "hkd" | "usdt";
export type OfframpRouteType = "to_hkd" | "direct_cny" | "direct_card_cny";
export type OfframpRecordStatus = "completed" | "hkd_only" | "in_transit" | "void";
export type OfframpHKDEntryMode = "auto" | "pinned" | "pending_audit" | "excluded";
export type OfframpHKDUsageType = "card_spend" | "fx_to_cny" | "planned_fx";

export type OfframpClosureStatusCode =
  | ""
  | "closed"
  | "partial"
  | "not_started"
  | "not_arrived"
  | "in_transit"
  | "over_allocated"
  | "void";

export type OfframpCheckStatusCode =
  | ""
  | "ok"
  | "pending_audit"
  | "excluded"
  | "planned_unexecuted"
  | "planned_has_arrival"
  | "in_transit"
  | "void"
  | "error";

export type OfframpAlertSeverity = "warning" | "error";

export interface OfframpSettings {
  id: number;
  monthlyFxLossAllowanceCny: string;
  updatedAt: string;
}

export interface OfframpChannel {
  id: number;
  code: string;
  name: string;
  usageScope: OfframpUsageScope;
  currency: string;
  syncCurrencies: string;
  accountId?: number | null;
  accountName?: string;
  sortOrder: number;
  isActive: boolean;
  createdAt: string;
}

export interface OfframpCashbackRule {
  id: number;
  channelCode: string;
  effectiveDate: string;
  rate: string;
  note: string;
  createdAt: string;
}

export interface OfframpCostPeriod {
  id: number;
  periodCode: string;
  investedCny: string;
  purchasedUsdt: string;
  manualOutCost?: string | null;
  note: string;
  createdAt: string;
  updatedAt: string;
}

export interface ComputedCostPeriod extends OfframpCostPeriod {
  monthBuyAvg?: string | null;
  cumInvestedCny: string;
  cumPurchasedUsdt: string;
  cumBuyAvg?: string | null;
  batchOutUsdt: string;
  batchOutCount: number;
  batchOutCostCny?: string | null;
  periodAutoAvg?: string | null;
  directOutUsdt: string;
  directOutCostCny: string;
  endingUsdt?: string | null;
  endingCostCny?: string | null;
  endingAvgCost?: string | null;
  isValidBuyMonth: boolean;
  directCheckStatusCode?: OfframpCheckStatusCode;
  directCheckStatus: string;
  checkStatusCode?: OfframpCheckStatusCode;
  checkStatus: string;
}

export interface ComputedAllocation {
  usageCode: string;
  usageId: number;
  settlementDate: string;
  currency: string;
  usageType: OfframpHKDUsageType | string;
  channelCode: string;
  batchCode: string;
  batchId: number;
  allocatedHkd: string;
  unitCostCny: string;
  allocatedCostCny: string;
  realizedCny: string;
  pnlCny: string;
  cashbackHkd: string;
  mode: "auto" | "pinned" | string;
  splitCount: number;
  legIndex: number;
  costDiffPct?: string | null;
}

export interface OfframpBatch {
  id: number;
  batchCode: string;
  withdrawalDate: string;
  routeSource: string;
  routeType: OfframpRouteType;
  recordStatus: OfframpRecordStatus;
  platform: string;
  startUsdt: string;
  costPeriodCode: string;
  krakenCurrency: string;
  krakenGrossAmount?: string | null;
  krakenTradeFee?: string | null;
  krakenWithdrawFee?: string | null;
  wiseDepositAmount?: string | null;
  wiseArrivalAmount?: string | null;
  wiseFee?: string | null;
  effectivePoolDate?: string | null;
  note: string;
  createdAt: string;
  updatedAt: string;
}

export interface ComputedBatch extends OfframpBatch {
  derivedKrakenCurrency: string;
  wiseOutCurrency: string;
  appliedUnitCost?: string | null;
  hkdArrivalAmount?: string | null;
  directCnyArrival?: string | null;
  batchTotalCostCny?: string | null;
  poolCurrency: string;
  resolvedPoolDate: string;
  poolUnitCost?: string | null;
  pinnedReservedHkd: string;
  fifoAvailableHkd: string;
  usedHkd?: string | null;
  spendUsedHkd?: string | null;
  fxUsedHkd?: string | null;
  spendRealizedCny?: string | null;
  fxRealizedCny?: string | null;
  realizedCny?: string | null;
  realizedCostCny?: string | null;
  remainingHkd?: string | null;
  remainingCostCny?: string | null;
  currentBalance?: string | null;
  currentCurrency: string;
  cashbackHkd?: string | null;
  closureStatusCode?: OfframpClosureStatusCode;
  closureStatus: string;
  hkdStageRate?: string | null;
  actualCombinedRate?: string | null;
  costDiffCny?: string | null;
  costDiffPct?: string | null;
  poolCheckStatusCode?: OfframpCheckStatusCode;
  poolCheckStatus: string;
  checkStatusCode?: OfframpCheckStatusCode;
  checkStatus: string;
  spendCrossBatchCount: number;
  fxCrossBatchCount: number;
  priorityScore: number;
  allocations: ComputedAllocation[];
}

export interface OfframpHKDPinnedSplit {
  id?: number;
  usageId?: number;
  batchCode: string;
  allocatedHkd: string;
  sortOrder?: number;
}

export interface OfframpHKDUsage {
  id: number;
  seqNo: number;
  entryMode: OfframpHKDEntryMode;
  periodInput: string;
  usageType: OfframpHKDUsageType;
  channelCode: string;
  usedHkd?: string | null;
  spendCny?: string | null;
  feeCny: string;
  fxReceivedCny?: string | null;
  lockedCashbackRate?: string | null;
  pinnedBatchCode: string;
  pinnedSplits: OfframpHKDPinnedSplit[];
  ledgerTxCount?: number | null;
  ledgerSyncedAt?: string | null;
  note: string;
  auditNote: string;
  createdAt: string;
  updatedAt: string;
}

export interface ComputedHKDUsage extends OfframpHKDUsage {
  usageCode: string;
  settlementDate: string;
  monthKey: string;
  appliedCashbackRate?: string | null;
  isCashbackRateLocked: boolean;
  cashbackHkd?: string | null;
  netUsedHkd?: string | null;
  realizedCny?: string | null;
  grossSpendCny?: string | null;
  allocatedCostCny?: string | null;
  costDiffCny?: string | null;
  costDiffPct?: string | null;
  exFeeCostDiffCny?: string | null;
  exFeeCostDiffPct?: string | null;
  effectiveRateHkdPerCny?: string | null;
  effectiveRateCnyPerHkd?: string | null;
  exFeeEffectiveRateCnyPerHkd?: string | null;
  costRateHkdPerCny?: string | null;
  costRateCnyPerHkd?: string | null;
  splitCount: number;
  checkStatusCode?: OfframpCheckStatusCode;
  checkStatus: string;
  needsAttention: boolean;
  allocations: ComputedAllocation[];
}

export interface OfframpUSDTUsage {
  id: number;
  seqNo: number;
  periodInput: string;
  channelCode: string;
  spendCny: string;
  feeCny: string;
  grossUsdc: string;
  lockedCashbackRate?: string | null;
  ledgerTxCount?: number | null;
  ledgerSyncedAt?: string | null;
  note: string;
  createdAt: string;
  updatedAt: string;
}

export interface ComputedUSDTUsage extends OfframpUSDTUsage {
  usageCode: string;
  pricingPeriodCode: string;
  consumeDate: string;
  monthKey: string;
  appliedCashbackRate?: string | null;
  isCashbackRateLocked: boolean;
  cashbackUsdc?: string | null;
  netUsdc?: string | null;
  grossSpendCny?: string | null;
  effectiveRateCny?: string | null;
  exFeeEffectiveRateCny?: string | null;
  prevMonthUnitCost?: string | null;
  netCostCny?: string | null;
  costDiffCny?: string | null;
  costDiffPct?: string | null;
  exFeeCostDiffCny?: string | null;
  exFeeCostDiffPct?: string | null;
  checkStatusCode?: OfframpCheckStatusCode;
  checkStatus: string;
  needsAttention: boolean;
}

export interface OfframpCashbackReconciliation {
  id: number;
  channelCode: string;
  reconcileDate: string;
  appTotalCashbackUsd: string;
  redeemedUsdc: string;
  unredeemedUsd: string;
  redeemedTokenQty?: string | null;
  note: string;
  createdAt: string;
  updatedAt: string;
}

export interface ComputedReconciliation extends OfframpCashbackReconciliation {
  diffUsd: string;
  diffFromBaselineUsd: string;
  avgRedeemPriceUsdc?: string | null;
}

export interface OfframpPoolRow {
  key: string;
  label: string;
  quantity: string;
  currency: string;
  costCny: string;
}

export interface OfframpRealizedRow {
  key: string;
  label: string;
  currency: string;
  netQuantity?: string | null;
  realizedCny: string;
  realizedCostCny: string;
  costDiffCny: string;
  costDiffPct?: string | null;
  feeCny: string;
  exFeeCostDiffCny?: string | null;
  exFeeCostDiffPct?: string | null;
  count: number;
}

export interface OfframpRouteStat {
  routeSource: string;
  count: number;
  totalUsdt: string;
  closedUsdt: string;
  realizedCny: string;
  closedRate?: string | null;
  costDiffCny: string;
  costDiffPct?: string | null;
  closedCount: number;
  openCount: number;
  spendCrossBatchCount: number;
  fxCrossBatchCount: number;
}

export interface OfframpAlert {
  source: "cost_period" | "batch" | "hkd_usage" | "usdt_usage" | "conservation" | string;
  code: string;
  statusCode?: OfframpCheckStatusCode;
  severity?: OfframpAlertSeverity;
  message: string;
  detail?: string;
}

export interface OfframpOverview {
  poolAvgCostCnyPerUsdt?: string | null;
  holdingUsdt: string;
  holdingCostCny: string;
  realizedCostDiffCny: string;
  realizedCostDiffPct?: string | null;
  monthlyAllowanceCny: string;
  validBuyMonths: number;
  totalAllowanceCny: string;
  remainingAllowanceCny: string;
  historicalBuyAvg?: string | null;
  totalInvestedCny: string;
  totalPurchasedUsdt: string;
  totalBatchOutUsdt: string;
  totalDirectOutUsdt: string;
  latestPeriodCode: string;
  totalCashbackHkd: string;
  totalCashbackUsdc: string;
  totalPaymentFeeCny: string;
  totalHkdPaymentFeeCny: string;
  totalUsdtPaymentFeeCny: string;
  exFeeRealizedCny: string;
  exFeeRealizedCostDiffCny: string;
  exFeeRealizedCostDiffPct?: string | null;
  realizedCny: string;
  totalRealizedCostCny: string;
  closedOfframpRate?: string | null;
  hkdPoolRemainingHkd: string;
  hkdPoolRemainingCost: string;
  inTransitUsdt: string;
  inTransitCostCny: string;
  conservationDiffCny: string;
  conservationBalanced: boolean;
  pendingAlertCount: number;
  openBatchCount: number;
  activeBatchCount: number;
  spendCrossBatchUsages: number;
  fxCrossBatchUsages: number;
  pools: OfframpPoolRow[];
  realizedBreakdown: OfframpRealizedRow[];
  routeStats: OfframpRouteStat[];
  alerts: OfframpAlert[];
}

export interface OfframpWorkspace {
  overview: OfframpOverview;
  settings: OfframpSettings;
  channels: OfframpChannel[];
  cashbackRules: OfframpCashbackRule[];
  costPeriods: ComputedCostPeriod[];
  batches: ComputedBatch[];
  hkdUsages: ComputedHKDUsage[];
  allocations: ComputedAllocation[];
  usdtUsages: ComputedUSDTUsage[];
  reconciliations: ComputedReconciliation[];
}

export interface OfframpLedgerSyncItem {
  source: "transaction" | "trip_expense";
  id: number;
  occurredAt: string;
  tripId?: number | null;
  tripName?: string;
  categoryName: string;
  categoryEmoji: string;
  amountCny: string;
  feeCny?: string;
  netCny?: string;
  foreignAmount?: string | null;
  foreignCurrency?: string | null;
  note: string;
}

export interface OfframpLedgerSyncSegment {
  periodInput: string;
  startDate: string;
  endDate: string;
  monthKey: string;
  cashbackRate?: string | null;
  rateEffectiveDate?: string;
  matchedCount: number;
  mainLedgerCount: number;
  tripExpenseCount: number;
  matchedCnyTotal: string;
  matchedFeeCnyTotal?: string;
  matchedForeignTotal: string;
  items: OfframpLedgerSyncItem[];
}

export interface OfframpLedgerSyncPreview {
  channelCode: string;
  accountId: number;
  accountName: string;
  startDate: string;
  endDate: string;
  includeTrips: boolean;
  expectedCurrencies: string[];
  matchedCount: number;
  mainLedgerCount: number;
  tripExpenseCount: number;
  matchedCnyTotal: string;
  matchedFeeCnyTotal?: string;
  matchedForeignTotal: string;
  unmatchedCount: number;
  unmatchedCnyTotal: string;
  items: OfframpLedgerSyncItem[];
  unmatchedItems: OfframpLedgerSyncItem[];
  segments: OfframpLedgerSyncSegment[];
  hasMultipleSegments: boolean;
  crossesMonth: boolean;
  crossesRateChange: boolean;
}

export interface SaveOfframpChannelPayload {
  code: string;
  name: string;
  usageScope: OfframpUsageScope;
  currency: string;
  syncCurrencies: string;
  accountId: number | null;
  sortOrder?: number;
  isActive?: boolean;
}

export interface SaveOfframpCashbackRulePayload {
  channelCode: string;
  effectiveDate: string;
  rate: string;
  note: string;
}

export interface SaveOfframpCostPeriodPayload {
  periodCode: string;
  investedCny: string;
  purchasedUsdt: string;
  manualOutCost?: string | null;
  note: string;
}

export interface SaveOfframpBatchPayload {
  batchCode: string;
  withdrawalDate: string;
  routeSource: string;
  routeType: OfframpRouteType;
  recordStatus: OfframpRecordStatus;
  platform: string;
  startUsdt: string;
  costPeriodCode: string;
  krakenCurrency?: string;
  krakenGrossAmount?: string | null;
  krakenTradeFee?: string | null;
  krakenWithdrawFee?: string | null;
  wiseDepositAmount?: string | null;
  wiseArrivalAmount?: string | null;
  wiseFee?: string | null;
  effectivePoolDate?: string | null;
  note: string;
}

export interface SaveOfframpHKDUsagePayload {
  seqNo?: number;
  entryMode: OfframpHKDEntryMode;
  periodInput: string;
  usageType: OfframpHKDUsageType;
  channelCode: string;
  usedHkd?: string | null;
  spendCny?: string | null;
  feeCny?: string | null;
  fxReceivedCny?: string | null;
  lockedCashbackRate?: string | null;
  pinnedBatchCode: string;
  pinnedSplits?: { batchCode: string; allocatedHkd: string }[];
  ledgerTxCount?: number | null;
  markLedgerSynced?: boolean;
  note: string;
  auditNote?: string;
}

export interface SaveOfframpUSDTUsagePayload {
  seqNo?: number;
  periodInput: string;
  channelCode: string;
  spendCny: string;
  feeCny?: string | null;
  grossUsdc: string;
  lockedCashbackRate?: string | null;
  ledgerTxCount?: number | null;
  markLedgerSynced?: boolean;
  note: string;
}

export interface SaveOfframpReconciliationPayload {
  channelCode: string;
  reconcileDate: string;
  appTotalCashbackUsd: string;
  redeemedUsdc: string;
  unredeemedUsd: string;
  redeemedTokenQty?: string | null;
  note: string;
}
