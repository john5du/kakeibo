package store

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"kakeibo/backend/internal/domain"
)

func TestUsageSequenceAllocation(t *testing.T) {
	st := openTestStore(t)
	ctx := t.Context()
	usage := OfframpUSDTUsageInput{PeriodInput: "2026-06", ChannelCode: "ether.fi", SpendCNY: "7.00", GrossUSDC: "1.000"}
	batch := []OfframpUSDTUsageInput{usage, usage, usage, usage, usage}
	batch[1].SeqNo = new(8)
	batch[3].SeqNo = new(3)
	created, err := st.BatchCreateOfframpUSDTUsages(ctx, batch)
	if err != nil {
		t.Fatal(err)
	}
	var got []int
	for _, row := range created {
		got = append(got, row.SeqNo)
	}
	if !slices.Equal(got, []int{1, 8, 9, 3, 10}) {
		t.Fatalf("unexpected sequence %v", got)
	}

	// A conflict after an auto-assigned row must roll back the entire batch.
	if _, err := st.BatchCreateOfframpUSDTUsages(ctx, batch[:2]); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected duplicate sequence conflict, got %v", err)
	}

	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			rows, err := st.BatchCreateOfframpUSDTUsages(ctx, []OfframpUSDTUsageInput{usage, usage})
			if err != nil || len(rows) != 2 || rows[1].SeqNo != rows[0].SeqNo+1 {
				t.Errorf("concurrent batch: %+v, %v", rows, err)
			}
		})
	}
	group.Wait()
	last, err := st.CreateOfframpUSDTUsage(ctx, usage)
	if err != nil || last.SeqNo != 19 {
		t.Fatalf("next sequence after concurrent batches: %d, %v", last.SeqNo, err)
	}
}

func TestUsageImportSequenceConflict(t *testing.T) {
	st := openTestStore(t)
	ctx := t.Context()
	payload := OfframpBulkImportPayload{
		HKDUsages: []OfframpHKDUsageInput{
			{ImportKey: "hk1", EntryMode: domain.OfframpEntryAuto, UsageType: domain.OfframpHKDCardSpend, PeriodInput: "2026-01", ChannelCode: "HSBC"},
			{ImportKey: "hk2", EntryMode: domain.OfframpEntryAuto, UsageType: domain.OfframpHKDCardSpend, PeriodInput: "2026-02", ChannelCode: "HSBC"},
		},
		USDTUsages: []OfframpUSDTUsageInput{
			{ImportKey: "us1", PeriodInput: "2026-01", ChannelCode: "ether.fi", SpendCNY: "7.00", GrossUSDC: "1.000"},
			{ImportKey: "us2", PeriodInput: "2026-02", ChannelCode: "ether.fi", SpendCNY: "14.00", GrossUSDC: "2.000"},
		},
	}
	if _, _, _, err := st.ImportOfframpData(ctx, payload); err != nil {
		t.Fatal(err)
	}
	payload.HKDUsages[0].SeqNo = new(2)
	payload.USDTUsages[0].SeqNo = new(2)
	_, _, _, err := st.ImportOfframpData(ctx, payload)
	if !errors.Is(err, domain.ErrConflict) || !strings.Contains(err.Error(), "HK-0002") || !strings.Contains(err.Error(), "US-0002（2026-02，¥14.00") {
		t.Fatalf("expected both conflicts, got %v", err)
	}
	payload.HKDUsages[0].SeqNo = new(6)
	payload.USDTUsages[0].SeqNo = new(7)
	_, ws, _, err := st.ImportOfframpData(ctx, payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws.HKDUsages) != 2 || len(ws.USDTUsages) != 2 || ws.HKDUsages[1].SeqNo != 6 || ws.USDTUsages[1].SeqNo != 7 {
		t.Fatalf("re-import should update both existing records")
	}
}
