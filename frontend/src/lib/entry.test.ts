import { expect, test } from "bun:test";
import { entryDraft, entryOptions, entryPayload, foreignCurrencies } from "@/lib/entry";
import type { Account, RecurringRule } from "@/lib/types";

const card: Account = {
  id: 2, name: "外币卡", defaultCurrency: "HKD", sortOrder: 20, isActive: true, createdAt: ""
};

test("only the original disabled account remains available during edits", () => {
  const disabled = { ...card, id: 1, sortOrder: 10, isActive: false };
  const accounts = [card, disabled, { ...disabled, id: 3 }];
  expect(entryOptions(accounts)).toEqual([card]);
  expect(entryOptions(accounts, 1)).toEqual([disabled, card]);
  expect(accounts[0]).toBe(card);
});

test("new entries use the account currency, edits preserve empty or custom foreign fields", () => {
  const fresh = entryDraft(null, undefined, card);
  expect(fresh.showForeign).toBe(true);
  expect(fresh.foreignCurrency).toBe("HKD");
  expect(entryPayload(fresh).foreignCurrency).toBe("");

  const rule: RecurringRule = {
    id: 1, categoryId: 4, accountId: card.id, amountCny: "19.85", direction: "expense",
    dayOfMonth: 1, timeOfDay: "12:30", isActive: true, note: " 月费 "
  };
  expect(entryDraft(rule, undefined, card).showForeign).toBe(false);
  const draft = entryDraft({ ...rule, foreignAmount: " 1.2345 ", foreignCurrency: "nzd" });
  expect(entryPayload(draft)).toEqual({
    categoryId: 4, accountId: card.id, amountCny: "19.85", note: "月费",
    foreignAmount: "1.2345", foreignCurrency: "NZD"
  });
  draft.showForeign = false;
  expect(entryPayload(draft)).toMatchObject({ foreignAmount: "", foreignCurrency: "" });
});

test("currency options combine presets, account preferences and historical currencies", () => {
  const codes = foreignCurrencies([card, { ...card, defaultCurrency: "NZD" }], "nzd", "CNY", "THB");
  expect(codes).toContain("USD");
  expect(codes).not.toContain("CNY");
  expect(codes.slice(-2)).toEqual(["NZD", "THB"]);
  expect(new Set(codes).size).toBe(codes.length);
});
