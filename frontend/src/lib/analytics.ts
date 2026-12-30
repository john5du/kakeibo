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
  const positive = items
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
  if (!Number.isFinite(maxAmount) || maxAmount <= 0) {
    return { step: 1, count: targetSteps, max: targetSteps, ticks: Array.from({ length: targetSteps + 1 }, (_, i) => i) };
  }
  const range = Math.max(maxAmount, 0.04);
  const unit = 10 ** Math.floor(Math.log10(range / targetSteps));
  const rawStep = range / (targetSteps * unit);
  const mult = rawStep <= 1 ? 1 : rawStep <= 2 ? 2 : rawStep <= 2.5 ? 2.5 : rawStep <= 5 ? 5 : 10;
  const step = mult * unit;
  const count = Math.max(1, Math.ceil(maxAmount / step));
  const ticks = Array.from({ length: count + 1 }, (_, i) => Number((i * step).toPrecision(12)));
  return { step, count, max: ticks[ticks.length - 1], ticks };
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
  cx: number;
  cy: number;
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

/**
 * Build an SVG path for an annular sector clockwise from 12 o'clock (angle 0 = top).
 * Handles the full 360-degree single-category annulus without degenerate zero-length arcs.
 */
export function describeRingSectorPath(
  cx: number,
  cy: number,
  innerRadius: number,
  outerRadius: number,
  startAngle: number,
  endAngle: number
): string {
  const sweep = endAngle - startAngle;
  const rOut = roundCoord(outerRadius);
  const rIn = roundCoord(innerRadius);

  if (sweep >= Math.PI * 2 - 1e-6) {
    const cxS = roundCoord(cx);
    const outTop = roundCoord(cy - outerRadius);
    const outBot = roundCoord(cy + outerRadius);
    const inTop = roundCoord(cy - innerRadius);
    const inBot = roundCoord(cy + innerRadius);
    return [
      `M ${cxS} ${outTop}`,
      `A ${rOut} ${rOut} 0 1 1 ${cxS} ${outBot}`,
      `A ${rOut} ${rOut} 0 1 1 ${cxS} ${outTop} Z`,
      `M ${cxS} ${inTop}`,
      `A ${rIn} ${rIn} 0 1 0 ${cxS} ${inBot}`,
      `A ${rIn} ${rIn} 0 1 0 ${cxS} ${inTop} Z`
    ].join(" ");
  }

  const a0 = startAngle - Math.PI / 2;
  const a1 = endAngle - Math.PI / 2;
  const largeArc = sweep > Math.PI ? 1 : 0;

  const ox0 = roundCoord(cx + outerRadius * Math.cos(a0));
  const oy0 = roundCoord(cy + outerRadius * Math.sin(a0));
  const ox1 = roundCoord(cx + outerRadius * Math.cos(a1));
  const oy1 = roundCoord(cy + outerRadius * Math.sin(a1));
  const ix1 = roundCoord(cx + innerRadius * Math.cos(a1));
  const iy1 = roundCoord(cy + innerRadius * Math.sin(a1));
  const ix0 = roundCoord(cx + innerRadius * Math.cos(a0));
  const iy0 = roundCoord(cy + innerRadius * Math.sin(a0));

  return [
    `M ${ox0} ${oy0}`,
    `A ${rOut} ${rOut} 0 ${largeArc} 1 ${ox1} ${oy1}`,
    `L ${ix1} ${iy1}`,
    `A ${rIn} ${rIn} 0 ${largeArc} 0 ${ix0} ${iy0}`,
    "Z"
  ].join(" ");
}

/**
 * Build an SVG arc path clockwise from 12 o'clock (angle 0 = top), used for crisp outer petal caps.
 */
export function describeArcPath(
  cx: number,
  cy: number,
  radius: number,
  startAngle: number,
  endAngle: number
): string {
  const sweep = endAngle - startAngle;
  const rS = roundCoord(radius);

  if (sweep >= Math.PI * 2 - 1e-6) {
    const cxS = roundCoord(cx);
    const top = roundCoord(cy - radius);
    const bot = roundCoord(cy + radius);
    return `M ${cxS} ${top} A ${rS} ${rS} 0 1 1 ${cxS} ${bot} A ${rS} ${rS} 0 1 1 ${cxS} ${top}`;
  }

  const a0 = startAngle - Math.PI / 2;
  const a1 = endAngle - Math.PI / 2;
  const largeArc = sweep > Math.PI ? 1 : 0;
  const x0 = roundCoord(cx + radius * Math.cos(a0));
  const y0 = roundCoord(cy + radius * Math.sin(a0));
  const x1 = roundCoord(cx + radius * Math.cos(a1));
  const y1 = roundCoord(cy + radius * Math.sin(a1));
  return `M ${x0} ${y0} A ${rS} ${rS} 0 ${largeArc} 1 ${x1} ${y1}`;
}

/**
 * Nightingale Rose (polar area) geometry: equal-angle wedges sorted descending clockwise
 * from 12 o'clock, with petal area proportional to category spending amount.
 */
export function buildRoseSlices(
  items: CategoryAggregate[],
  options: RoseGeometryOptions
): RoseSlice[] {
  const positive = items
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

  if (positive.length === 0) return [];

  const { cx, cy, innerRadius, maxRadius } = options;
  const minOuter = options.minOuterRadius ?? innerRadius + 8;
  const drawInner = Math.max(0, innerRadius - (options.innerTuck ?? 0));
  const maxCents = positive[0].amountCents;
  const innerSq = innerRadius * innerRadius;
  const areaSpan = Math.max(0, maxRadius * maxRadius - innerSq);
  const step = (Math.PI * 2) / positive.length;

  return positive.map((row, index) => {
    const startAngle = index * step;
    const endAngle = (index + 1) * step;
    const midAngle = startAngle + step / 2;
    const ratio = maxCents > 0 ? row.amountCents / maxCents : 0;
    const rawOuter = Math.sqrt(innerSq + ratio * areaSpan);
    const outerRadius = Math.max(minOuter, Math.min(maxRadius, rawOuter));
    const capRadius = Math.max(innerRadius + 1, outerRadius - 0.75);
    const isFull = positive.length === 1;
    const capInset = isFull ? 0 : Math.min(step * 0.12, 0.75 / Math.max(capRadius, 1));

    return {
      item: row.item,
      rank: index + 1,
      amountCents: row.amountCents,
      startAngle,
      endAngle,
      midAngle,
      innerRadius,
      outerRadius,
      path: describeRingSectorPath(cx, cy, drawInner, outerRadius, startAngle, endAngle),
      capPath: describeArcPath(cx, cy, capRadius, startAngle + capInset, endAngle - capInset)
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
    const ys = sorted.map((entry) => Math.max(topBound, Math.min(bottomBound, entry.haloY)));

    for (let i = 1; i < ys.length; i++) {
      if (ys[i] < ys[i - 1] + minGap) {
        ys[i] = ys[i - 1] + minGap;
      }
    }
    if (ys[ys.length - 1] > bottomBound) {
      ys[ys.length - 1] = bottomBound;
      for (let i = ys.length - 2; i >= 0; i--) {
        if (ys[i] > ys[i + 1] - minGap) {
          ys[i] = ys[i + 1] - minGap;
        }
      }
    }
    if (ys[0] < topBound) {
      ys[0] = topBound;
      for (let i = 1; i < ys.length; i++) {
        ys[i] = Math.max(ys[i], ys[i - 1] + minGap);
      }
    }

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

function worstAspectRatio(rowAreas: number[], side: number): number {
  if (rowAreas.length === 0 || side <= 0) return Number.POSITIVE_INFINITY;
  let sum = 0;
  let maxA = 0;
  let minA = Number.POSITIVE_INFINITY;
  for (const area of rowAreas) {
    sum += area;
    if (area > maxA) maxA = area;
    if (area < minA) minA = area;
  }
  if (sum <= 0 || minA <= 0) return Number.POSITIVE_INFINITY;
  const s2 = side * side;
  const sum2 = sum * sum;
  return Math.max((s2 * maxA) / sum2, sum2 / (s2 * minA));
}

/**
 * Squarified treemap layout (Bruls–Huizing–van Wijk): packs descending categories
 * edge-to-edge inside [0, width] × [0, height] with tile area proportional to spending
 * while minimizing aspect ratios along the shorter remaining side.
 */
export function buildTreemapTiles(
  items: CategoryAggregate[],
  options: TreemapOptions
): TreemapTile[] {
  const { width, height } = options;
  if (!Number.isFinite(width) || !Number.isFinite(height) || width <= 0 || height <= 0) {
    return [];
  }

  const positive = items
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

  if (positive.length === 0) return [];

  const totalCents = positive.reduce((sum, row) => sum + row.amountCents, 0);
  if (totalCents <= 0) return [];

  const tiles: TreemapTile[] = [];
  let rx = 0;
  let ry = 0;
  let rw = width;
  let rh = height;
  let remCents = totalCents;
  let cursor = 0;

  while (cursor < positive.length) {
    const remaining = positive.length - cursor;
    if (remaining === 1) {
      const row = positive[cursor];
      tiles.push({
        item: row.item,
        rank: cursor + 1,
        amountCents: row.amountCents,
        share: row.amountCents / totalCents,
        x: rx,
        y: ry,
        width: rw,
        height: rh
      });
      break;
    }

    const verticalStrip = rw >= rh;
    const shortSide = Math.min(rw, rh);
    const areaScale = (rw * rh) / remCents;

    let end = cursor + 1;
    const stripAreas = [positive[cursor].amountCents * areaScale];
    let bestWorst = worstAspectRatio(stripAreas, shortSide);

    while (end < positive.length) {
      const nextArea = positive[end].amountCents * areaScale;
      stripAreas.push(nextArea);
      const candidateWorst = worstAspectRatio(stripAreas, shortSide);
      if (candidateWorst <= bestWorst) {
        bestWorst = candidateWorst;
        end++;
      } else {
        stripAreas.pop();
        break;
      }
    }

    let stripCents = 0;
    for (let i = cursor; i < end; i++) {
      stripCents += positive[i].amountCents;
    }
    const isLastStrip = end === positive.length;

    if (verticalStrip) {
      const stripW = isLastStrip ? rw : (stripCents / remCents) * rw;
      let y = ry;
      for (let i = cursor; i < end; i++) {
        const row = positive[i];
        const isLastInStrip = i === end - 1;
        const h = isLastInStrip ? ry + rh - y : (row.amountCents / stripCents) * rh;
        tiles.push({
          item: row.item,
          rank: i + 1,
          amountCents: row.amountCents,
          share: row.amountCents / totalCents,
          x: rx,
          y,
          width: stripW,
          height: h
        });
        y += h;
      }
      rx += stripW;
      rw -= stripW;
    } else {
      const stripH = isLastStrip ? rh : (stripCents / remCents) * rh;
      let x = rx;
      for (let i = cursor; i < end; i++) {
        const row = positive[i];
        const isLastInStrip = i === end - 1;
        const w = isLastInStrip ? rx + rw - x : (row.amountCents / stripCents) * rw;
        tiles.push({
          item: row.item,
          rank: i + 1,
          amountCents: row.amountCents,
          share: row.amountCents / totalCents,
          x,
          y: ry,
          width: w,
          height: stripH
        });
        x += w;
      }
      ry += stripH;
      rh -= stripH;
    }

    remCents -= stripCents;
    cursor = end;
  }

  return tiles;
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
