import type { Account, Category, RecurringRule, Transaction, TripExpense } from "@/lib/types";

const FOREIGN_CURRENCIES = ["USD", "HKD", "JPY", "EUR", "GBP", "SGD", "TWD", "KRW", "AUD", "CAD"];
export const CURRENCY_OPTIONS = ["CNY", ...FOREIGN_CURRENCIES];

export function foreignCurrencies(accounts: Account[], ...extra: string[]): string[] {
  const currencies = new Set(FOREIGN_CURRENCIES);
  for (const code of [...accounts.map((account) => account.defaultCurrency), ...extra]) {
    const currency = code.toUpperCase();
    if (currency && currency !== "CNY") currencies.add(currency);
  }
  return [...currencies];
}

// Retain disabled choices when editing their historical entries.
export function entryOptions<T extends Account | Category>(items: T[], currentId?: number | null): T[] {
  return items.filter((item) => item.isActive || item.id === currentId)
    .sort((a, b) => a.sortOrder - b.sortOrder);
}

export function preferredForeignCurrency(account?: Account) {
  const currency = account?.defaultCurrency.toUpperCase();
  return currency && currency !== "CNY" ? currency : undefined;
}

export function entryDraft(
  entry?: Transaction | RecurringRule | TripExpense | null,
  firstCategory?: Category,
  firstAccount?: Account
) {
  // An edited entry may intentionally have no foreign amount on a foreign account.
  const defaultCurrency = entry ? undefined : preferredForeignCurrency(firstAccount);
  return {
    categoryId: String(entry?.categoryId ?? firstCategory?.id ?? ""),
    accountId: String((entry ? entry.accountId : firstAccount?.id) ?? ""),
    amountCny: entry?.amountCny ?? "",
    note: entry?.note ?? "",
    showForeign: entry ? Boolean(entry.foreignAmount && entry.foreignCurrency) : Boolean(defaultCurrency),
    foreignAmount: entry?.foreignAmount ?? "",
    foreignCurrency: entry?.foreignCurrency ?? defaultCurrency ?? "USD"
  };
}

export type EntryDraft = ReturnType<typeof entryDraft>;

export function entryPayload(draft: EntryDraft) {
  const foreignAmount = draft.showForeign ? draft.foreignAmount.trim() : "";
  return {
    categoryId: Number(draft.categoryId),
    amountCny: draft.amountCny.trim(),
    accountId: Number(draft.accountId),
    note: draft.note.trim(),
    foreignAmount,
    foreignCurrency: foreignAmount ? draft.foreignCurrency.trim().toUpperCase() : ""
  };
}
