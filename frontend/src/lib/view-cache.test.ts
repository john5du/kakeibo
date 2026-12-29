import { expect, test } from "bun:test";
import { transactionsCacheKey } from "@/lib/view-cache";

test("transaction source filters use separate cached results", () => {
  const filters = { year: 2027, month: 2, page: 1 };
  const all = transactionsCacheKey(filters);
  const recurring = transactionsCacheKey({ ...filters, sourceType: "recurring" });
  expect(recurring).not.toBe(all);
  expect(recurring).not.toBe(transactionsCacheKey({ ...filters, sourceType: "normal" }));
  expect(transactionsCacheKey({ ...filters, sourceType: "" })).toBe(all);
});
