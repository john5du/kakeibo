import { expect, test } from "bun:test";
import { cumulativeDays, ledgerDate, travelTotals, tripDays } from "@/lib/analytics";
import { setLedgerTimezone } from "@/lib/format";

test("daily curves carry exact totals over empty days and keep daily counts", () => {
  const days = cumulativeDays([
    { day: 1, expenseCny: "0.10", incomeCny: "0.00", count: 1 },
    { day: 2, expenseCny: "0.00", incomeCny: "0.00", count: 0 },
    { day: 3, expenseCny: "0.20", incomeCny: "0.50", count: 2 }
  ]);
  expect(days[1]).toEqual({ expenseCny: "0.10", incomeCny: "0.00", balanceCny: "-0.10", count: 0 });
  expect(days[2]).toEqual({ expenseCny: "0.30", incomeCny: "0.50", balanceCny: "0.20", count: 2 });
  expect(ledgerDate(2024, 2, 9)).toBe("2024-02-09");
});

test("travel days group in ledger time independently of display order", () => {
  setLedgerTimezone("Asia/Shanghai");
  expect(tripDays([
    { occurredAt: "2025-12-31T16:00:00Z", amountCny: "0.10" },
    { occurredAt: "2025-12-31T15:59:59Z", amountCny: "3.40" },
    { occurredAt: "2026-01-01T12:30:00+08:00", amountCny: "0.20" }
  ])).toEqual([
    { date: "2025-12-31", amountCny: "3.40" },
    { date: "2026-01-01", amountCny: "0.30" }
  ]);
});

test("posted travel amount excludes ongoing trips and uses the original settlement until resync", () => {
  expect(travelTotals([
    { status: "ongoing", totalCny: "25.39", splitReimbursementCny: "0.00" },
    { status: "settled", totalCny: "110.31", splitReimbursementCny: "60.00", settlementAmountCny: "50.00" },
    { status: "settled", totalCny: "0.30", splitReimbursementCny: "0.30", settlementAmountCny: "0.00" }
  ])).toEqual({ total: "136.00", split: "60.30", posted: "50.00" });
});
