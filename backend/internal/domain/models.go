package domain

import (
	"context"
	"encoding/json"
	"time"
)

type Direction string

const (
	DirectionExpense Direction = "expense"
	DirectionIncome  Direction = "income"
)

type TripStatus string

const (
	TripStatusOngoing TripStatus = "ongoing"
	TripStatusSettled TripStatus = "settled"
)

type TransactionSourceType string

const (
	SourceNormal         TransactionSourceType = "normal"
	SourceRecurring      TransactionSourceType = "recurring"
	SourceTripSettlement TransactionSourceType = "trip_settlement"
)

type LedgerSettings struct {
	ID                    int       `json:"id"`
	BookName              string    `json:"bookName"`
	TrackingStartDate     *string   `json:"trackingStartDate"`
	BaseCurrency          string    `json:"baseCurrency"`
	DefaultTripCategoryID *int64    `json:"defaultTripCategoryId"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

// LedgerOverview adds derived navigation data to GET /settings, keeping
// the persisted settings and backup formats independent of the current year.
type LedgerOverview struct {
	LedgerSettings
	AvailableYears []int `json:"availableYears"`
}

type Category struct {
	ID                   int64     `json:"id"`
	Direction            Direction `json:"direction"`
	Name                 string    `json:"name"`
	Emoji                string    `json:"emoji"`
	Color                string    `json:"color"`
	SortOrder            int       `json:"sortOrder"`
	IsActive             bool      `json:"isActive"`
	CreatedAt            time.Time `json:"createdAt"`
	PausedRecurringRules int64     `json:"pausedRecurringRules,omitempty"` // Only returned when disabling this item.
}

type Account struct {
	ID                   int64     `json:"id"`
	Name                 string    `json:"name"`
	DefaultCurrency      string    `json:"defaultCurrency"`
	FeeEnabled           bool      `json:"feeEnabled"`
	FeeRate              string    `json:"feeRate"`
	FeeThresholdCNY      string    `json:"feeThresholdCny"`
	SortOrder            int       `json:"sortOrder"`
	IsActive             bool      `json:"isActive"`
	CreatedAt            time.Time `json:"createdAt"`
	PausedRecurringRules int64     `json:"pausedRecurringRules,omitempty"` // Only returned when disabling this item.
}

type CurrencyTotal struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"`
}

type Trip struct {
	ID                      int64      `json:"id"`
	Name                    string     `json:"name"`
	Status                  TripStatus `json:"status"`
	Note                    string     `json:"note"`
	SplitReimbursementCNY   string     `json:"splitReimbursementCny"`
	SplitNote               string     `json:"splitNote"`
	SettlementAmountCNY     *string    `json:"settlementAmountCny,omitempty"`
	SettlementTransactionID *int64     `json:"settlementTransactionId,omitempty"`
	SettledAt               *time.Time `json:"settledAt,omitempty"`
	CreatedAt               time.Time  `json:"createdAt"`
}

type TripSummary struct {
	Trip
	FirstExpenseAt *time.Time      `json:"firstExpenseAt,omitempty"`
	LastExpenseAt  *time.Time      `json:"lastExpenseAt,omitempty"`
	ExpenseCount   int             `json:"expenseCount"`
	TotalCNY       string          `json:"totalCny"`
	NetCNY         string          `json:"netCny"`
	ForeignTotals  []CurrencyTotal `json:"foreignTotals"`
	NeedsResync    bool            `json:"needsResync"`
}

type TripCategoryBreakdown struct {
	CategoryID    int64  `json:"categoryId"`
	CategoryName  string `json:"categoryName"`
	CategoryEmoji string `json:"categoryEmoji"`
	CategoryColor string `json:"categoryColor"`
	AmountCNY     string `json:"amountCny"`
	Percentage    string `json:"percentage"`
	Count         int    `json:"count"`
}

type TripAccountBreakdown struct {
	AccountID     int64           `json:"accountId"`
	AccountName   string          `json:"accountName"`
	TotalCNY      string          `json:"totalCny"`
	Count         int             `json:"count"`
	ForeignTotals []CurrencyTotal `json:"foreignTotals"`
}

type Transaction struct {
	ID              int64                 `json:"id"`
	OccurredAt      time.Time             `json:"occurredAt"`
	Direction       Direction             `json:"direction"`
	CategoryID      int64                 `json:"categoryId"`
	CategoryName    string                `json:"categoryName,omitempty"`
	CategoryEmoji   string                `json:"categoryEmoji,omitempty"`
	CategoryColor   string                `json:"categoryColor,omitempty"`
	AmountCNY       string                `json:"amountCny"`
	FeeCNY          string                `json:"feeCny"`
	AccountID       *int64                `json:"accountId,omitempty"`
	AccountName     string                `json:"accountName,omitempty"`
	SourceType      TransactionSourceType `json:"sourceType"`
	RecurringRuleID *int64                `json:"recurringRuleId,omitempty"`
	RecurringMonth  string                `json:"recurringMonth,omitempty"`
	TripID          *int64                `json:"tripId,omitempty"`
	TripName        string                `json:"tripName,omitempty"`
	Note            string                `json:"note"`
	ForeignAmount   *string               `json:"foreignAmount,omitempty"`
	ForeignCurrency *string               `json:"foreignCurrency,omitempty"`
	IdempotencyKey  *string               `json:"idempotencyKey,omitempty"`
	CreatedAt       time.Time             `json:"createdAt"`
	UpdatedAt       time.Time             `json:"updatedAt"`
}

type TransactionFilter struct {
	Year       int
	Month      int
	StartTime  *time.Time
	EndTime    *time.Time
	Direction  string
	CategoryID int64
	AccountID  int64
	Currency   string // "", "all", "foreign", or ISO code e.g. "USD"
	Query      string
	SourceType string
	Page       int
	PageSize   int
}

type CurrencySummary struct {
	Currency string `json:"currency"`
	Income   string `json:"income"`
	Expense  string `json:"expense"`
	Net      string `json:"net"`
	Count    int    `json:"count"`
}

type TransactionSummary struct {
	IncomeCNY        string            `json:"incomeCny"`
	ExpenseCNY       string            `json:"expenseCny"`
	NetCNY           string            `json:"netCny"`
	Count            int               `json:"count"`
	ForeignSummaries []CurrencySummary `json:"foreignSummaries"`
}

type TransactionListResult struct {
	Items    []Transaction      `json:"items"`
	Total    int                `json:"total"`
	Page     int                `json:"page"`
	PageSize int                `json:"pageSize"`
	Summary  TransactionSummary `json:"summary"`
}

type NoteSuggestion struct {
	Note  string `json:"note"`
	Count int    `json:"count"`
}

type TripExpense struct {
	ID              int64     `json:"id"`
	TripID          int64     `json:"tripId"`
	OccurredAt      time.Time `json:"occurredAt"`
	CategoryID      int64     `json:"categoryId"`
	CategoryName    string    `json:"categoryName,omitempty"`
	CategoryEmoji   string    `json:"categoryEmoji,omitempty"`
	CategoryColor   string    `json:"categoryColor,omitempty"`
	AmountCNY       string    `json:"amountCny"`
	FeeCNY          string    `json:"feeCny"`
	AccountID       int64     `json:"accountId"`
	AccountName     string    `json:"accountName,omitempty"`
	Note            string    `json:"note"`
	ForeignAmount   *string   `json:"foreignAmount,omitempty"`
	ForeignCurrency *string   `json:"foreignCurrency,omitempty"`
	IdempotencyKey  *string   `json:"idempotencyKey,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type TripDetail struct {
	Trip                  TripSummary             `json:"trip"`
	CategoryBreakdown     []TripCategoryBreakdown `json:"categoryBreakdown"`
	AccountBreakdown      []TripAccountBreakdown  `json:"accountBreakdown"`
	Expenses              []TripExpense           `json:"expenses"`
	SettlementTransaction *Transaction            `json:"settlementTransaction,omitempty"`
}

type CategoryAggregate struct {
	CategoryID int64  `json:"categoryId"`
	Name       string `json:"name"`
	Emoji      string `json:"emoji"`
	Color      string `json:"color"`
	IsActive   bool   `json:"isActive"`
	SortOrder  int    `json:"sortOrder"`
	AmountCNY  string `json:"amountCny"`
	Percentage string `json:"percentage"`
	Count      int    `json:"count"`
}

type AccountAggregate struct {
	AccountID        *int64 `json:"accountId"`
	Name             string `json:"name"`
	DefaultCurrency  string `json:"defaultCurrency"`
	IsActive         bool   `json:"isActive"`
	SortOrder        int    `json:"sortOrder"`
	AmountCNY        string `json:"amountCny"`
	Percentage       string `json:"percentage"`
	Count            int    `json:"count"`
	IsTripSettlement bool   `json:"isTripSettlement,omitempty"`
}

type MonthAggregate struct {
	Month      int    `json:"month"`
	IncomeCNY  string `json:"incomeCny"`
	ExpenseCNY string `json:"expenseCny"`
	BalanceCNY string `json:"balanceCny"`
	Count      int    `json:"count"`
}

type YearlyAnalytics struct {
	Year              int                 `json:"year"`
	BookName          string              `json:"bookName"`
	TrackingStartDate *string             `json:"trackingStartDate"`
	TrackedDays       int                 `json:"trackedDays"`
	AvailableYears    []int               `json:"availableYears"`
	IncomeCNY         string              `json:"incomeCny"`
	ExpenseCNY        string              `json:"expenseCny"`
	BalanceCNY        string              `json:"balanceCny"`
	SavingsRate       *string             `json:"savingsRate"`
	TransactionCount  int                 `json:"transactionCount"`
	ExpenseCategories []CategoryAggregate `json:"expenseCategories"`
	IncomeCategories  []CategoryAggregate `json:"incomeCategories"`
	ExpenseAccounts   []AccountAggregate  `json:"expenseAccounts"`
	Months            []MonthAggregate    `json:"months"`
}

type DayAggregate struct {
	Day        int    `json:"day"`
	IncomeCNY  string `json:"incomeCny"`
	ExpenseCNY string `json:"expenseCny"`
	Count      int    `json:"count"`
}

type MonthlyAnalytics struct {
	Days              []DayAggregate      `json:"days"`
	Year              int                 `json:"year"`
	Month             int                 `json:"month"`
	IncomeCNY         string              `json:"incomeCny"`
	ExpenseCNY        string              `json:"expenseCny"`
	BalanceCNY        string              `json:"balanceCny"`
	SavingsRate       *string             `json:"savingsRate"`
	TransactionCount  int                 `json:"transactionCount"`
	ExpenseCategories []CategoryAggregate `json:"expenseCategories"`
	IncomeCategories  []CategoryAggregate `json:"incomeCategories"`
	ExpenseAccounts   []AccountAggregate  `json:"expenseAccounts"`
}

type APIToken struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"tokenPrefix"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty"`
	IsActive    bool       `json:"isActive"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type CreatedAPIToken struct {
	Token string   `json:"token"`
	Item  APIToken `json:"item"`
}

type VerifiedAPIToken struct {
	ID          int64
	Name        string
	TokenPrefix string
}

type OperationSource string

const (
	OperationSourceWeb       OperationSource = "web"
	OperationSourceRecurring OperationSource = "recurring"
	OperationSourceShortcut  OperationSource = "shortcut"
	OperationSourceImport    OperationSource = "import"
)

type OperationActor struct {
	Source         OperationSource
	APITokenID     *int64
	APITokenName   string
	APITokenPrefix string
	RemoteAddr     string
}

func (a OperationActor) CallerID() int64 {
	if a.APITokenID != nil && *a.APITokenID > 0 {
		return *a.APITokenID
	}
	return 0
}

type operationActorContextKey struct{}

func WithOperationActor(ctx context.Context, actor OperationActor) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, operationActorContextKey{}, actor)
}

func OperationActorFromContext(ctx context.Context) (OperationActor, bool) {
	if ctx == nil {
		return OperationActor{}, false
	}
	actor, ok := ctx.Value(operationActorContextKey{}).(OperationActor)
	return actor, ok
}

type OperationLog struct {
	ID             int64           `json:"id"`
	OccurredAt     time.Time       `json:"occurredAt"`
	Source         OperationSource `json:"source"`
	Action         string          `json:"action"`
	ResourceType   string          `json:"resourceType"`
	ResourceID     *int64          `json:"resourceId,omitempty"`
	APITokenID     *int64          `json:"apiTokenId,omitempty"`
	APITokenName   string          `json:"apiTokenName,omitempty"`
	APITokenPrefix string          `json:"apiTokenPrefix,omitempty"`
	Summary        string          `json:"summary"`
	Detail         json.RawMessage `json:"detail,omitempty"`
	RemoteAddr     string          `json:"remoteAddr,omitempty"`
}

type OperationLogFilter struct {
	Source       string
	ResourceType string
	Action       string
	StartTime    *time.Time
	EndTime      *time.Time
	Query        string
	Page         int
	PageSize     int
}

type OperationLogListResult struct {
	Items    []OperationLog `json:"items"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
}

type VersionInfo struct {
	Version      string `json:"version"`
	Timezone     string `json:"timezone"`
	DatabaseType string `json:"databaseType"`
	Environment  string `json:"environment"`
}

// Import/Export models

type ImportSettingsInput struct {
	BookName                string `json:"bookName,omitempty"`
	DefaultTripCategoryName string `json:"defaultTripCategoryName,omitempty"`
}

type ImportCategoryInput struct {
	Direction string `json:"direction"`
	Name      string `json:"name"`
	Emoji     string `json:"emoji,omitempty"`
	Color     string `json:"color,omitempty"`
	SortOrder int    `json:"sortOrder,omitempty"`
}

type ImportAccountInput struct {
	Name            string          `json:"name"`
	DefaultCurrency string          `json:"defaultCurrency,omitempty"`
	FeeEnabled      bool            `json:"feeEnabled,omitempty"`
	FeeRate         FlexibleDecimal `json:"feeRate,omitempty"`
	FeeThresholdCNY FlexibleDecimal `json:"feeThresholdCny,omitempty"`
	SortOrder       int             `json:"sortOrder,omitempty"`
}

type ImportTransactionInput struct {
	OccurredAt      string          `json:"occurredAt"`
	Direction       string          `json:"direction"`
	Category        string          `json:"category"`
	AmountCNY       FlexibleDecimal `json:"amountCny"`
	FeeCNY          FlexibleDecimal `json:"feeCny,omitempty"`
	Account         string          `json:"account"`
	Note            string          `json:"note,omitempty"`
	ForeignAmount   FlexibleDecimal `json:"foreignAmount,omitempty"`
	ForeignCurrency string          `json:"foreignCurrency,omitempty"`
	IdempotencyKey  string          `json:"idempotencyKey"`
}

type ImportTripExpenseInput struct {
	OccurredAt      string          `json:"occurredAt"`
	Category        string          `json:"category"`
	AmountCNY       FlexibleDecimal `json:"amountCny"`
	FeeCNY          FlexibleDecimal `json:"feeCny,omitempty"`
	Account         string          `json:"account"`
	Note            string          `json:"note,omitempty"`
	ForeignAmount   FlexibleDecimal `json:"foreignAmount,omitempty"`
	ForeignCurrency string          `json:"foreignCurrency,omitempty"`
	IdempotencyKey  string          `json:"idempotencyKey"`
}

type ImportTripSettlementInput struct {
	OccurredAt            string          `json:"occurredAt"`
	Category              string          `json:"category,omitempty"`
	Note                  string          `json:"note,omitempty"`
	SplitReimbursementCNY FlexibleDecimal `json:"splitReimbursementCny,omitempty"`
	SplitNote             string          `json:"splitNote,omitempty"`
	SettlementAmountCNY   FlexibleDecimal `json:"settlementAmountCny,omitempty"`
}

type ImportTripInput struct {
	Name       string                     `json:"name"`
	Status     string                     `json:"status,omitempty"` // ongoing | settled
	Note       string                     `json:"note,omitempty"`
	Expenses   []ImportTripExpenseInput   `json:"expenses"`
	Settlement *ImportTripSettlementInput `json:"settlement,omitempty"`
}

type ImportBundleRequest struct {
	Settings     *ImportSettingsInput     `json:"settings,omitempty"`
	Categories   []ImportCategoryInput    `json:"categories,omitempty"`
	Accounts     []ImportAccountInput     `json:"accounts,omitempty"`
	Transactions []ImportTransactionInput `json:"transactions,omitempty"`
	Trips        []ImportTripInput        `json:"trips,omitempty"`
}

type MonthlyReconcileRow struct {
	Year       int    `json:"year"`
	Month      int    `json:"month"`
	IncomeCNY  string `json:"incomeCny"`
	ExpenseCNY string `json:"expenseCny"`
	BalanceCNY string `json:"balanceCny"`
	Count      int    `json:"count"`
}

type TripReconcileRow struct {
	TripID                int64   `json:"tripId"`
	Name                  string  `json:"name"`
	Status                string  `json:"status"`
	ExpenseCount          int     `json:"expenseCount"`
	TotalCNY              string  `json:"totalCny"`
	SplitReimbursementCNY string  `json:"splitReimbursementCny"`
	SettlementAmountCNY   *string `json:"settlementAmountCny,omitempty"`
}

type ImportBundleResult struct {
	CategoriesCreated    int                   `json:"categoriesCreated"`
	AccountsCreated      int                   `json:"accountsCreated"`
	TransactionsInserted int                   `json:"transactionsInserted"`
	TransactionsSkipped  int                   `json:"transactionsSkipped"`
	TripsCreated         int                   `json:"tripsCreated"`
	TripExpensesInserted int                   `json:"tripExpensesInserted"`
	TripExpensesSkipped  int                   `json:"tripExpensesSkipped"`
	TripsSettled         int                   `json:"tripsSettled"`
	MonthlyReconcile     []MonthlyReconcileRow `json:"monthlyReconcile"`
	TripReconcile        []TripReconcileRow    `json:"tripReconcile"`
}

type FullBackupExport struct {
	ExportedAt     time.Time       `json:"exportedAt"`
	Version        string          `json:"version"`
	Timezone       string          `json:"timezone"`
	Settings       LedgerSettings  `json:"settings"`
	Categories     []Category      `json:"categories"`
	Accounts       []Account       `json:"accounts"`
	Trips          []Trip          `json:"trips"`
	TripExpenses   []TripExpense   `json:"tripExpenses"`
	Transactions   []Transaction   `json:"transactions"`
	RecurringRules []RecurringRule `json:"recurringRules"`
	Offramp        OfframpRawData  `json:"offramp"`
}
