package domain

import "time"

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
	SourceTripSettlement TransactionSourceType = "trip_settlement"
)

type LedgerSettings struct {
	ID                    int       `json:"id"`
	BookName              string    `json:"bookName"`
	TrackingStartDate     string    `json:"trackingStartDate"`
	BaseCurrency          string    `json:"baseCurrency"`
	DefaultTripCategoryID *int64    `json:"defaultTripCategoryId"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

type Category struct {
	ID        int64     `json:"id"`
	Direction Direction `json:"direction"`
	Name      string    `json:"name"`
	Emoji     string    `json:"emoji"`
	Color     string    `json:"color"`
	SortOrder int       `json:"sortOrder"`
	IsActive  bool      `json:"isActive"`
	CreatedAt time.Time `json:"createdAt"`
}

type Account struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	DefaultCurrency string    `json:"defaultCurrency"`
	SortOrder       int       `json:"sortOrder"`
	IsActive        bool      `json:"isActive"`
	CreatedAt       time.Time `json:"createdAt"`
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

type Transaction struct {
	ID              int64                 `json:"id"`
	OccurredAt      time.Time             `json:"occurredAt"`
	Direction       Direction             `json:"direction"`
	CategoryID      int64                 `json:"categoryId"`
	AmountCNY       string                `json:"amountCny"`
	AccountID       *int64                `json:"accountId,omitempty"`
	SourceType      TransactionSourceType `json:"sourceType"`
	TripID          *int64                `json:"tripId,omitempty"`
	Note            string                `json:"note"`
	ForeignAmount   *string               `json:"foreignAmount,omitempty"`
	ForeignCurrency *string               `json:"foreignCurrency,omitempty"`
	IdempotencyKey  *string               `json:"idempotencyKey,omitempty"`
	CreatedAt       time.Time             `json:"createdAt"`
	UpdatedAt       time.Time             `json:"updatedAt"`
}

type TripExpense struct {
	ID              int64     `json:"id"`
	TripID          int64     `json:"tripId"`
	OccurredAt      time.Time `json:"occurredAt"`
	CategoryID      int64     `json:"categoryId"`
	AmountCNY       string    `json:"amountCny"`
	AccountID       int64     `json:"accountId"`
	Note            string    `json:"note"`
	ForeignAmount   *string   `json:"foreignAmount,omitempty"`
	ForeignCurrency *string   `json:"foreignCurrency,omitempty"`
	IdempotencyKey  *string   `json:"idempotencyKey,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type APIToken struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"tokenPrefix"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty"`
	IsActive    bool       `json:"isActive"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type VersionInfo struct {
	Version      string `json:"version"`
	Timezone     string `json:"timezone"`
	DatabaseType string `json:"databaseType"`
}
