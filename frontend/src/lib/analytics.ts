import { hierarchy, treemap as d3Treemap, treemapSquarify } from "d3-hierarchy";
import { pathRound } from "d3-path";
import { scaleLinear } from "d3-scale";
import { arc as d3Arc, pie as d3Pie, type DefaultArcObject } from "d3-shape";
import { decimalToNumber, formatCentsToDecimal, formatDateOnly, parseDecimalToCents } from "@/lib/format";
import type { CategoryAggregate, DayAggregate, TripExpense, TripSummary } from "@/lib/types";

export type ExpenseChartMode = "treemap" | "pie" | "bar";

const EXPENSE_CHART_MODE_KEY = "kakeibo:expense-chart-mode:v2";

export function getStoredExpenseChartMode(): ExpenseChartMode {
  if (typeof window === "undefined") return "treemap";
  try {
    const raw = window.localStorage.getItem(EXPENSE_CHART_MODE_KEY);
    if (raw === "pie" || raw === "bar" || raw === "treemap") return raw;
    return "treemap";
  } catch {
    return "treemap";
  }
}

export function setStoredExpenseChartMode(mode: ExpenseChartMode): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(EXPENSE_CHART_MODE_KEY, mode);
  } catch {
    // Ignore storage failures in private browsing / quota exceeded.
  }
}

/**
 * 1D collision relaxation for stacked chart labels (used by both Rose callouts and Sankey columns).
 * Pushes overlapping centers apart while staying within [minY, maxY] whenever total span permits.
 */
export function relaxVerticalPositions(
  ideals: number[],
  minSpacing: number,
  minY: number,
  maxY: number
): number[] {
  const n = ideals.length;
  if (n === 0) return [];

  const ys = ideals.map((y) => Math.max(minY, Math.min(maxY, y)));
  for (let i = 1; i < n; i++) {
    ys[i] = Math.max(ys[i], ys[i - 1] + minSpacing);
  }
  if (ys[n - 1] > maxY) {
    ys[n - 1] = maxY;
    for (let i = n - 2; i >= 0; i--) {
      ys[i] = Math.min(ys[i], ys[i + 1] - minSpacing);
    }
  }
  if (ys[0] < minY) {
    ys[0] = minY;
    for (let i = 1; i < n; i++) {
      ys[i] = Math.max(ys[i], ys[i - 1] + minSpacing);
    }
  }
  return ys;
}

interface PositiveCategoryRow {
  item: CategoryAggregate;
  amountCents: number;
}

function sortPositiveCategories(items: CategoryAggregate[]): PositiveCategoryRow[] {
  return items
    .map((item) => {
      const parsed = parseDecimalToCents(item.amountCny);
      const amountCents = parsed !== null ? parsed : Math.round(decimalToNumber(item.amountCny) * 100);
      return { item, amountCents };
    })
    .filter((row) => row.amountCents > 0)
    .sort((a, b) =>
      b.amountCents - a.amountCents ||
      a.item.sortOrder - b.item.sortOrder ||
      a.item.categoryId - b.item.categoryId
    );
}

export interface ParetoEntry {
  item: CategoryAggregate;
  rank: number;
  amountCents: number;
  amount: number;
  sharePct: number;
  cumulativeCents: number;
  cumulativePct: number;
  cumulativePctText: string;
}

export interface ParetoSeries {
  entries: ParetoEntry[];
  totalCents: number;
  maxAmount: number;
  pareto80Count: number | null;
  pareto80PctText: string | null;
}

function formatExactPercent(partCents: number, totalCents: number): string {
  if (totalCents <= 0 || partCents <= 0) return "0.00";
  const totalBig = BigInt(totalCents);
  const basisPoints = (BigInt(partCents) * 10000n + totalBig / 2n) / totalBig;
  const whole = basisPoints / 100n;
  const frac = String(basisPoints % 100n).padStart(2, "0");
  return `${whole}.${frac}`;
}

export function buildParetoSeries(items: CategoryAggregate[]): ParetoSeries {
  const positive = sortPositiveCategories(items);

  if (positive.length === 0) {
    return { entries: [], totalCents: 0, maxAmount: 0, pareto80Count: null, pareto80PctText: null };
  }

  const totalCents = positive.reduce((sum, row) => sum + row.amountCents, 0);
  const totalBig = BigInt(totalCents);
  let runningCents = 0;
  let pareto80Count: number | null = null;
  let pareto80PctText: string | null = null;

  const entries: ParetoEntry[] = positive.map((row, index) => {
    runningCents += row.amountCents;
    const isLast = index === positive.length - 1;
    const cumulativePct = isLast ? 100 : (runningCents / totalCents) * 100;
    const cumulativePctText = isLast ? "100.00" : formatExactPercent(runningCents, totalCents);
    if (pareto80Count === null && BigInt(runningCents) * 5n >= totalBig * 4n) {
      pareto80Count = index + 1;
      pareto80PctText = cumulativePctText;
    }
    return {
      item: row.item,
      rank: index + 1,
      amountCents: row.amountCents,
      amount: row.amountCents / 100,
      sharePct: (row.amountCents / totalCents) * 100,
      cumulativeCents: runningCents,
      cumulativePct,
      cumulativePctText
    };
  });

  return {
    entries,
    totalCents,
    maxAmount: entries[0].amount,
    pareto80Count,
    pareto80PctText
  };
}

export function niceAmountScale(maxAmount: number, targetSteps = 4) {
  const safeMax = Number.isFinite(maxAmount) && maxAmount > 0 ? Math.max(maxAmount, 0.04) : targetSteps;
  const scale = scaleLinear().domain([0, safeMax]).nice(targetSteps);
  const ticks = scale.ticks(targetSteps);
  const max = scale.domain()[1];
  const step = ticks.length >= 2 ? ticks[1] - ticks[0] : max;
  return { step, count: Math.max(1, ticks.length - 1), max, ticks };
}

export function paretoAxisLabel(
  item: Pick<CategoryAggregate, "name" | "emoji">,
  intervalWidth: number
): string {
  const emoji = item.emoji.trim();
  const chars = Array.from(item.name.trim());
  if (intervalWidth >= 64) {
    const maxChars = emoji ? 4 : 5;
    const text = chars.length <= maxChars ? chars.join("") : `${chars.slice(0, maxChars - 1).join("")}…`;
    return emoji ? `${emoji}${text}` : text;
  }
  if (intervalWidth >= 44) {
    if (emoji) {
      const text = chars.length <= 2 ? chars.join("") : chars.slice(0, 2).join("");
      return `${emoji}${text}`;
    }
    return chars.length <= 3 ? chars.join("") : `${chars.slice(0, 2).join("")}…`;
  }
  if (emoji) return emoji;
  return chars.slice(0, intervalWidth < 30 ? 1 : 2).join("");
}

export interface RoseSlice {
  item: CategoryAggregate;
  rank: number;
  amountCents: number;
  startAngle: number;
  endAngle: number;
  midAngle: number;
  innerRadius: number;
  outerRadius: number;
  path: string;
  capPath: string;
}

export interface RoseGeometryOptions {
  innerRadius: number;
  maxRadius: number;
  minOuterRadius?: number;
  innerTuck?: number;
}

export interface RoseCallout {
  slice: RoseSlice;
  side: -1 | 1;
  anchorX: number;
  anchorY: number;
  labelX: number;
  labelY: number;
  points: string;
  nameText: string;
  pctText: string;
}

export interface RoseCalloutOptions {
  cx: number;
  cy: number;
  maxRadius: number;
  height: number;
  railOffset: number;
  haloOffset?: number;
  minGap?: number;
  topPadding?: number;
  bottomPadding?: number;
  compact?: boolean;
  maxNameChars?: number;
  activeCategoryId?: number | null;
}

function roundCoord(value: number): string {
  return String(Math.round(value * 100) / 100);
}

const ringSectorArc = d3Arc<DefaultArcObject>().digits(2);
const equalAnglePie = d3Pie<PositiveCategoryRow>().value(() => 1).sort(null);

/**
 * Origin-centered SVG path for an annular sector clockwise from 12 o'clock (angle 0 = top),
 * delegated to d3-shape `arc()` (handles full 360-degree single-category annulus cleanly).
 */
export function describeRingSectorPath(
  innerRadius: number,
  outerRadius: number,
  startAngle: number,
  endAngle: number
): string {
  return ringSectorArc({ innerRadius, outerRadius, startAngle, endAngle }) ?? "";
}

/**
 * Origin-centered open SVG arc path clockwise from 12 o'clock (angle 0 = top),
 * used for crisp outer petal caps via d3-path.
 */
export function describeArcPath(
  radius: number,
  startAngle: number,
  endAngle: number
): string {
  const p = pathRound(2);
  p.arc(0, 0, radius, startAngle - Math.PI / 2, endAngle - Math.PI / 2);
  return p.toString();
}

/**
 * Nightingale Rose (polar area) geometry: equal-angle wedges sorted descending clockwise
 * from 12 o'clock, with petal area proportional to category spending amount.
 * Returned SVG paths are origin-centered for placement inside `<g transform="translate(cx, cy)">`.
 */
export function buildRoseSlices(
  items: CategoryAggregate[],
  options: RoseGeometryOptions
): RoseSlice[] {
  const positive = sortPositiveCategories(items);
  if (positive.length === 0) return [];

  const { innerRadius, maxRadius } = options;
  const minOuter = options.minOuterRadius ?? innerRadius + 8;
  const drawInner = Math.max(0, innerRadius - (options.innerTuck ?? 0));
  const maxCents = positive[0].amountCents;

  // Area of an annular sector is proportional to (r_out^2 - r_in^2), so map amount linearly in r^2 space.
  const radiusSqScale = scaleLinear()
    .domain([0, maxCents])
    .range([innerRadius * innerRadius, maxRadius * maxRadius])
    .clamp(true);

  const isFull = positive.length === 1;

  return equalAnglePie(positive).map((arcDatum, index) => {
    const { startAngle, endAngle, data } = arcDatum;
    const step = endAngle - startAngle;
    const midAngle = startAngle + step / 2;
    const outerRadius = Math.max(minOuter, Math.sqrt(radiusSqScale(data.amountCents)));
    const capRadius = Math.max(innerRadius + 1, outerRadius - 0.75);
    const capInset = isFull ? 0 : Math.min(step * 0.12, 0.75 / Math.max(capRadius, 1));

    return {
      item: data.item,
      rank: index + 1,
      amountCents: data.amountCents,
      startAngle,
      endAngle,
      midAngle,
      innerRadius,
      outerRadius,
      path: describeRingSectorPath(drawInner, outerRadius, startAngle, endAngle),
      capPath: describeArcPath(capRadius, startAngle + capInset, endAngle - capInset)
    };
  });
}

function truncateRoseName(name: string, maxChars: number): string {
  const chars = Array.from(name.trim());
  if (chars.length <= maxChars) return chars.join("");
  return `${chars.slice(0, Math.max(1, maxChars - 1)).join("")}…`;
}

function formatRosePercent(percentage: string, compact: boolean): string {
  if (!compact) return `${percentage}%`;
  const val = decimalToNumber(percentage);
  if (!Number.isFinite(val)) return `${percentage}%`;
  if (val >= 10) return `${Math.round(val)}%`;
  if (val >= 0.1) return `${val.toFixed(1)}%`;
  return val > 0 ? "<0.1%" : "0%";
}

/**
 * Lay out left/right editorial callout labels with radial-then-horizontal leader lines
 * and vertical collision relaxation so labels stay inside bounds without overlapping.
 */
export function buildRoseCallouts(
  slices: RoseSlice[],
  options: RoseCalloutOptions
): RoseCallout[] {
  if (slices.length === 0) return [];

  const {
    cx,
    cy,
    maxRadius,
    height,
    railOffset,
    haloOffset = 10,
    minGap = 19,
    topPadding = 16,
    bottomPadding = 16,
    compact = false,
    maxNameChars = compact ? 4 : 5,
    activeCategoryId = null
  } = options;

  const topBound = topPadding;
  const bottomBound = Math.max(topBound, height - bottomPadding);
  const usableHeight = Math.max(0, bottomBound - topBound);
  const maxPerSide = Math.max(1, Math.floor(usableHeight / minGap) + 1);
  const haloR = maxRadius + haloOffset;
  const landingOffset = Math.max(haloOffset + 2, railOffset - 9);

  interface Candidate {
    slice: RoseSlice;
    side: -1 | 1;
    anchorX: number;
    anchorY: number;
    haloX: number;
    haloY: number;
    directToRail: boolean;
  }

  const right: Candidate[] = [];
  const left: Candidate[] = [];

  for (const slice of slices) {
    const angle = slices.length === 1 ? Math.PI / 3 : slice.midAngle;
    const side: -1 | 1 = angle < Math.PI - 1e-6 ? 1 : -1;
    const svgAngle = angle - Math.PI / 2;
    const cos = Math.cos(svgAngle);
    const sin = Math.sin(svgAngle);
    const anchorR = Math.max(slice.outerRadius + 5.5, slice.outerRadius * 1.028 + 2);
    // Avoid a tiny jagged micro-elbow when a full-radius petal already reaches the halo ring.
    const directToRail = haloR - anchorR < 5;
    const elbowR = directToRail ? anchorR : haloR;
    const entry: Candidate = {
      slice,
      side,
      anchorX: cx + anchorR * cos,
      anchorY: cy + anchorR * sin,
      haloX: cx + elbowR * cos,
      haloY: cy + elbowR * sin,
      directToRail
    };
    if (side === 1) right.push(entry);
    else left.push(entry);
  }

  function layoutSide(entries: Candidate[], side: -1 | 1): RoseCallout[] {
    if (entries.length === 0) return [];

    // When vertical space is tight, keep the largest spending categories plus any active selection.
    let chosen = entries;
    if (entries.length > maxPerSide) {
      const byPriority = [...entries].sort((a, b) => {
        const aActive = a.slice.item.categoryId === activeCategoryId ? 0 : 1;
        const bActive = b.slice.item.categoryId === activeCategoryId ? 0 : 1;
        return aActive - bActive || a.slice.rank - b.slice.rank;
      });
      chosen = byPriority.slice(0, maxPerSide);
    }

    const sorted = [...chosen].sort((a, b) => a.haloY - b.haloY || a.slice.rank - b.slice.rank);
    const ys = relaxVerticalPositions(
      sorted.map((entry) => entry.haloY),
      minGap,
      topBound,
      bottomBound
    );

    const railX = cx + side * (maxRadius + railOffset);
    const landingX = cx + side * (maxRadius + landingOffset);

    return sorted.map((entry, idx) => {
      const labelY = ys[idx];
      const moved = Math.abs(labelY - entry.haloY) > 1;
      const pts: [number, number][] = [[entry.anchorX, entry.anchorY]];
      if (!entry.directToRail) {
        pts.push([entry.haloX, entry.haloY]);
      }
      if (moved) {
        pts.push([landingX, labelY]);
      }
      pts.push([railX, labelY]);

      return {
        slice: entry.slice,
        side,
        anchorX: entry.anchorX,
        anchorY: entry.anchorY,
        labelX: railX + side * 5,
        labelY,
        points: pts.map(([x, y]) => `${roundCoord(x)},${roundCoord(y)}`).join(" "),
        nameText: truncateRoseName(entry.slice.item.name, maxNameChars),
        pctText: formatRosePercent(entry.slice.item.percentage, compact)
      };
    });
  }

  return [...layoutSide(right, 1), ...layoutSide(left, -1)];
}

export interface TreemapTile {
  item: CategoryAggregate;
  rank: number;
  amountCents: number;
  share: number;
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface TreemapOptions {
  width: number;
  height: number;
}

interface RankedCategoryLeaf extends PositiveCategoryRow {
  rank: number;
}

type TreemapNodeDatum = { children: RankedCategoryLeaf[] } | RankedCategoryLeaf;

/**
 * Squarified treemap layout via d3-hierarchy (`treemapSquarify`): packs descending
 * categories edge-to-edge inside [0, width] × [0, height] with tile area proportional
 * to spending.
 */
export function buildTreemapTiles(
  items: CategoryAggregate[],
  options: TreemapOptions
): TreemapTile[] {
  const { width, height } = options;
  if (!Number.isFinite(width) || !Number.isFinite(height) || width <= 0 || height <= 0) {
    return [];
  }

  const positive: RankedCategoryLeaf[] = sortPositiveCategories(items).map((row, index) => ({
    ...row,
    rank: index + 1
  }));
  if (positive.length === 0) return [];

  const totalCents = positive.reduce((sum, row) => sum + row.amountCents, 0);
  if (totalCents <= 0) return [];

  const root = hierarchy<TreemapNodeDatum>({ children: positive }).sum((d) =>
    "amountCents" in d ? d.amountCents : 0
  );

  const layout = d3Treemap<TreemapNodeDatum>()
    .tile(treemapSquarify)
    .size([width, height])
    .round(false);

  return layout(root)
    .leaves()
    .map((leaf) => {
      const data = leaf.data as RankedCategoryLeaf;
      return {
        item: data.item,
        rank: data.rank,
        amountCents: data.amountCents,
        share: data.amountCents / totalCents,
        x: leaf.x0,
        y: leaf.y0,
        width: leaf.x1 - leaf.x0,
        height: leaf.y1 - leaf.y0
      };
    });
}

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
