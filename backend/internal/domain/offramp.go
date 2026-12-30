package domain

import (
	"fmt"
	"strings"
	"time"
)

type OfframpUsageScope string

const (
	OfframpScopeHKD  OfframpUsageScope = "hkd"
	OfframpScopeUSDT OfframpUsageScope = "usdt"
)

type OfframpRouteType string

const (
	OfframpRouteToHKD         OfframpRouteType = "to_hkd"
	OfframpRouteDirectCNY     OfframpRouteType = "direct_cny"
	OfframpRouteDirectCardCNY OfframpRouteType = "direct_card_cny"
)

type OfframpRecordStatus string

const (
	OfframpStatusCompleted OfframpRecordStatus = "completed"
	OfframpStatusHKDOnly   OfframpRecordStatus = "hkd_only"
	OfframpStatusInTransit OfframpRecordStatus = "in_transit"
	OfframpStatusVoid      OfframpRecordStatus = "void"
)

type OfframpHKDEntryMode string

const (
	OfframpEntryAuto         OfframpHKDEntryMode = "auto"
	OfframpEntryPinned       OfframpHKDEntryMode = "pinned"
	OfframpEntryPendingAudit OfframpHKDEntryMode = "pending_audit"
	OfframpEntryExcluded     OfframpHKDEntryMode = "excluded"
)

type OfframpHKDUsageType string

const (
	OfframpHKDCardSpend OfframpHKDUsageType = "card_spend"
	OfframpHKDFXToCNY   OfframpHKDUsageType = "fx_to_cny"
	OfframpHKDPlannedFX OfframpHKDUsageType = "planned_fx"
)

type OfframpClosureStatusCode string

const (
	OfframpClosureNone          OfframpClosureStatusCode = ""
	OfframpClosureClosed        OfframpClosureStatusCode = "closed"
	OfframpClosurePartial       OfframpClosureStatusCode = "partial"
	OfframpClosureNotStarted    OfframpClosureStatusCode = "not_started"
	OfframpClosureNotArrived    OfframpClosureStatusCode = "not_arrived"
	OfframpClosureInTransit     OfframpClosureStatusCode = "in_transit"
	OfframpClosureOverAllocated OfframpClosureStatusCode = "over_allocated"
	OfframpClosureVoid          OfframpClosureStatusCode = "void"
)

type OfframpCheckStatusCode string

const (
	OfframpCheckNone              OfframpCheckStatusCode = ""
	OfframpCheckOK                OfframpCheckStatusCode = "ok"
	OfframpCheckPendingAudit      OfframpCheckStatusCode = "pending_audit"
	OfframpCheckExcluded          OfframpCheckStatusCode = "excluded"
	OfframpCheckPlannedUnexecuted OfframpCheckStatusCode = "planned_unexecuted"
	OfframpCheckPlannedHasArrival OfframpCheckStatusCode = "planned_has_arrival"
	OfframpCheckInTransit         OfframpCheckStatusCode = "in_transit"
	OfframpCheckVoid              OfframpCheckStatusCode = "void"
	OfframpCheckError             OfframpCheckStatusCode = "error"
)

type OfframpAlertSeverity string

const (
	OfframpAlertWarning OfframpAlertSeverity = "warning"
	OfframpAlertError   OfframpAlertSeverity = "error"
)

const (
	OfframpDefaultUSDTChannel = "ether.fi"
	OfframpRouteEUR           = "EUR路"
	OfframpRouteGBP           = "GBP路"
	OfframpRouteOther         = "其他"
)

// --- Stored Entities ---

type OfframpSettings struct {
	ID                        int       `json:"id"`
	MonthlyFXLossAllowanceCNY string    `json:"monthlyFxLossAllowanceCny"`
	UpdatedAt                 time.Time `json:"updatedAt"`
}

type OfframpChannel struct {
	ID             int64             `json:"id"`
	Code           string            `json:"code"`
	Name           string            `json:"name"`
	UsageScope     OfframpUsageScope `json:"usageScope"`
	Currency       string            `json:"currency"`
	SyncCurrencies string            `json:"syncCurrencies"`
	AccountID      *int64            `json:"accountId,omitempty"`
	AccountName    string            `json:"accountName,omitempty"`
	SortOrder      int               `json:"sortOrder"`
	IsActive       bool              `json:"isActive"`
	CreatedAt      time.Time         `json:"createdAt"`
}

type OfframpCashbackRule struct {
	ID            int64     `json:"id"`
	ChannelCode   string    `json:"channelCode"`
	EffectiveDate string    `json:"effectiveDate"` // YYYY-MM-DD
	Rate          string    `json:"rate"`          // e.g. "0.015000"
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"createdAt"`
}

type OfframpCostPeriod struct {
	ID            int64     `json:"id"`
	PeriodCode    string    `json:"periodCode"` // COST-YYYYMM
	InvestedCNY   string    `json:"investedCny"`
	PurchasedUSDT string    `json:"purchasedUsdt"`
	ManualOutCost *string   `json:"manualOutCost,omitempty"`
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type OfframpBatch struct {
	ID                int64               `json:"id"`
	BatchCode         string              `json:"batchCode"`
	WithdrawalDate    string              `json:"withdrawalDate"` // YYYY-MM-DD
	RouteSource       string              `json:"routeSource"`
	RouteType         OfframpRouteType    `json:"routeType"`
	RecordStatus      OfframpRecordStatus `json:"recordStatus"`
	Platform          string              `json:"platform"`
	StartUSDT         string              `json:"startUsdt"`
	CostPeriodCode    string              `json:"costPeriodCode"`
	KrakenCurrency    string              `json:"krakenCurrency"`
	KrakenGrossAmount *string             `json:"krakenGrossAmount,omitempty"`
	KrakenTradeFee    *string             `json:"krakenTradeFee,omitempty"`
	KrakenWithdrawFee *string             `json:"krakenWithdrawFee,omitempty"`
	WiseDepositAmount *string             `json:"wiseDepositAmount,omitempty"`
	WiseArrivalAmount *string             `json:"wiseArrivalAmount,omitempty"`
	WiseFee           *string             `json:"wiseFee,omitempty"`
	EffectivePoolDate *string             `json:"effectivePoolDate,omitempty"` // YYYY-MM-DD
	Note              string              `json:"note"`
	CreatedAt         time.Time           `json:"createdAt"`
	UpdatedAt         time.Time           `json:"updatedAt"`
}

type OfframpHKDPinnedSplit struct {
	ID           int64  `json:"id,omitempty"`
	UsageID      int64  `json:"usageId,omitempty"`
	BatchCode    string `json:"batchCode"`
	AllocatedHKD string `json:"allocatedHkd"`
	SortOrder    int    `json:"sortOrder"`
}

type OfframpHKDUsage struct {
	ID                 int64                   `json:"id"`
	SeqNo              int                     `json:"seqNo"`
	EntryMode          OfframpHKDEntryMode     `json:"entryMode"`
	PeriodInput        string                  `json:"periodInput"` // YYYY-MM or YYYY-MM-DD or ""
	UsageType          OfframpHKDUsageType     `json:"usageType"`
	ChannelCode        string                  `json:"channelCode"`
	UsedHKD            *string                 `json:"usedHkd,omitempty"`
	SpendCNY           *string                 `json:"spendCny,omitempty"`
	FeeCNY             string                  `json:"feeCny"`
	FXReceivedCNY      *string                 `json:"fxReceivedCny,omitempty"`
	LockedCashbackRate *string                 `json:"lockedCashbackRate,omitempty"`
	PinnedBatchCode    string                  `json:"pinnedBatchCode"`
	PinnedSplits       []OfframpHKDPinnedSplit `json:"pinnedSplits"`
	LedgerTxCount      *int                    `json:"ledgerTxCount,omitempty"`
	LedgerSyncedAt     *time.Time              `json:"ledgerSyncedAt,omitempty"`
	ImportSource       string                  `json:"importSource,omitempty"`
	ImportKey          *string                 `json:"importKey,omitempty"`
	Note               string                  `json:"note"`
	AuditNote          string                  `json:"auditNote"`
	CreatedAt          time.Time               `json:"createdAt"`
	UpdatedAt          time.Time               `json:"updatedAt"`
}

type OfframpUSDTUsage struct {
	ID                 int64      `json:"id"`
	SeqNo              int        `json:"seqNo"`
	PeriodInput        string     `json:"periodInput"` // YYYY-MM or YYYY-MM-DD
	ChannelCode        string     `json:"channelCode"`
	SpendCNY           string     `json:"spendCny"`
	FeeCNY             string     `json:"feeCny"`
	GrossUSDC          string     `json:"grossUsdc"`
	LockedCashbackRate *string    `json:"lockedCashbackRate,omitempty"`
	LedgerTxCount      *int       `json:"ledgerTxCount,omitempty"`
	LedgerSyncedAt     *time.Time `json:"ledgerSyncedAt,omitempty"`
	ImportSource       string     `json:"importSource,omitempty"`
	ImportKey          *string    `json:"importKey,omitempty"`
	Note               string     `json:"note"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
}

type OfframpCashbackReconciliation struct {
	ID                  int64     `json:"id"`
	ChannelCode         string    `json:"channelCode"`
	ReconcileDate       string    `json:"reconcileDate"` // YYYY-MM-DD
	AppTotalCashbackUSD string    `json:"appTotalCashbackUsd"`
	RedeemedUSDC        string    `json:"redeemedUsdc"`
	UnredeemedUSD       string    `json:"unredeemedUsd"`
	RedeemedTokenQty    *string   `json:"redeemedTokenQty,omitempty"`
	ImportSource        string    `json:"importSource,omitempty"`
	ImportKey           *string   `json:"importKey,omitempty"`
	Note                string    `json:"note"`
	CreatedAt           time.Time `json:"createdAt"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

// --- Computed Engine Outputs ---

type OfframpRawData struct {
	Settings        OfframpSettings                 `json:"settings"`
	Channels        []OfframpChannel                `json:"channels"`
	CashbackRules   []OfframpCashbackRule           `json:"cashbackRules"`
	CostPeriods     []OfframpCostPeriod             `json:"costPeriods"`
	Batches         []OfframpBatch                  `json:"batches"`
	HKDUsages       []OfframpHKDUsage               `json:"hkdUsages"`
	USDTUsages      []OfframpUSDTUsage              `json:"usdtUsages"`
	Reconciliations []OfframpCashbackReconciliation `json:"reconciliations"`
}

type ComputedCostPeriod struct {
	OfframpCostPeriod
	MonthBuyAvg       *string `json:"monthBuyAvg,omitempty"`
	CumInvestedCNY    string  `json:"cumInvestedCny"`
	CumPurchasedUSDT  string  `json:"cumPurchasedUsdt"`
	CumBuyAvg         *string `json:"cumBuyAvg,omitempty"`
	BatchOutUSDT      string  `json:"batchOutUsdt"`
	BatchOutCount     int     `json:"batchOutCount"`
	BatchOutCostCNY   *string `json:"batchOutCostCny,omitempty"`
	PeriodAutoAvg     *string `json:"periodAutoAvg,omitempty"`
	DirectOutUSDT     string  `json:"directOutUsdt"`
	DirectOutCostCNY  string  `json:"directOutCostCny"`
	EndingUSDT        *string `json:"endingUsdt,omitempty"`
	EndingCostCNY     *string `json:"endingCostCny,omitempty"`
	EndingAvgCost     *string `json:"endingAvgCost,omitempty"`
	IsValidBuyMonth       bool                   `json:"isValidBuyMonth"`
	DirectCheckStatusCode OfframpCheckStatusCode `json:"directCheckStatusCode"`
	DirectCheckStatus     string                 `json:"directCheckStatus"`
	CheckStatusCode       OfframpCheckStatusCode `json:"checkStatusCode"`
	CheckStatus           string                 `json:"checkStatus"`
}

type ComputedAllocation struct {
	UsageCode        string  `json:"usageCode"` // HK-0001
	UsageID          int64   `json:"usageId"`
	SettlementDate   string  `json:"settlementDate"` // YYYY-MM-DD
	Currency         string  `json:"currency"`       // HKD
	UsageType        string  `json:"usageType"`      // card_spend / fx_to_cny
	ChannelCode      string  `json:"channelCode"`
	BatchCode        string  `json:"batchCode"`
	BatchID          int64   `json:"batchId"`
	AllocatedHKD     string  `json:"allocatedHkd"`
	UnitCostCNY      string  `json:"unitCostCny"`
	AllocatedCostCNY string  `json:"allocatedCostCny"`
	RealizedCNY      string  `json:"realizedCny"`
	PnLCNY           string  `json:"pnlCny"`
	CashbackHKD      string  `json:"cashbackHkd"`
	Mode             string  `json:"mode"` // auto / pinned
	SplitCount       int     `json:"splitCount"`
	LegIndex         int     `json:"legIndex"`
	CostDiffPct      *string `json:"costDiffPct,omitempty"`
}

type ComputedBatch struct {
	OfframpBatch
	DerivedKrakenCurrency string               `json:"derivedKrakenCurrency"`
	WiseOutCurrency       string               `json:"wiseOutCurrency"`
	AppliedUnitCost       *string              `json:"appliedUnitCost,omitempty"`
	HKDArrivalAmount      *string              `json:"hkdArrivalAmount,omitempty"`
	DirectCNYArrival      *string              `json:"directCnyArrival,omitempty"`
	BatchTotalCostCNY     *string              `json:"batchTotalCostCny,omitempty"`
	PoolCurrency          string               `json:"poolCurrency"`
	ResolvedPoolDate      string               `json:"resolvedPoolDate"`
	PoolUnitCost          *string              `json:"poolUnitCost,omitempty"`
	PinnedReservedHKD     string               `json:"pinnedReservedHkd"`
	FIFOAvailableHKD      string               `json:"fifoAvailableHkd"`
	UsedHKD               *string              `json:"usedHkd,omitempty"`
	SpendUsedHKD          *string              `json:"spendUsedHkd,omitempty"`
	FXUsedHKD             *string              `json:"fxUsedHkd,omitempty"`
	SpendRealizedCNY      *string              `json:"spendRealizedCny,omitempty"`
	FXRealizedCNY         *string              `json:"fxRealizedCny,omitempty"`
	RealizedCNY           *string              `json:"realizedCny,omitempty"`
	RealizedCostCNY       *string              `json:"realizedCostCny,omitempty"`
	RemainingHKD          *string              `json:"remainingHkd,omitempty"`
	RemainingCostCNY      *string              `json:"remainingCostCny,omitempty"`
	CurrentBalance        *string              `json:"currentBalance,omitempty"`
	CurrentCurrency       string               `json:"currentCurrency"`
	CashbackHKD           *string                  `json:"cashbackHkd,omitempty"`
	ClosureStatusCode     OfframpClosureStatusCode `json:"closureStatusCode"`
	ClosureStatus         string                   `json:"closureStatus"`
	HKDStageRate          *string                  `json:"hkdStageRate,omitempty"`
	ActualCombinedRate    *string                  `json:"actualCombinedRate,omitempty"`
	CostDiffCNY           *string                  `json:"costDiffCny,omitempty"`
	CostDiffPct           *string                  `json:"costDiffPct,omitempty"`
	PoolCheckStatusCode   OfframpCheckStatusCode   `json:"poolCheckStatusCode"`
	PoolCheckStatus       string                   `json:"poolCheckStatus"`
	CheckStatusCode       OfframpCheckStatusCode   `json:"checkStatusCode"`
	CheckStatus           string                   `json:"checkStatus"`
	SpendCrossBatchCount  int                  `json:"spendCrossBatchCount"`
	FXCrossBatchCount     int                  `json:"fxCrossBatchCount"`
	PriorityScore         int                  `json:"priorityScore"`
	Allocations           []ComputedAllocation `json:"allocations"`
}

type ComputedHKDUsage struct {
	OfframpHKDUsage
	UsageCode                   string                 `json:"usageCode"` // HK-0001
	SettlementDate              string                 `json:"settlementDate"`
	MonthKey                    string                 `json:"monthKey"` // YYYY-MM
	AppliedCashbackRate         *string                `json:"appliedCashbackRate,omitempty"`
	IsCashbackRateLocked        bool                   `json:"isCashbackRateLocked"`
	CashbackHKD                 *string                `json:"cashbackHkd,omitempty"`
	NetUsedHKD                  *string                `json:"netUsedHkd,omitempty"`
	RealizedCNY                 *string                `json:"realizedCny,omitempty"`
	GrossSpendCNY               *string                `json:"grossSpendCny,omitempty"`
	AllocatedCostCNY            *string                `json:"allocatedCostCny,omitempty"`
	CostDiffCNY                 *string                `json:"costDiffCny,omitempty"`
	CostDiffPct                 *string                `json:"costDiffPct,omitempty"` // Unified: negative = loss
	ExFeeCostDiffCNY            *string                `json:"exFeeCostDiffCny,omitempty"`
	ExFeeCostDiffPct            *string                `json:"exFeeCostDiffPct,omitempty"`
	EffectiveRateHKDPerCNY      *string                `json:"effectiveRateHkdPerCny,omitempty"`
	EffectiveRateCNYPerHKD      *string                `json:"effectiveRateCnyPerHkd,omitempty"`
	ExFeeEffectiveRateCNYPerHKD *string                `json:"exFeeEffectiveRateCnyPerHkd,omitempty"`
	CostRateHKDPerCNY           *string                `json:"costRateHkdPerCny,omitempty"`
	CostRateCNYPerHKD           *string                `json:"costRateCnyPerHkd,omitempty"`
	SplitCount                  int                    `json:"splitCount"`
	CheckStatusCode             OfframpCheckStatusCode `json:"checkStatusCode"`
	CheckStatus                 string                 `json:"checkStatus"`
	NeedsAttention              bool                   `json:"needsAttention"`
	Allocations                 []ComputedAllocation   `json:"allocations"`
}

type ComputedUSDTUsage struct {
	OfframpUSDTUsage
	UsageCode            string                 `json:"usageCode"`         // US-0001
	PricingPeriodCode    string                 `json:"pricingPeriodCode"` // COST-YYYYMM (prev month)
	ConsumeDate          string                 `json:"consumeDate"`       // YYYY-MM-DD
	MonthKey             string                 `json:"monthKey"`          // YYYY-MM
	AppliedCashbackRate  *string                `json:"appliedCashbackRate,omitempty"`
	IsCashbackRateLocked bool                   `json:"isCashbackRateLocked"`
	CashbackUSDC         *string                `json:"cashbackUsdc,omitempty"`
	NetUSDC              *string                `json:"netUsdc,omitempty"`
	GrossSpendCNY        *string                `json:"grossSpendCny,omitempty"`
	EffectiveRateCNY     *string                `json:"effectiveRateCny,omitempty"`
	ExFeeEffectiveRateCNY *string               `json:"exFeeEffectiveRateCny,omitempty"`
	PrevMonthUnitCost    *string                `json:"prevMonthUnitCost,omitempty"`
	NetCostCNY           *string                `json:"netCostCny,omitempty"`
	CostDiffCNY          *string                `json:"costDiffCny,omitempty"`
	CostDiffPct          *string                `json:"costDiffPct,omitempty"` // Unified: negative = loss
	ExFeeCostDiffCNY     *string                `json:"exFeeCostDiffCny,omitempty"`
	ExFeeCostDiffPct     *string                `json:"exFeeCostDiffPct,omitempty"`
	CheckStatusCode      OfframpCheckStatusCode `json:"checkStatusCode"`
	CheckStatus          string                 `json:"checkStatus"`
	NeedsAttention       bool                   `json:"needsAttention"`
}

type ComputedReconciliation struct {
	OfframpCashbackReconciliation
	DiffUSD             string  `json:"diffUsd"`
	DiffFromBaselineUSD string  `json:"diffFromBaselineUsd"`
	AvgRedeemPriceUSDC  *string `json:"avgRedeemPriceUsdc,omitempty"`
}

type OfframpPoolRow struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Quantity string `json:"quantity"`
	Currency string `json:"currency"`
	CostCNY  string `json:"costCny"`
}

type OfframpRealizedRow struct {
	Key              string  `json:"key"`
	Label            string  `json:"label"`
	Currency         string  `json:"currency"`
	NetQuantity      *string `json:"netQuantity,omitempty"`
	RealizedCNY      string  `json:"realizedCny"`
	RealizedCostCNY  string  `json:"realizedCostCny"`
	CostDiffCNY      string  `json:"costDiffCny"`
	CostDiffPct      *string `json:"costDiffPct,omitempty"`
	FeeCNY           string  `json:"feeCny"`
	ExFeeCostDiffCNY *string `json:"exFeeCostDiffCny,omitempty"`
	ExFeeCostDiffPct *string `json:"exFeeCostDiffPct,omitempty"`
	Count            int     `json:"count"`
}

type OfframpRouteStat struct {
	RouteSource          string  `json:"routeSource"`
	Count                int     `json:"count"`
	TotalUSDT            string  `json:"totalUsdt"`
	ClosedUSDT           string  `json:"closedUsdt"`
	RealizedCNY          string  `json:"realizedCny"`
	ClosedRate           *string `json:"closedRate,omitempty"`
	CostDiffCNY          string  `json:"costDiffCny"`
	CostDiffPct          *string `json:"costDiffPct,omitempty"`
	ClosedCount          int     `json:"closedCount"`
	OpenCount            int     `json:"openCount"`
	SpendCrossBatchCount int     `json:"spendCrossBatchCount"`
	FXCrossBatchCount    int     `json:"fxCrossBatchCount"`
}

type OfframpAlert struct {
	Source     string                 `json:"source"` // cost_period / batch / hkd_usage / usdt_usage / conservation
	Code       string                 `json:"code"`
	StatusCode OfframpCheckStatusCode `json:"statusCode"`
	Severity   OfframpAlertSeverity   `json:"severity"`
	Message    string                 `json:"message"`
	Detail     string                 `json:"detail,omitempty"`
}

type OfframpOverview struct {
	// Top 4 KPIs
	PoolAvgCostCNYPerUSDT *string `json:"poolAvgCostCnyPerUsdt,omitempty"`
	HoldingUSDT           string  `json:"holdingUsdt"`
	HoldingCostCNY        string  `json:"holdingCostCny"`
	RealizedCostDiffCNY   string  `json:"realizedCostDiffCny"`
	RealizedCostDiffPct   *string `json:"realizedCostDiffPct,omitempty"`

	// FX Loss Allowance
	MonthlyAllowanceCNY   string `json:"monthlyAllowanceCny"`
	ValidBuyMonths        int    `json:"validBuyMonths"`
	TotalAllowanceCNY     string `json:"totalAllowanceCny"`
	RemainingAllowanceCNY string `json:"remainingAllowanceCny"`

	// Historical Reference & Realized Summary
	HistoricalBuyAvg       *string `json:"historicalBuyAvg,omitempty"`
	TotalInvestedCNY       string  `json:"totalInvestedCny"`
	TotalPurchasedUSDT     string  `json:"totalPurchasedUsdt"`
	TotalBatchOutUSDT      string  `json:"totalBatchOutUsdt"`
	TotalDirectOutUSDT     string  `json:"totalDirectOutUsdt"`
	LatestPeriodCode       string  `json:"latestPeriodCode"`
	TotalCashbackHKD         string  `json:"totalCashbackHkd"`
	TotalCashbackUSDC        string  `json:"totalCashbackUsdc"`
	TotalPaymentFeeCNY       string  `json:"totalPaymentFeeCny"`
	TotalHKDPaymentFeeCNY    string  `json:"totalHkdPaymentFeeCny"`
	TotalUSDTPaymentFeeCNY   string  `json:"totalUsdtPaymentFeeCny"`
	ExFeeRealizedCNY         string  `json:"exFeeRealizedCny"`
	ExFeeRealizedCostDiffCNY string  `json:"exFeeRealizedCostDiffCny"`
	ExFeeRealizedCostDiffPct *string `json:"exFeeRealizedCostDiffPct,omitempty"`
	RealizedCNY              string  `json:"realizedCny"`
	TotalRealizedCostCNY   string  `json:"totalRealizedCostCny"`
	ClosedOfframpRate      *string `json:"closedOfframpRate,omitempty"`
	HKDPoolRemainingHKD    string  `json:"hkdPoolRemainingHkd"`
	HKDPoolRemainingCost   string  `json:"hkdPoolRemainingCost"`
	InTransitUSDT          string  `json:"inTransitUsdt"`
	InTransitCostCNY       string  `json:"inTransitCostCny"`
	ConservationDiffCNY    string  `json:"conservationDiffCny"`
	ConservationBalanced   bool    `json:"conservationBalanced"`
	PendingAlertCount      int     `json:"pendingAlertCount"`
	OpenBatchCount         int     `json:"openBatchCount"`
	ActiveBatchCount       int     `json:"activeBatchCount"`
	SpendCrossBatchUsages  int     `json:"spendCrossBatchUsages"`
	FXCrossBatchUsages     int     `json:"fxCrossBatchUsages"`

	// Breakdown tables
	Pools             []OfframpPoolRow     `json:"pools"`
	RealizedBreakdown []OfframpRealizedRow `json:"realizedBreakdown"`
	RouteStats        []OfframpRouteStat   `json:"routeStats"`
	Alerts            []OfframpAlert       `json:"alerts"`
}

type OfframpWorkspace struct {
	Overview        OfframpOverview          `json:"overview"`
	Settings        OfframpSettings          `json:"settings"`
	Channels        []OfframpChannel         `json:"channels"`
	CashbackRules   []OfframpCashbackRule    `json:"cashbackRules"`
	CostPeriods     []ComputedCostPeriod     `json:"costPeriods"`
	Batches         []ComputedBatch          `json:"batches"`
	HKDUsages       []ComputedHKDUsage       `json:"hkdUsages"`
	Allocations     []ComputedAllocation     `json:"allocations"`
	USDTUsages      []ComputedUSDTUsage      `json:"usdtUsages"`
	Reconciliations []ComputedReconciliation `json:"reconciliations"`
}

// --- Ledger Sync DTOs ---

type OfframpLedgerSyncItem struct {
	Source          string  `json:"source"` // "transaction" | "trip_expense"
	ID              int64   `json:"id"`
	OccurredAt      string  `json:"occurredAt"`
	TripID          *int64  `json:"tripId,omitempty"`
	TripName        string  `json:"tripName,omitempty"`
	CategoryName    string  `json:"categoryName"`
	CategoryEmoji   string  `json:"categoryEmoji"`
	AmountCNY       string  `json:"amountCny"`
	FeeCNY          string  `json:"feeCny"`
	NetCNY          string  `json:"netCny"`
	ForeignAmount   *string `json:"foreignAmount,omitempty"`
	ForeignCurrency *string `json:"foreignCurrency,omitempty"`
	Note            string  `json:"note"`
}

type OfframpLedgerSyncSegment struct {
	PeriodInput         string                  `json:"periodInput"`
	StartDate           string                  `json:"startDate"`
	EndDate             string                  `json:"endDate"`
	MonthKey            string                  `json:"monthKey"`
	CashbackRate        *string                 `json:"cashbackRate,omitempty"`
	RateEffectiveDate   string                  `json:"rateEffectiveDate,omitempty"`
	MatchedCount        int                     `json:"matchedCount"`
	MainLedgerCount     int                     `json:"mainLedgerCount"`
	TripExpenseCount    int                     `json:"tripExpenseCount"`
	MatchedCNYTotal     string                  `json:"matchedCnyTotal"`
	MatchedFeeCNYTotal  string                  `json:"matchedFeeCnyTotal"`
	MatchedForeignTotal string                  `json:"matchedForeignTotal"`
	Items               []OfframpLedgerSyncItem `json:"items"`
}

type OfframpLedgerSyncPreview struct {
	ChannelCode         string                     `json:"channelCode"`
	AccountID           int64                      `json:"accountId"`
	AccountName         string                     `json:"accountName"`
	StartDate           string                     `json:"startDate"`
	EndDate             string                     `json:"endDate"`
	IncludeTrips        bool                       `json:"includeTrips"`
	ExpectedCurrencies  []string                   `json:"expectedCurrencies"`
	MatchedCount        int                        `json:"matchedCount"`
	MainLedgerCount     int                        `json:"mainLedgerCount"`
	TripExpenseCount    int                        `json:"tripExpenseCount"`
	MatchedCNYTotal     string                     `json:"matchedCnyTotal"`
	MatchedFeeCNYTotal  string                     `json:"matchedFeeCnyTotal"`
	MatchedForeignTotal string                     `json:"matchedForeignTotal"`
	UnmatchedCount      int                        `json:"unmatchedCount"`
	UnmatchedCNYTotal   string                     `json:"unmatchedCnyTotal"`
	Items               []OfframpLedgerSyncItem    `json:"items"`
	UnmatchedItems      []OfframpLedgerSyncItem    `json:"unmatchedItems"`
	Segments            []OfframpLedgerSyncSegment `json:"segments"`
	HasMultipleSegments bool                       `json:"hasMultipleSegments"`
	CrossesMonth        bool                       `json:"crossesMonth"`
	CrossesRateChange   bool                       `json:"crossesRateChange"`
}

// --- Bulk Import DTOs ---

type OfframpImportChannel struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	UsageScope     string `json:"usageScope"`
	Currency       string `json:"currency"`
	SyncCurrencies string `json:"syncCurrencies"`
	AccountName    string `json:"accountName,omitempty"`
	SortOrder      int    `json:"sortOrder"`
}

type OfframpImportCashbackRule struct {
	ChannelCode   string          `json:"channelCode"`
	EffectiveDate string          `json:"effectiveDate"`
	Rate          FlexibleDecimal `json:"rate"`
	Note          string          `json:"note"`
}

type OfframpImportCostPeriod struct {
	PeriodCode    string           `json:"periodCode"`
	InvestedCNY   FlexibleDecimal  `json:"investedCny"`
	PurchasedUSDT FlexibleDecimal  `json:"purchasedUsdt"`
	ManualOutCost *FlexibleDecimal `json:"manualOutCost,omitempty"`
	Note          string           `json:"note"`
}

type OfframpImportBatch struct {
	BatchCode         string           `json:"batchCode"`
	WithdrawalDate    string           `json:"withdrawalDate"`
	RouteSource       string           `json:"routeSource"`
	RouteType         string           `json:"routeType"`
	RecordStatus      string           `json:"recordStatus"`
	Platform          string           `json:"platform"`
	StartUSDT         FlexibleDecimal  `json:"startUsdt"`
	CostPeriodCode    string           `json:"costPeriodCode"`
	KrakenCurrency    string           `json:"krakenCurrency"`
	KrakenGrossAmount *FlexibleDecimal `json:"krakenGrossAmount,omitempty"`
	KrakenTradeFee    *FlexibleDecimal `json:"krakenTradeFee,omitempty"`
	KrakenWithdrawFee *FlexibleDecimal `json:"krakenWithdrawFee,omitempty"`
	WiseDepositAmount *FlexibleDecimal `json:"wiseDepositAmount,omitempty"`
	WiseArrivalAmount *FlexibleDecimal `json:"wiseArrivalAmount,omitempty"`
	WiseFee           *FlexibleDecimal `json:"wiseFee,omitempty"`
	EffectivePoolDate *string          `json:"effectivePoolDate,omitempty"`
	Note              string           `json:"note"`
}

type OfframpImportPinnedSplit struct {
	BatchCode    string          `json:"batchCode"`
	AllocatedHKD FlexibleDecimal `json:"allocatedHkd"`
}

type OfframpImportHKDUsage struct {
	SeqNo              *int                       `json:"seqNo,omitempty"`
	ImportKey          string                     `json:"importKey,omitempty"`
	EntryMode          string                     `json:"entryMode"`
	PeriodInput        string                     `json:"periodInput"`
	UsageType          string                     `json:"usageType"`
	ChannelCode        string                     `json:"channelCode"`
	UsedHKD            *FlexibleDecimal           `json:"usedHkd,omitempty"`
	SpendCNY           *FlexibleDecimal           `json:"spendCny,omitempty"`
	FeeCNY             *FlexibleDecimal           `json:"feeCny,omitempty"`
	FXReceivedCNY      *FlexibleDecimal           `json:"fxReceivedCny,omitempty"`
	LockedCashbackRate *FlexibleDecimal           `json:"lockedCashbackRate,omitempty"`
	PinnedBatchCode    string                     `json:"pinnedBatchCode"`
	PinnedSplits       []OfframpImportPinnedSplit `json:"pinnedSplits,omitempty"`
	LedgerTxCount      *int                       `json:"ledgerTxCount,omitempty"`
	Note               string                     `json:"note"`
	AuditNote          string                     `json:"auditNote"`
}

type OfframpImportUSDTUsage struct {
	SeqNo              *int             `json:"seqNo,omitempty"`
	ImportKey          string           `json:"importKey,omitempty"`
	PeriodInput        string           `json:"periodInput"`
	ChannelCode        string           `json:"channelCode"`
	SpendCNY           FlexibleDecimal  `json:"spendCny"`
	FeeCNY             *FlexibleDecimal `json:"feeCny,omitempty"`
	GrossUSDC          FlexibleDecimal  `json:"grossUsdc"`
	LockedCashbackRate *FlexibleDecimal `json:"lockedCashbackRate,omitempty"`
	LedgerTxCount      *int             `json:"ledgerTxCount,omitempty"`
	Note               string           `json:"note"`
}

type OfframpImportReconciliation struct {
	ImportKey           string           `json:"importKey,omitempty"`
	ChannelCode         string           `json:"channelCode"`
	ReconcileDate       string           `json:"reconcileDate"`
	AppTotalCashbackUSD FlexibleDecimal  `json:"appTotalCashbackUsd"`
	RedeemedUSDC        FlexibleDecimal  `json:"redeemedUsdc"`
	UnredeemedUSD       FlexibleDecimal  `json:"unredeemedUsd"`
	RedeemedTokenQty    *FlexibleDecimal `json:"redeemedTokenQty,omitempty"`
	Note                string           `json:"note"`
}

type OfframpImportRequest struct {
	ReplaceExisting           bool                            `json:"replaceExisting"`
	DryRun                    bool                            `json:"dryRun,omitempty"`
	ImportSource              string                          `json:"importSource,omitempty"`
	ExpectedOverview          map[string]FlexibleDecimal      `json:"expectedOverview,omitempty"`
	MonthlyFXLossAllowanceCNY *FlexibleDecimal                `json:"monthlyFxLossAllowanceCny,omitempty"`
	Channels                  []OfframpImportChannel          `json:"channels,omitempty"`
	CashbackRules             []OfframpImportCashbackRule     `json:"cashbackRules,omitempty"`
	CostPeriods               []OfframpImportCostPeriod       `json:"costPeriods"`
	Batches                   []OfframpImportBatch            `json:"batches"`
	HKDUsages                 []OfframpImportHKDUsage         `json:"hkdUsages"`
	USDTUsages                []OfframpImportUSDTUsage        `json:"usdtUsages"`
	Reconciliations           []OfframpImportReconciliation   `json:"reconciliations,omitempty"`
}

type OfframpImportResult struct {
	DryRun                  bool            `json:"dryRun,omitempty"`
	ParityMetricsChecked    int             `json:"parityMetricsChecked,omitempty"`
	CostPeriodsImported     int             `json:"costPeriodsImported"`
	BatchesImported         int             `json:"batchesImported"`
	HKDUsagesImported       int             `json:"hkdUsagesImported"`
	USDTUsagesImported      int             `json:"usdtUsagesImported"`
	CashbackRulesImported   int             `json:"cashbackRulesImported"`
	ReconciliationsImported int             `json:"reconciliationsImported"`
	Overview                OfframpOverview `json:"overview"`
}

// OfframpCurrencyGroup maps currency codes into equivalence classes whose values
// may be summed 1:1 (e.g. USD, USDC, USDT).
func OfframpCurrencyGroup(currency string) string {
	switch strings.ToUpper(strings.TrimSpace(currency)) {
	case "USD", "USDC", "USDT":
		return "USD_STABLE"
	default:
		return strings.ToUpper(strings.TrimSpace(currency))
	}
}

// ValidateEquivalentCurrencies deduplicates uppercase currency codes and rejects
// combinations spanning multiple non-equivalent currency groups.
func ValidateEquivalentCurrencies(currencies []string) ([]string, error) {
	seen := make(map[string]bool, len(currencies))
	out := make([]string, 0, len(currencies))
	var group string
	for _, raw := range currencies {
		c := strings.ToUpper(strings.TrimSpace(raw))
		if c == "" || seen[c] {
			continue
		}
		g := OfframpCurrencyGroup(c)
		if group == "" {
			group = g
		} else if g != group {
			return nil, fmt.Errorf("%w: 不支持合并非等值币种（%s 与 %s）", ErrBadRequest, out[0], c)
		}
		seen[c] = true
		out = append(out, c)
	}
	return out, nil
}
