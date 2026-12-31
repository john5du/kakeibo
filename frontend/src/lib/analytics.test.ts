import { expect, test } from "bun:test";
import {
  accountToBreakdownItems,
  buildParetoSeries,
  buildRoseCallouts,
  buildRoseSlices,
  buildTreemapTiles,
  categoryToBreakdownItems,
  clampLedgerPeriod,
  clampRecordedLedgerYear,
  cumulativeDays,
  describeArcPath,
  describeRingSectorPath,
  getStoredExpenseBreakdownDimension,
  getStoredExpenseChartMode,
  isFutureLedgerMonth,
  ledgerDate,
  maxSelectableLedgerMonth,
  niceAmountScale,
  paretoAxisLabel,
  relaxVerticalPositions,
  selectableLedgerYears,
  stepLedgerPeriod,
  stepRecordedLedgerYear,
  travelTotals,
  tripDays,
  type BreakdownItem
} from "@/lib/analytics";
import { setLedgerTimezone } from "@/lib/format";
import type { AccountAggregate, CategoryAggregate } from "@/lib/types";

function makeBreakdownItem(overrides: Partial<BreakdownItem> & Pick<BreakdownItem, "id" | "name" | "amountCny">): BreakdownItem {
  return {
    emoji: "",
    color: "#333333",
    sortOrder: overrides.id,
    percentage: "0.00",
    count: 1,
    ...overrides
  };
}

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

test("buildParetoSeries sorts descending, drops zero rows, and finds exact 80% threshold", () => {
  const series = buildParetoSeries([
    makeBreakdownItem({ id: 1, name: "零支出", amountCny: "0.00", sortOrder: 1 }),
    makeBreakdownItem({ id: 2, name: "交通", amountCny: "200.00", sortOrder: 5 }),
    makeBreakdownItem({ id: 3, name: "餐饮", amountCny: "500.00", sortOrder: 2 }),
    makeBreakdownItem({ id: 4, name: "购物", amountCny: "200.00", sortOrder: 3 }),
    makeBreakdownItem({ id: 5, name: "娱乐", amountCny: "100.00", sortOrder: 4 })
  ]);

  expect(series.totalCents).toBe(100000);
  expect(series.maxAmount).toBe(500);
  expect(series.entries.map((e) => e.item.name)).toEqual(["餐饮", "购物", "交通", "娱乐"]);
  expect(series.entries.map((e) => e.rank)).toEqual([1, 2, 3, 4]);
  expect(series.entries.map((e) => e.cumulativePctText)).toEqual(["50.00", "70.00", "90.00", "100.00"]);
  expect(series.pareto80Count).toBe(3);
  expect(series.pareto80PctText).toBe("90.00");
});

test("buildParetoSeries hits exact 80% boundary and handles empty or single categories", () => {
  expect(buildParetoSeries([])).toEqual({
    entries: [],
    totalCents: 0,
    maxAmount: 0,
    pareto80Count: null,
    pareto80PctText: null
  });

  const single = buildParetoSeries([makeBreakdownItem({ id: 1, name: "餐饮", amountCny: "88.88" })]);
  expect(single.entries).toHaveLength(1);
  expect(single.entries[0].cumulativePct).toBe(100);
  expect(single.entries[0].cumulativePctText).toBe("100.00");
  expect(single.pareto80Count).toBe(1);

  const exact80 = buildParetoSeries([
    makeBreakdownItem({ id: 1, name: "A", amountCny: "50.00", sortOrder: 1 }),
    makeBreakdownItem({ id: 2, name: "B", amountCny: "30.00", sortOrder: 2 }),
    makeBreakdownItem({ id: 3, name: "C", amountCny: "20.00", sortOrder: 3 })
  ]);
  expect(exact80.pareto80Count).toBe(2);
  expect(exact80.pareto80PctText).toBe("80.00");
});

test("niceAmountScale chooses clean ascending ticks covering maxAmount", () => {
  const s1 = niceAmountScale(3240);
  expect(s1.ticks).toEqual([0, 1000, 2000, 3000, 4000]);
  expect(s1.max).toBeGreaterThanOrEqual(3240);

  const s2 = niceAmountScale(96000);
  expect(s2.ticks).toEqual([0, 20000, 40000, 60000, 80000, 100000]);
  expect(s2.max).toBeGreaterThanOrEqual(96000);

  const s3 = niceAmountScale(0.05);
  expect(s3.max).toBeGreaterThanOrEqual(0.05);
  expect(s3.ticks[0]).toBe(0);
});

test("paretoAxisLabel adapts cleanly across desktop and narrow mobile widths", () => {
  expect(paretoAxisLabel({ emoji: "🍽️", name: "餐饮" }, 70)).toBe("🍽️餐饮");
  expect(paretoAxisLabel({ emoji: "📦", name: "其他支出" }, 70)).toBe("📦其他支出");
  expect(paretoAxisLabel({ emoji: "📦", name: "其他支出" }, 50)).toBe("📦其他");
  expect(paretoAxisLabel({ emoji: "📦", name: "其他支出" }, 32)).toBe("📦");
  expect(paretoAxisLabel({ emoji: "", name: "其他支出" }, 32)).toBe("其他");
  expect(paretoAxisLabel({ emoji: "", name: "其他支出" }, 24)).toBe("其");
});

test("buildRoseSlices sorts descending with area-proportional radii and handles single category", () => {
  const geo = { innerRadius: 18, maxRadius: 100, minOuterRadius: 28 };
  expect(buildRoseSlices([], geo)).toEqual([]);

  const slices = buildRoseSlices(
    [
      makeBreakdownItem({ id: 1, name: "零支出", amountCny: "0.00" }),
      makeBreakdownItem({ id: 2, name: "交通", emoji: "", amountCny: "100.00" }),
      makeBreakdownItem({ id: 3, name: "餐饮", emoji: "🍽️", amountCny: "400.00" }),
      makeBreakdownItem({ id: 4, name: "极小支出", emoji: "📦", amountCny: "1.00" })
    ],
    geo
  );

  expect(slices.map((s) => s.item.name)).toEqual(["餐饮", "交通", "极小支出"]);
  expect(slices[0].outerRadius).toBeCloseTo(100, 5);
  // Area proportional: (r^2 - 18^2) / (100^2 - 18^2) = 100 / 400 = 0.25
  const expectedMid = Math.sqrt(18 * 18 + 0.25 * (100 * 100 - 18 * 18));
  expect(slices[1].outerRadius).toBeCloseTo(expectedMid, 5);
  // Clamped to minOuterRadius floor
  expect(slices[2].outerRadius).toBe(28);
  expect(slices[0].capPath.startsWith("M")).toBe(true);
  expect(slices[0].capPath).toContain("A");

  // Single category draws a full 360-degree annulus and closed outer cap arc
  const single = buildRoseSlices([makeBreakdownItem({ id: 9, name: "餐饮", amountCny: "50.00" })], geo);
  expect(single).toHaveLength(1);
  expect(single[0].path.match(/A/g)?.length).toBe(4);
  expect(describeRingSectorPath(18, 100, 0, Math.PI * 2)).toBe(single[0].path);
  expect(single[0].capPath).toBe(describeArcPath(99.25, 0, Math.PI * 2));
});

test("relaxVerticalPositions resolves overlapping label coordinates within bounds", () => {
  expect(relaxVerticalPositions([], 20, 10, 200)).toEqual([]);
  expect(relaxVerticalPositions([50, 52, 54], 20, 10, 200)).toEqual([50, 70, 90]);
  expect(relaxVerticalPositions([190, 195, 200], 20, 10, 200)).toEqual([160, 180, 200]);
  expect(relaxVerticalPositions([5, 10, 15], 20, 10, 200)).toEqual([10, 30, 50]);
});

test("buildRoseCallouts places left/right labels without overlap and keeps active category visible", () => {
  const items = Array.from({ length: 12 }, (_, idx) =>
    makeBreakdownItem({
      id: idx + 1,
      name: idx === 0 ? "非常长的分类名称" : `分类${idx + 1}`,
      amountCny: `${(12 - idx) * 100}.00`,
      percentage: idx === 0 ? "15.38" : "5.12"
    })
  );
  const slices = buildRoseSlices(items, { innerRadius: 18, maxRadius: 118 });
  const callouts = buildRoseCallouts(slices, {
    cx: 280,
    cy: 170,
    maxRadius: 118,
    height: 340,
    railOffset: 20,
    minGap: 20
  });

  expect(callouts).toHaveLength(12);
  expect(callouts.find((c) => c.slice.item.id === 1)?.nameText).toBe("非常长的…");
  expect(callouts.find((c) => c.slice.item.id === 1)?.pctText).toBe("15.38%");

  for (const side of [1, -1] as const) {
    const group = callouts.filter((c) => c.side === side).sort((a, b) => a.labelY - b.labelY);
    for (let i = 1; i < group.length; i++) {
      expect(group[i].labelY - group[i - 1].labelY).toBeGreaterThanOrEqual(19.9);
    }
    for (const c of group) {
      expect(c.labelY).toBeGreaterThanOrEqual(16);
      expect(c.labelY).toBeLessThanOrEqual(324);
    }
  }

  // Tight vertical height prioritizes top ranks plus explicitly active tail category
  const tight = buildRoseCallouts(slices, {
    cx: 280,
    cy: 90,
    maxRadius: 68,
    height: 120,
    railOffset: 15,
    minGap: 22,
    compact: true,
    activeId: 12
  });
  expect(tight.some((c) => c.slice.item.id === 12)).toBe(true);
  expect(tight.find((c) => c.slice.item.id === 1)?.pctText).toBe("15%");

  // Single category anchors cleanly on the right rail instead of straight down at 6 o'clock
  const singleSlice = buildRoseSlices([items[0]], { innerRadius: 18, maxRadius: 118 });
  const singleCallout = buildRoseCallouts(singleSlice, {
    cx: 280,
    cy: 170,
    maxRadius: 118,
    height: 340,
    railOffset: 20
  });
  expect(singleCallout).toHaveLength(1);
  expect(singleCallout[0].side).toBe(1);
});

test("buildTreemapTiles conserves exact area without overlap and defaults expense chart mode to treemap", () => {
  expect(getStoredExpenseChartMode()).toBe("treemap");
  expect(buildTreemapTiles([], { width: 500, height: 300 })).toEqual([]);
  expect(buildTreemapTiles([makeBreakdownItem({ id: 1, name: "餐饮", amountCny: "100.00" })], { width: 0, height: 300 })).toEqual([]);

  const items = [
    makeBreakdownItem({ id: 1, name: "零支出", amountCny: "0.00" }),
    makeBreakdownItem({ id: 2, name: "餐饮", amountCny: "500.00", sortOrder: 10 }),
    makeBreakdownItem({ id: 3, name: "购物", amountCny: "300.00", sortOrder: 20 }),
    makeBreakdownItem({ id: 4, name: "住宿", amountCny: "120.00", sortOrder: 30 }),
    makeBreakdownItem({ id: 5, name: "交通", amountCny: "50.00", sortOrder: 40 }),
    makeBreakdownItem({ id: 6, name: "其他", amountCny: "30.00", sortOrder: 50 })
  ];

  const width = 600;
  const height = 360;
  const tiles = buildTreemapTiles(items, { width, height });

  expect(tiles.map((t) => t.item.name)).toEqual(["餐饮", "购物", "住宿", "交通", "其他"]);
  expect(tiles.map((t) => t.rank)).toEqual([1, 2, 3, 4, 5]);

  const totalArea = tiles.reduce((sum, t) => sum + t.width * t.height, 0);
  expect(totalArea).toBeCloseTo(width * height, 5);

  for (const tile of tiles) {
    expect(tile.width).toBeGreaterThan(0);
    expect(tile.height).toBeGreaterThan(0);
    expect(tile.x).toBeGreaterThanOrEqual(-1e-6);
    expect(tile.y).toBeGreaterThanOrEqual(-1e-6);
    expect(tile.x + tile.width).toBeLessThanOrEqual(width + 1e-6);
    expect(tile.y + tile.height).toBeLessThanOrEqual(height + 1e-6);
    expect((tile.width * tile.height) / (width * height)).toBeCloseTo(tile.share, 5);
  }

  // Pairwise non-overlap check
  for (let i = 0; i < tiles.length; i++) {
    for (let j = i + 1; j < tiles.length; j++) {
      const a = tiles[i];
      const b = tiles[j];
      const overlapX = Math.min(a.x + a.width, b.x + b.width) - Math.max(a.x, b.x);
      const overlapY = Math.min(a.y + a.height, b.y + b.height) - Math.max(a.y, b.y);
      expect(overlapX > 1e-4 && overlapY > 1e-4).toBe(false);
    }
  }

  // Single category fills the entire canvas
  const single = buildTreemapTiles([items[1]], { width, height });
  expect(single).toHaveLength(1);
  expect(single[0]).toMatchObject({ x: 0, y: 0, width, height, rank: 1, share: 1 });
});

test("ledger period helpers block future years and months cleanly", () => {
  const today = { year: 2026, month: 4 };

  expect(isFutureLedgerMonth(2025, 12, today)).toBe(false);
  expect(isFutureLedgerMonth(2026, 4, today)).toBe(false);
  expect(isFutureLedgerMonth(2026, 5, today)).toBe(true);
  expect(isFutureLedgerMonth(2027, 1, today)).toBe(true);

  expect(maxSelectableLedgerMonth(2025, today)).toBe(12);
  expect(maxSelectableLedgerMonth(2026, today)).toBe(4);
  expect(maxSelectableLedgerMonth(2027, today)).toBe(0);

  expect(clampLedgerPeriod(2025, 11, today)).toEqual({ year: 2025, month: 11 });
  expect(clampLedgerPeriod(2026, 11, today)).toEqual({ year: 2026, month: 4 });
  expect(clampLedgerPeriod(2028, 1, today)).toEqual({ year: 2026, month: 4 });
  expect(clampLedgerPeriod(1960, 0, today)).toEqual({ year: 1970, month: 1 });

  expect(selectableLedgerYears([2024, 2025, 2027, 2028], 2027, today)).toEqual([2026, 2025, 2024]);
  expect(selectableLedgerYears([2024], 2023, today)).toEqual([2026, 2024, 2023]);
  expect(selectableLedgerYears([2024, 2022, 2028], undefined, today)).toEqual([2026, 2024, 2022]);

  expect(clampRecordedLedgerYear(2024, [2024, 2022], today)).toBe(2024);
  expect(clampRecordedLedgerYear(2020, [2024, 2022], today)).toBe(2022);
  expect(clampRecordedLedgerYear(2028, [2024, 2022], today)).toBe(2026);
  expect(clampRecordedLedgerYear(2025, [2024, 2022], today)).toBe(2024);
  expect(clampRecordedLedgerYear(2023, [2024, 2022], today)).toBe(2022);
  expect(clampRecordedLedgerYear(2020, [], today)).toBe(2026);

  expect(stepRecordedLedgerYear(2026, -1, [2024, 2022], today)).toBe(2024);
  expect(stepRecordedLedgerYear(2024, -1, [2024, 2022], today)).toBe(2022);
  expect(stepRecordedLedgerYear(2022, -1, [2024, 2022], today)).toBe(2022);
  expect(stepRecordedLedgerYear(2022, 1, [2024, 2022], today)).toBe(2024);
  expect(stepRecordedLedgerYear(2024, 1, [2024, 2022], today)).toBe(2026);
  expect(stepRecordedLedgerYear(2026, 1, [2024, 2022], today)).toBe(2026);
  expect(stepRecordedLedgerYear(2025, 0, [2024, 2022], today)).toBe(2024);

  expect(stepLedgerPeriod({ year: 2026, month: 4 }, 1, today)).toEqual({ year: 2026, month: 4 });
  expect(stepLedgerPeriod({ year: 2026, month: 1 }, -1, today)).toEqual({ year: 2025, month: 12 });
  expect(stepLedgerPeriod({ year: 2025, month: 12 }, 1, today)).toEqual({ year: 2026, month: 1 });
  expect(stepLedgerPeriod({ year: 1970, month: 1 }, -1, today)).toEqual({ year: 1970, month: 1 });
  expect(stepLedgerPeriod({ year: 2026 }, 1, today)).toEqual({ year: 2026 });
  expect(stepLedgerPeriod({ year: 2026 }, -1, today)).toEqual({ year: 2025 });
});

test("breakdown dimension defaults to category and adapters map categories and accounts cleanly", () => {
  expect(getStoredExpenseBreakdownDimension()).toBe("category");

  const categories: CategoryAggregate[] = [
    {
      categoryId: 7,
      name: "餐饮",
      emoji: "🍽️",
      color: "#E07A5F",
      isActive: true,
      sortOrder: 10,
      amountCny: "123.45",
      percentage: "100.00",
      count: 3
    }
  ];
  expect(categoryToBreakdownItems(categories)).toEqual([
    {
      id: 7,
      name: "餐饮",
      emoji: "🍽️",
      color: "#E07A5F",
      sortOrder: 10,
      amountCny: "123.45",
      percentage: "100.00",
      count: 3
    }
  ]);

  const accounts: AccountAggregate[] = [
    ...Array.from({ length: 8 }, (_, idx) => ({
      accountId: idx + 1,
      name: `账户${idx + 1}`,
      defaultCurrency: "CNY",
      isActive: true,
      sortOrder: (idx + 1) * 10,
      amountCny: "10.00",
      percentage: "10.00",
      count: 1
    })),
    {
      accountId: null,
      name: "旅行结账",
      defaultCurrency: "CNY",
      isActive: true,
      sortOrder: 90,
      amountCny: "20.00",
      percentage: "20.00",
      count: 1,
      isTripSettlement: true
    }
  ];

  const mapped = accountToBreakdownItems(accounts);
  expect(mapped).toHaveLength(9);
  expect(mapped[0]).toMatchObject({ id: 1, name: "账户1", emoji: "", color: "var(--chart-swatch-3)" });
  expect(mapped[6].color).toBe("var(--chart-swatch-7)");
  // 8th real account wraps around to swatch 3
  expect(mapped[7].color).toBe("var(--chart-swatch-3)");
  // Synthetic null account maps to id 0 and swatch 8
  expect(mapped[8]).toMatchObject({
    id: 0,
    name: "旅行结账",
    emoji: "",
    color: "var(--chart-swatch-8)",
    amountCny: "20.00",
    percentage: "20.00",
    count: 1
  });
});
