export type Direction = "expense" | "income";

export type TripStatus = "ongoing" | "settled";

export type TransactionSourceType = "normal" | "trip_settlement" | "recurring";

export type LedgerView = "monthly" | "yearly" | "trips";
export type NavSection = "ledger" | "transactions" | "offramp" | "settings";

export type OfframpTab = "overview" | "cost" | "batches" | "usages" | "reconciliations";

export type SettingsTab = "general" | "categories" | "accounts" | "recurring" | "offramp" | "shortcuts" | "logs" | "export";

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
  environment?: "development" | "production" | string;
}

export interface BootstrapData {
  settings: LedgerSettings & { availableYears: number[] };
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

export interface AccountAggregate {
  accountId: number | null;
  name: string;
  defaultCurrency: string;
  isActive: boolean;
  sortOrder: number;
  amountCny: string;
  percentage: string;
  count: number;
  isTripSettlement?: boolean;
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
  expenseAccounts: AccountAggregate[];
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
  expenseAccounts: AccountAggregate[];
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
  sourceType?: TransactionSourceType;
}

export * from "./offramp-types";
