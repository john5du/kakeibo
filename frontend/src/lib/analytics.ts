import { formatCentsToDecimal, formatDateOnly, parseDecimalToCents } from "@/lib/format";
import type { DayAggregate, TripExpense, TripSummary } from "@/lib/types";

export function cumulativeDays(days: DayAggregate[]) {
  let income = 0;
  let expense = 0;
  return days.map((day) => {
    income += parseDecimalToCents(day.incomeCny) ?? 0;
    expense += parseDecimalToCents(day.expenseCny) ?? 0;
    return {
      incomeCny: formatCentsToDecimal(income),
      expenseCny: formatCentsToDecimal(expense),
      balanceCny: formatCentsToDecimal(income - expense),
      count: day.count
    };
  });
}

export function ledgerDate(year: number, month: number, day: number) {
  return [year, month, day].map((part) => String(part).padStart(2, "0")).join("-");
}

export function tripDays(expenses: Pick<TripExpense, "occurredAt" | "amountCny">[]) {
  const days = new Map<string, number>();
  for (const item of expenses) {
    const date = formatDateOnly(item.occurredAt);
    days.set(date, (days.get(date) ?? 0) + (parseDecimalToCents(item.amountCny) ?? 0));
  }
  return [...days.keys()].sort().map((date) => ({
    date,
    amountCny: formatCentsToDecimal(days.get(date)!)
  }));
}

type TripAmounts = Pick<TripSummary, "status" | "totalCny" | "splitReimbursementCny" | "settlementAmountCny">;

export function travelTotals(trips: TripAmounts[]) {
  let total = 0;
  let split = 0;
  let posted = 0;
  for (const trip of trips) {
    total += parseDecimalToCents(trip.totalCny) ?? 0;
    // Pending trips and edits made after settlement must never inflate the main ledger.
    if (trip.status === "settled") {
      split += parseDecimalToCents(trip.splitReimbursementCny) ?? 0;
      posted += parseDecimalToCents(trip.settlementAmountCny ?? "0") ?? 0;
    }
  }
  return {
    total: formatCentsToDecimal(total),
    split: formatCentsToDecimal(split),
    posted: formatCentsToDecimal(posted)
  };
}
