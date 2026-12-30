export type Direction = "expense" | "income";

export type TripStatus = "ongoing" | "settled";

export type TransactionSourceType = "normal" | "trip_settlement" | "recurring";

export type LedgerView = "monthly" | "yearly" | "trips";
export type NavSection = "ledger" | "transactions" | "offramp" | "settings";

export type OfframpTab = "overview" | "cost" | "batches" | "usages" | "rules";

export type SettingsTab = "general" | "categories" | "accounts" | "recurring" | "shortcuts" | "logs" | "export";

export type OperationSource = "web" | "shortcut" | "import" | "recurring";

export type OperationResourceType =
  | "transaction"
  | "recurring_rule"
  | "trip"
  | "trip_expense"
  | "category"
  | "account"
  | "settings"
  | "api_token"
  | "import"
  | "offramp";

export interface LedgerSettings {
  id: number;
  bookName: string;
  trackingStartDate: string | null;
  baseCurrency: string;
  defaultTripCategoryId: number | null;
  updatedAt: string;
}

export interface Category {
  id: number;
  direction: Direction;
  name: string;
  emoji: string;
  color: string;
  sortOrder: number;
  isActive: boolean;
  createdAt: string;
  pausedRecurringRules?: number;
}

export interface Account {
  id: number;
  name: string;
  defaultCurrency: string;
  feeEnabled: boolean;
  feeRate: string;
  feeThresholdCny: string;
  sortOrder: number;
  isActive: boolean;
  createdAt: string;
  pausedRecurringRules?: number;
}

export interface AuthVerifyResponse {
  authenticated: boolean;
  authRequired: boolean;
  version?: string;
  timezone?: string;
  databaseType?: string;
}

export interface BootstrapData {
  settings: LedgerSettings;
  categories: Category[];
  accounts: Account[];
}

export interface CurrencyTotal {
  currency: string;
  amount: string;
}

export interface CategoryAggregate {
  categoryId: number;
  name: string;
  emoji: string;
  color: string;
  isActive: boolean;
  sortOrder: number;
  amountCny: string;
  percentage: string;
  count: number;
}

export interface MonthAggregate {
  month: number;
  incomeCny: string;
  expenseCny: string;
  balanceCny: string;
  count: number;
}

export interface YearlyAnalytics {
  year: number;
  bookName: string;
  trackingStartDate: string | null;
  trackedDays: number;
  availableYears: number[];
  incomeCny: string;
  expenseCny: string;
  balanceCny: string;
  savingsRate: string | null;
  transactionCount: number;
  expenseCategories: CategoryAggregate[];
  incomeCategories: CategoryAggregate[];
  months: MonthAggregate[];
}

export interface DayAggregate {
  day: number;
  incomeCny: string;
  expenseCny: string;
  count: number;
}

export interface MonthlyAnalytics {
  days: DayAggregate[];
  year: number;
  month: number;
  incomeCny: string;
  expenseCny: string;
  balanceCny: string;
  savingsRate: string | null;
  transactionCount: number;
  expenseCategories: CategoryAggregate[];
  incomeCategories: CategoryAggregate[];
}

export interface Transaction {
  id: number;
  occurredAt: string;
  direction: Direction;
  categoryId: number;
  categoryName?: string;
  categoryEmoji?: string;
  categoryColor?: string;
  amountCny: string;
  feeCny?: string;
  accountId?: number | null;
  accountName?: string;
  sourceType: TransactionSourceType;
  recurringRuleId?: number;
  recurringMonth?: string;
  tripId?: number | null;
  tripName?: string;
  note: string;
  foreignAmount?: string | null;
  foreignCurrency?: string | null;
  idempotencyKey?: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface CurrencySummary {
  currency: string;
  income: string;
  expense: string;
  net: string;
  count: number;
}

export interface TransactionSummary {
  incomeCny: string;
  expenseCny: string;
  netCny: string;
  count: number;
  foreignSummaries: CurrencySummary[];
}

export interface TransactionListResult {
  items: Transaction[];
  total: number;
  page: number;
  pageSize: number;
  summary: TransactionSummary;
}

export interface TransactionFilterParams {
  year?: number;
  month?: number;
  startDate?: string;
  endDate?: string;
  direction?: Direction | "";
  categoryId?: number;
  accountId?: number;
  currency?: string;
  q?: string;
  sourceType?: TransactionSourceType | "";
  page?: number;
  pageSize?: number;
}

export interface NoteSuggestion {
  note: string;
  count: number;
}

export interface TransactionPayload {
  occurredAt: string;
  direction: Direction;
  categoryId: number;
  amountCny: string;
  feeCny?: string;
  accountId: number;
  note: string;
  foreignAmount?: string;
  foreignCurrency?: string;
  isTrip?: boolean;
}

export interface RecurringRulePayload extends Omit<TransactionPayload, "occurredAt" | "isTrip"> {
  dayOfMonth: number;
  timeOfDay: string;
  isActive: boolean;
}

export interface RecurringRule extends RecurringRulePayload {
  id: number;
  nextRunAt?: string;
  lastRunMonth?: string;
}

export interface CreateTripExpenseRecordResult {
  isTrip: true;
  trip: TripSummary;
  expense: TripExpense;
}

export type CreateTransactionResponse = Transaction | CreateTripExpenseRecordResult;

export interface TripSummary {
  id: number;
  name: string;
  status: TripStatus;
  note: string;
  splitReimbursementCny: string;
  splitNote: string;
  settlementAmountCny?: string | null;
  settlementTransactionId?: number | null;
  settledAt?: string | null;
  createdAt: string;
  firstExpenseAt?: string | null;
  lastExpenseAt?: string | null;
  expenseCount: number;
  totalCny: string;
  netCny: string;
  foreignTotals: CurrencyTotal[];
  needsResync: boolean;
}

export interface TripCategoryBreakdown {
  categoryId: number;
  categoryName: string;
  categoryEmoji: string;
  categoryColor: string;
  amountCny: string;
  percentage: string;
  count: number;
}

export interface TripAccountBreakdown {
  accountId: number;
  accountName: string;
  totalCny: string;
  count: number;
  foreignTotals: CurrencyTotal[];
}

export interface TripExpense {
  id: number;
  tripId: number;
  occurredAt: string;
  categoryId: number;
  categoryName?: string;
  categoryEmoji?: string;
  categoryColor?: string;
  amountCny: string;
  feeCny?: string;
  accountId: number;
  accountName?: string;
  note: string;
  foreignAmount?: string | null;
  foreignCurrency?: string | null;
  idempotencyKey?: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface TripDetail {
  trip: TripSummary;
  categoryBreakdown: TripCategoryBreakdown[];
  accountBreakdown: TripAccountBreakdown[];
  expenses: TripExpense[];
  settlementTransaction?: Transaction | null;
}

export type TripExpensePayload = Omit<TransactionPayload, "direction" | "isTrip">;

export interface SettleTripPayload {
  splitReimbursementCny?: string;
  splitNote?: string;
  occurredAt?: string;
  categoryId?: number;
  note?: string;
}

export interface APIToken {
  id: number;
  name: string;
  tokenPrefix: string;
  lastUsedAt?: string | null;
  isActive: boolean;
  createdAt: string;
}

export interface CreatedAPIToken {
  token: string;
  item: APIToken;
}

export interface OperationLog {
  id: number;
  occurredAt: string;
  source: OperationSource;
  action: string;
  resourceType: OperationResourceType | string;
  resourceId?: number | null;
  apiTokenId?: number | null;
  apiTokenName?: string;
  apiTokenPrefix?: string;
  summary: string;
  detail?: Record<string, unknown> | null;
  remoteAddr?: string;
}

export interface OperationLogFilterParams {
  source?: OperationSource | "";
  resourceType?: OperationResourceType | "";
  action?: string;
  startDate?: string;
  endDate?: string;
  q?: string;
  page?: number;
  pageSize?: number;
}

export interface OperationLogListResult {
  items: OperationLog[];
  total: number;
  page: number;
  pageSize: number;
}

export interface UpdateSettingsPayload {
  bookName: string;
  baseCurrency?: string;
  defaultTripCategoryId: number | null;
}

export interface CreateCategoryPayload {
  direction: Direction;
  name: string;
  emoji: string;
  color: string;
}

export interface UpdateCategoryPayload {
  name?: string;
  emoji?: string;
  color?: string;
  isActive?: boolean;
}

export interface CreateAccountPayload {
  name: string;
  defaultCurrency: string;
  feeEnabled?: boolean;
  feeRate?: string;
  feeThresholdCny?: string;
}

export interface UpdateAccountPayload {
  name?: string;
  defaultCurrency?: string;
  feeEnabled?: boolean;
  feeRate?: string;
  feeThresholdCny?: string;
  isActive?: boolean;
}

export interface TransactionDrilldown {
  date?: string;
  year?: number;
  month?: number;
  direction?: Direction;
  categoryId?: number;
  accountId?: number;
}

// --- Offramp / Cost Pool & FX Allocation Module ---

export type OfframpUsageScope = "hkd" | "usdt";
export type OfframpRouteType = "to_hkd" | "direct_cny" | "direct_card_cny";
export type OfframpRecordStatus = "completed" | "hkd_only" | "in_transit" | "void";
export type OfframpHKDEntryMode = "auto" | "pinned" | "pending_audit" | "excluded";
export type OfframpHKDUsageType = "card_spend" | "fx_to_cny" | "planned_fx";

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

export interface ComputedCostPeriod {
  id: number;
  periodCode: string;
  investedCny: string;
  purchasedUsdt: string;
  manualOutCost?: string | null;
  note: string;
  createdAt: string;
  updatedAt: string;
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
  directCheckStatus: string;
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

export interface ComputedBatch {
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
  closureStatus: string;
  hkdStageRate?: string | null;
  actualCombinedRate?: string | null;
  costDiffCny?: string | null;
  costDiffPct?: string | null;
  poolCheckStatus: string;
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

export interface ComputedHKDUsage {
  id: number;
  seqNo: number;
  usageCode: string;
  entryMode: OfframpHKDEntryMode;
  periodInput: string;
  usageType: OfframpHKDUsageType;
  channelCode: string;
  usedHkd?: string | null;
  spendCny?: string | null;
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
  settlementDate: string;
  monthKey: string;
  appliedCashbackRate?: string | null;
  isCashbackRateLocked: boolean;
  cashbackHkd?: string | null;
  netUsedHkd?: string | null;
  realizedCny?: string | null;
  allocatedCostCny?: string | null;
  costDiffCny?: string | null;
  costDiffPct?: string | null;
  effectiveRateHkdPerCny?: string | null;
  effectiveRateCnyPerHkd?: string | null;
  costRateHkdPerCny?: string | null;
  costRateCnyPerHkd?: string | null;
  splitCount: number;
  checkStatus: string;
  needsAttention: boolean;
  allocations: ComputedAllocation[];
}

export interface ComputedUSDTUsage {
  id: number;
  seqNo: number;
  usageCode: string;
  periodInput: string;
  channelCode: string;
  spendCny: string;
  grossUsdc: string;
  lockedCashbackRate?: string | null;
  ledgerTxCount?: number | null;
  ledgerSyncedAt?: string | null;
  note: string;
  createdAt: string;
  updatedAt: string;
  pricingPeriodCode: string;
  consumeDate: string;
  monthKey: string;
  appliedCashbackRate?: string | null;
  isCashbackRateLocked: boolean;
  cashbackUsdc?: string | null;
  netUsdc?: string | null;
  effectiveRateCny?: string | null;
  prevMonthUnitCost?: string | null;
  netCostCny?: string | null;
  costDiffCny?: string | null;
  costDiffPct?: string | null;
  checkStatus: string;
  needsAttention: boolean;
}

export interface ComputedReconciliation {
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
