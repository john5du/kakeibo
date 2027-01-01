import { expect, test } from "bun:test";
import {
  clampDayOfMonth,
  CURRENCY_OPTIONS,
  currencyOptions,
  daysInMonth,
  entryDraft,
  entryOptions,
  entryPayload,
  firstWeekdayOfMonth,
  foreignCurrencies,
  formatDateTimeLocal,
  formatTimeOfDay,
  parseDateTimeLocal,
  parseTimeOfDay,
  shiftCalendarDate,
  shiftCalendarMonth
} from "@/lib/entry";
import type { Account, RecurringRule } from "@/lib/types";

const card: Account = {
  id: 2,
  name: "外币卡",
  defaultCurrency: "HKD",
  feeEnabled: false,
  feeRate: "0.000000",
  feeThresholdCny: "0.00",
  sortOrder: 20,
  isActive: true,
  createdAt: ""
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
  expect(entryDraft(rule, undefined, card).feeAuto).toBe(false);
  const draft = entryDraft({ ...rule, foreignAmount: " 1.2345 ", foreignCurrency: "nzd", feeCny: "2.50" });
  expect(draft.feeEnabled).toBe(true);
  expect(draft.feeCny).toBe("2.50");
  expect(entryPayload(draft)).toEqual({
    categoryId: 4, accountId: card.id, amountCny: "19.85", feeCny: "2.50", note: "月费",
    foreignAmount: "1.2345", foreignCurrency: "NZD"
  });
  expect(entryPayload(draft, "income").feeCny).toBe("0.00");
  draft.showForeign = false;
  draft.feeEnabled = false;
  expect(entryPayload(draft)).toMatchObject({ foreignAmount: "", foreignCurrency: "", feeCny: "0.00" });
});

test("currency options combine presets, account preferences and historical currencies", () => {
  expect(CURRENCY_OPTIONS).toEqual(["CNY", "USD", "HKD"]);
  expect(currencyOptions()).toEqual(["CNY", "USD", "HKD"]);
  expect(currencyOptions(" usdc ", "USD", "", null)).toEqual(["CNY", "USD", "HKD", "USDC"]);
  const codes = foreignCurrencies([card, { ...card, defaultCurrency: "NZD" }], "nzd", "CNY", "THB");
  expect(codes).toEqual(["USD", "HKD", "NZD", "THB"]);
  expect(new Set(codes).size).toBe(codes.length);
});

test("recurring schedule helpers normalize days and 24-hour times safely", () => {
  expect(clampDayOfMonth(0)).toBe(1);
  expect(clampDayOfMonth(15.9)).toBe(15);
  expect(clampDayOfMonth(42)).toBe(31);
  expect(clampDayOfMonth(Number.NaN)).toBe(1);

  expect(parseTimeOfDay("00:00")).toEqual({ hour: 0, minute: 0 });
  expect(parseTimeOfDay("20:30")).toEqual({ hour: 20, minute: 30 });
  expect(parseTimeOfDay("23:59")).toEqual({ hour: 23, minute: 59 });
  expect(parseTimeOfDay("24:00")).toEqual({ hour: 9, minute: 0 });
  expect(parseTimeOfDay("invalid")).toEqual({ hour: 9, minute: 0 });

  expect(formatTimeOfDay(0, 5)).toBe("00:05");
  expect(formatTimeOfDay(23, 59)).toBe("23:59");
  expect(formatTimeOfDay(99, -4)).toBe("23:00");
});

test("calendar and datetime-local helpers handle leap years, month wraps, and validation", () => {
  expect(daysInMonth(2024, 2)).toBe(29);
  expect(daysInMonth(2026, 2)).toBe(28);
  // 2026-12-01 is Tuesday -> Monday-first offset is 1
  expect(firstWeekdayOfMonth(2026, 12)).toBe(1);

  expect(shiftCalendarDate(2026, 1, 1, -1)).toEqual({ year: 2025, month: 12, day: 31 });
  expect(shiftCalendarDate(2024, 3, 1, -1)).toEqual({ year: 2024, month: 2, day: 29 });
  expect(shiftCalendarMonth(2026, 1, -1)).toEqual({ year: 2025, month: 12 });
  expect(shiftCalendarMonth(2026, 12, 1)).toEqual({ year: 2027, month: 1 });

  expect(parseDateTimeLocal("2026-12-30T07:52")).toEqual({
    year: 2026, month: 12, day: 30, hour: 7, minute: 52
  });
  expect(parseDateTimeLocal("2026-02-29T10:00")).toBeNull();
  expect(parseDateTimeLocal("bad")).toBeNull();

  expect(formatDateTimeLocal({ year: 2026, month: 2, day: 31, hour: 8, minute: 5 })).toBe("2026-02-28T08:05");
});



test("submits accepted incomplete and grouped decimals in the API format", () => {
  const draft = {
    ...entryDraft(), amountCny: " +1,234. ", feeEnabled: true, feeCny: ".20",
    showForeign: true, foreignAmount: "1,234.5600"
  };
  expect(entryPayload(draft)).toMatchObject({
    amountCny: "1234", feeCny: "0.20", foreignAmount: "1234.5600"
  });
  expect(entryPayload({ ...draft, amountCny: "1,23" }).amountCny).toBe("1,23");
});
