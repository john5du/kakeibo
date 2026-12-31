import {
  sankey as d3Sankey,
  type SankeyGraph,
  type SankeyLayout,
  type SankeyLinkMinimal,
  type SankeyNodeMinimal
} from "d3-sankey";
import { area as d3Area, curveBumpX } from "d3-shape";
import { relaxVerticalPositions } from "@/lib/analytics";
import type {
  FlowGraph,
  FlowHighlight,
  FlowLayout,
  FlowLink,
  FlowNode,
  FlowSelection,
  LayoutLink,
  LayoutNode
} from "@/components/kakeibo/offramp/offramp-flow-types";

interface SankeyFlowNode extends SankeyNodeMinimal<SankeyFlowNode, SankeyFlowLink> {
  flow: FlowNode;
}

interface SankeyFlowLink extends SankeyLinkMinimal<SankeyFlowNode, SankeyFlowLink> {
  flow: FlowLink;
  value: number;
}

type ColumnNodes = [SankeyFlowNode[], SankeyFlowNode[], SankeyFlowNode[], SankeyFlowNode[]];

interface HorizontalMetrics {
  leftMargin: number;
  rightMargin: number;
  columnX: [number, number, number, number];
  columnHeaderX: [number, number, number, number];
  columnHeaderAnchor: ["end" | "middle" | "start", "middle", "start", "start"];
}

interface LabelPlacementMeta {
  labelX: number;
  labelY: number;
  labelAnchor: "start" | "middle" | "end";
  labelSide: "left" | "right" | "top";
  showSubline: boolean;
  leaderLine: { x1: number; y1: number; x2: number; y2: number } | null;
}

interface PlacedColumnsResult {
  poolNode: SankeyFlowNode | undefined;
  col2IdealLabels: number[];
  col2RelaxedLabels: number[];
  col2ShowSubline: boolean;
  maxNodeBottom: number;
}

const ribbonArea = d3Area<[number, number, number]>()
  .x((d) => d[0])
  .y0((d) => d[1])
  .y1((d) => d[2])
  .curve(curveBumpX)
  .digits(1);

function computeHorizontalMetrics(width: number, nodeWidth: number): HorizontalMetrics {
  // Generous outer margins for crisp Col 0 (left) & Col 3 (right) labels
  const leftMargin = Math.min(148, Math.max(124, Math.round(width * 0.148)));
  const rightMargin = Math.min(188, Math.max(152, Math.round(width * 0.198)));
  const span = Math.max(320, width - leftMargin - rightMargin - nodeWidth);

  const col0X = leftMargin;
  const col1X = Math.round(leftMargin + span * 0.25);
  const col2X = Math.round(leftMargin + span * 0.56);
  const col3X = Math.round(leftMargin + span);
  const columnX: [number, number, number, number] = [col0X, col1X, col2X, col3X];

  const columnHeaderX: [number, number, number, number] = [
    col0X - 10,
    col1X + nodeWidth / 2,
    col2X + nodeWidth + 9,
    col3X + nodeWidth + 10
  ];
  const columnHeaderAnchor: ["end", "middle", "start", "start"] = ["end", "middle", "start", "start"];

  return { leftMargin, rightMargin, columnX, columnHeaderX, columnHeaderAnchor };
}

function buildSankeyGraph(
  graph: FlowGraph,
  params: {
    leftMargin: number;
    rightMargin: number;
    width: number;
    topY: number;
    baseBodyHeight: number;
    nodeWidth: number;
    nodeGap: number;
  }
): {
  sankeyGen: SankeyLayout<SankeyGraph<SankeyFlowNode, SankeyFlowLink>, SankeyFlowNode, SankeyFlowLink>;
  sankeyGraph: SankeyGraph<SankeyFlowNode, SankeyFlowLink>;
  colNodes: ColumnNodes;
} {
  // Delegate Sankey graph incidence, unified vertical scaling, and link port ordering to d3-sankey.
  const nodeOrder = new Map(graph.nodes.map((n, idx) => [n.id, idx]));
  const sankeyGen = d3Sankey<SankeyFlowNode, SankeyFlowLink>()
    .nodeId((d) => d.flow.id)
    .nodeWidth(params.nodeWidth)
    .nodePadding(params.nodeGap)
    .nodeAlign((d) => d.flow.column)
    .nodeSort(null)
    .linkSort((a, b) => {
      if (a.flow.isSkipColumn !== b.flow.isSkipColumn) return a.flow.isSkipColumn ? 1 : -1;
      const aSrc = nodeOrder.get(a.flow.sourceId) ?? 0;
      const bSrc = nodeOrder.get(b.flow.sourceId) ?? 0;
      const aTgt = nodeOrder.get(a.flow.targetId) ?? 0;
      const bTgt = nodeOrder.get(b.flow.targetId) ?? 0;
      return aSrc !== bSrc ? aSrc - bSrc : aTgt - bTgt;
    })
    .iterations(0)
    .extent([
      [params.leftMargin, params.topY],
      [params.width - params.rightMargin, params.topY + params.baseBodyHeight]
    ]);

  const sankeyGraph = sankeyGen({
    nodes: graph.nodes.map((flow) => ({ flow })),
    links: graph.links.map((flow) => ({
      source: flow.sourceId,
      target: flow.targetId,
      value: flow.costCents,
      flow
    }))
  });

  const colNodes: ColumnNodes = [[], [], [], []];
  for (const sn of sankeyGraph.nodes) {
    colNodes[sn.flow.column].push(sn);
  }

  return { sankeyGen, sankeyGraph, colNodes };
}

function placeAllColumns(
  colNodes: ColumnNodes,
  sankeyGraph: SankeyGraph<SankeyFlowNode, SankeyFlowLink>,
  sankeyGen: SankeyLayout<SankeyGraph<SankeyFlowNode, SankeyFlowLink>, SankeyFlowNode, SankeyFlowLink>,
  params: {
    columnX: [number, number, number, number];
    topY: number;
    nodeWidth: number;
    nodeGap: number;
    holdingSepGap: number;
    minNodeH: number;
    hasSkipHolding: boolean;
    skipTargetIds: Set<string>;
  }
): PlacedColumnsResult {
  const [col0, col1, col2, col3] = colNodes;
  const [col0X, col1X, col2X, col3X] = params.columnX;
  const { topY, nodeWidth, nodeGap, holdingSepGap, minNodeH, hasSkipHolding, skipTargetIds } = params;

  const barHeight = (sn: SankeyFlowNode) => Math.max(minNodeH, (sn.y1 ?? 0) - (sn.y0 ?? 0));
  const placeNode = (sn: SankeyFlowNode, x: number, y0: number, height: number) => {
    sn.x0 = x;
    sn.x1 = x + nodeWidth;
    sn.y0 = y0;
    sn.y1 = y0 + height;
  };

  // Place Col 2 (routes) starting at topY & relax Col 2 labels first
  let cursorY = topY;
  for (let i = 0; i < col2.length; i++) {
    const h = barHeight(col2[i]);
    placeNode(col2[i], col2X, cursorY, h);
    cursorY += h + (i < col2.length - 1 ? nodeGap : 0);
  }
  const col2BottomY = col2.length > 0 ? cursorY : topY;

  const col2LabelSpacing = col2.length <= 6 ? 32 : 24;
  const col2ShowSubline = col2.length <= 8;
  const col2IdealLabels = col2.map((sn) => ((sn.y0 ?? topY) + (sn.y1 ?? topY)) / 2);
  const col2MaxLabelBound = Math.max(
    col2BottomY + 6,
    topY + 6 + Math.max(0, col2.length - 1) * col2LabelSpacing
  );
  const col2RelaxedLabels = relaxVerticalPositions(
    col2IdealLabels,
    col2LabelSpacing,
    topY + 6,
    col2MaxLabelBound
  );
  const col2LabelBottomY =
    col2RelaxedLabels.length > 0
      ? col2RelaxedLabels[col2RelaxedLabels.length - 1] + (col2ShowSubline ? 16 : 8)
      : topY;
  const col2VisualBottomY = col2.length > 0 ? Math.max(col2BottomY, col2LabelBottomY) : topY;

  // Place Col 1 (unified USDT pool), keeping skip-column holding outlets strictly below Col 2 bars and labels
  const poolNode = col1[0];
  let poolY0 = topY;
  let poolH = 0;
  if (poolNode) {
    poolH = barHeight(poolNode);
    const routeOutCents = col2.reduce((sum, sn) => sum + sn.flow.costCents, 0);
    if (hasSkipHolding && col2.length > 0 && poolNode.flow.costCents > 0) {
      const routeOutPortionH = poolH * (routeOutCents / poolNode.flow.costCents);
      poolY0 = Math.max(topY, col2VisualBottomY + 2 - routeOutPortionH);
    } else if (col2.length > 0) {
      const col2Span = col2BottomY - topY;
      poolY0 = topY + Math.max(0, (col2Span - poolH) / 2);
    }
    placeNode(poolNode, col1X, poolY0, poolH);
  }

  // Place Col 0 (buy inflows), centered vertically around Col 1
  const col0Heights = col0.map(barHeight);
  const col0TotalH =
    col0Heights.reduce((sum, h) => sum + h, 0) + Math.max(0, col0.length - 1) * nodeGap;
  let y0Cursor = Math.max(topY, poolY0 + (poolH - col0TotalH) / 2);
  for (let i = 0; i < col0.length; i++) {
    const h = col0Heights[i];
    placeNode(col0[i], col0X, y0Cursor, h);
    y0Cursor += h + (i < col0.length - 1 ? nodeGap : 0);
  }

  // Place Col 3 (destinations + unclosed holdings), pushing skip-column holding targets below Col 2
  let y3Cursor = topY;
  let prevWasHolding = false;
  for (let i = 0; i < col3.length; i++) {
    const sn = col3[i];
    const h = barHeight(sn);
    if (i > 0) {
      y3Cursor += sn.flow.isHolding && !prevWasHolding ? holdingSepGap : nodeGap;
    }
    if (skipTargetIds.has(sn.flow.id) && col2.length > 0) {
      y3Cursor = Math.max(y3Cursor, col2VisualBottomY + holdingSepGap);
    }
    placeNode(sn, col3X, y3Cursor, h);
    y3Cursor += h;
    prevWasHolding = sn.flow.isHolding;
  }

  // Recompute d3-sankey link port centers (`y0`, `y1`) against adjusted node coordinates
  sankeyGen.update(sankeyGraph);

  const maxNodeBottom = Math.max(
    topY + 120,
    ...sankeyGraph.nodes.map((sn) => sn.y1 ?? topY)
  );

  return {
    poolNode,
    col2IdealLabels,
    col2RelaxedLabels,
    col2ShowSubline,
    maxNodeBottom
  };
}

function computeLabelMetadata(
  colNodes: ColumnNodes,
  params: {
    columnX: [number, number, number, number];
    headerY: number;
    topY: number;
    nodeWidth: number;
    contentBottomBound: number;
    placed: PlacedColumnsResult;
  }
): Map<string, LabelPlacementMeta> {
  const [col0, , col2, col3] = colNodes;
  const [col0X, col1X, col2X, col3X] = params.columnX;
  const { headerY, topY, nodeWidth, contentBottomBound, placed } = params;

  const labelSlotForCol = (count: number): { spacing: number; showSubline: boolean } => {
    const available = contentBottomBound - (topY - 8);
    if (count <= 1 || available / count >= 34) {
      return { spacing: 32, showSubline: true };
    }
    if (available / count >= 25) {
      return { spacing: 26, showSubline: true };
    }
    return { spacing: 18, showSubline: false };
  };

  const labelMeta = new Map<string, LabelPlacementMeta>();

  // Col 0: labels to the left
  {
    const { spacing, showSubline } = labelSlotForCol(col0.length);
    const ideal = col0.map((sn) => ((sn.y0 ?? topY) + (sn.y1 ?? topY)) / 2);
    const relaxed = relaxVerticalPositions(ideal, spacing, topY + 6, contentBottomBound);
    col0.forEach((sn, idx) => {
      const x = sn.x0 ?? col0X;
      const mid = ideal[idx];
      const ly = relaxed[idx];
      labelMeta.set(sn.flow.id, {
        labelX: x - 10,
        labelY: ly,
        labelAnchor: "end",
        labelSide: "left",
        showSubline,
        leaderLine: Math.abs(ly - mid) > 6 ? { x1: x - 2, y1: mid, x2: x - 8, y2: ly } : null
      });
    });
  }

  // Col 1: single hub node -> label centered cleanly right above the bar
  if (placed.poolNode) {
    labelMeta.set(placed.poolNode.flow.id, {
      labelX: (placed.poolNode.x0 ?? col1X) + nodeWidth / 2,
      labelY: Math.max(headerY + 20, (placed.poolNode.y0 ?? topY) - 10),
      labelAnchor: "middle",
      labelSide: "top",
      showSubline: false,
      leaderLine: null
    });
  }

  // Col 2: reuse pre-relaxed labels so skip-column clearance matches label placement
  col2.forEach((sn, idx) => {
    const x1 = sn.x1 ?? col2X + nodeWidth;
    const mid = placed.col2IdealLabels[idx];
    const ly = placed.col2RelaxedLabels[idx];
    labelMeta.set(sn.flow.id, {
      labelX: x1 + 9,
      labelY: ly,
      labelAnchor: "start",
      labelSide: "right",
      showSubline: placed.col2ShowSubline,
      leaderLine: Math.abs(ly - mid) > 6 ? { x1: x1 + 2, y1: mid, x2: x1 + 7, y2: ly } : null
    });
  });

  // Col 3: labels to the right in dedicated right margin
  {
    const { spacing, showSubline } = labelSlotForCol(col3.length);
    const ideal = col3.map((sn) => ((sn.y0 ?? topY) + (sn.y1 ?? topY)) / 2);
    const relaxed = relaxVerticalPositions(ideal, spacing, topY + 6, contentBottomBound);
    col3.forEach((sn, idx) => {
      const x1 = sn.x1 ?? col3X + nodeWidth;
      const mid = ideal[idx];
      const ly = relaxed[idx];
      labelMeta.set(sn.flow.id, {
        labelX: x1 + 10,
        labelY: ly,
        labelAnchor: "start",
        labelSide: "right",
        showSubline,
        leaderLine: Math.abs(ly - mid) > 6 ? { x1: x1 + 2, y1: mid, x2: x1 + 8, y2: ly } : null
      });
    });
  }

  return labelMeta;
}

function buildLayoutLinks(
  sankeyLinks: SankeyFlowLink[],
  topY: number,
  nodeWidth: number
): LayoutLink[] {
  // Scale d3-sankey port offsets linearly when a tiny node's bar height was clamped up to minNodeH
  const portRange = (node: SankeyFlowNode, link: SankeyFlowLink, side: "source" | "target") => {
    const y0 = node.y0 ?? topY;
    const nodeH = (node.y1 ?? y0) - y0;
    const siblings = (side === "source" ? node.sourceLinks : node.targetLinks) ?? [];
    const totalW = siblings.reduce((sum, l) => sum + (l.width ?? 0), 0);
    const center = (side === "source" ? link.y0 : link.y1) ?? y0;
    const half = (link.width ?? 0) / 2;
    const rawStart = center - half;
    const rawEnd = center + half;
    if (totalW <= 0 || Math.abs(nodeH - totalW) < 0.01) {
      return { y0: rawStart, y1: rawEnd };
    }
    const factor = nodeH / totalW;
    return {
      y0: y0 + (rawStart - y0) * factor,
      y1: y0 + (rawEnd - y0) * factor
    };
  };

  return sankeyLinks.map((sl) => {
    const src = sl.source as SankeyFlowNode;
    const tgt = sl.target as SankeyFlowNode;
    const ss = portRange(src, sl, "source");
    const ts = portRange(tgt, sl, "target");
    const sx = src.x1 ?? (src.x0 ?? 0) + nodeWidth;
    const tx = tgt.x0 ?? 0;

    return {
      link: sl.flow,
      path: ribbonArea([
        [sx, ss.y0, ss.y1],
        [tx, ts.y0, ts.y1]
      ]) ?? "",
      sourceColumn: src.flow.column,
      sy0: ss.y0,
      ty0: ts.y0
    };
  });
}

/**
 * Compute pixel-accurate Sankey geometry via d3-sankey + d3-shape (`area` + `curveBumpX`),
 * preserving domain layout invariants:
 *   - Unified cost-to-pixel vertical scale from d3-sankey across all 4 columns
 *   - Minimum visible bar height (`minNodeH`) and holding separation gap
 *   - Guaranteed non-overlapping skip-column holding ribbon (Col 1 -> Col 3)
 *   - Non-overlapping collision-relaxed labels with delicate leader ticks
 */
export function layoutOfframpFlow(
  graph: FlowGraph,
  options: { width: number }
): FlowLayout {
  const width = Math.max(680, Math.round(options.width));
  const nodeWidth = 10;
  const headerY = 18;
  const topY = 56;
  const bottomPad = 24;
  const nodeGap = 14;
  const holdingSepGap = 18;
  const minNodeH = 4;

  const { leftMargin, rightMargin, columnX, columnHeaderX, columnHeaderAnchor } =
    computeHorizontalMetrics(width, nodeWidth);

  if (graph.nodes.length === 0) {
    return {
      width,
      height: topY + bottomPad,
      columnX,
      columnHeaderX,
      columnHeaderAnchor,
      headerY,
      nodes: [],
      links: []
    };
  }

  const skipLinksFromPool = graph.links.filter(
    (l) => l.sourceId === "pool:usdt" && l.isSkipColumn
  );
  const skipTargetIds = new Set(skipLinksFromPool.map((l) => l.targetId));
  const hasSkipHolding = skipLinksFromPool.length > 0;

  const colCounts: [number, number, number, number] = [0, 0, 0, 0];
  for (const n of graph.nodes) colCounts[n.column]++;
  const maxDenseCount = Math.max(
    colCounts[0],
    colCounts[2] + (hasSkipHolding ? 1 : 0),
    colCounts[3]
  );
  const baseBodyHeight = Math.max(
    230,
    Math.min(420, maxDenseCount * 42 + 48),
    maxDenseCount * (nodeGap + minNodeH) + 140
  );

  const { sankeyGen, sankeyGraph, colNodes } = buildSankeyGraph(graph, {
    leftMargin,
    rightMargin,
    width,
    topY,
    baseBodyHeight,
    nodeWidth,
    nodeGap
  });

  const placed = placeAllColumns(colNodes, sankeyGraph, sankeyGen, {
    columnX,
    topY,
    nodeWidth,
    nodeGap,
    holdingSepGap,
    minNodeH,
    hasSkipHolding,
    skipTargetIds
  });

  const contentBottomBound = placed.maxNodeBottom + 10;
  const labelMeta = computeLabelMetadata(colNodes, {
    columnX,
    headerY,
    topY,
    nodeWidth,
    contentBottomBound,
    placed
  });

  let maxLabelBottom = placed.maxNodeBottom;
  const layoutNodes: LayoutNode[] = sankeyGraph.nodes.map((sn) => {
    const x = sn.x0 ?? 0;
    const y0 = sn.y0 ?? topY;
    const y1 = sn.y1 ?? y0;
    const meta = labelMeta.get(sn.flow.id)!;
    const labelBottom = meta.labelY + (meta.showSubline ? 16 : 8);
    if (labelBottom > maxLabelBottom) maxLabelBottom = labelBottom;
    return {
      node: sn.flow,
      x,
      y0,
      y1,
      width: nodeWidth,
      height: y1 - y0,
      ...meta
    };
  });

  const layoutLinks = buildLayoutLinks(sankeyGraph.links, topY, nodeWidth);

  return {
    width,
    height: Math.round(maxLabelBottom + bottomPad),
    columnX,
    columnHeaderX,
    columnHeaderAnchor,
    headerY,
    nodes: layoutNodes,
    links: layoutLinks
  };
}

/**
 * Compute full upstream + downstream connected highlight sets for a selected node or link.
 */
export function computeFlowHighlight(
  graph: FlowGraph,
  selection: FlowSelection | null
): FlowHighlight | null {
  if (!selection) return null;

  const nodeIds = new Set<string>();
  const linkIds = new Set<string>();

  const outAdj = new Map<string, FlowLink[]>();
  const inAdj = new Map<string, FlowLink[]>();
  for (const l of graph.links) {
    const outs = outAdj.get(l.sourceId) ?? [];
    outs.push(l);
    outAdj.set(l.sourceId, outs);

    const ins = inAdj.get(l.targetId) ?? [];
    ins.push(l);
    inAdj.set(l.targetId, ins);
  }

  const walkUpstream = (startId: string) => {
    const stack = [startId];
    const visited = new Set<string>([startId]);
    nodeIds.add(startId);
    while (stack.length > 0) {
      const curr = stack.pop()!;
      for (const l of inAdj.get(curr) ?? []) {
        linkIds.add(l.id);
        if (!visited.has(l.sourceId)) {
          visited.add(l.sourceId);
          nodeIds.add(l.sourceId);
          stack.push(l.sourceId);
        }
      }
    }
  };

  const walkDownstream = (startId: string) => {
    const stack = [startId];
    const visited = new Set<string>([startId]);
    nodeIds.add(startId);
    while (stack.length > 0) {
      const curr = stack.pop()!;
      for (const l of outAdj.get(curr) ?? []) {
        linkIds.add(l.id);
        if (!visited.has(l.targetId)) {
          visited.add(l.targetId);
          nodeIds.add(l.targetId);
          stack.push(l.targetId);
        }
      }
    }
  };

  if (selection.type === "node") {
    if (!graph.nodeById[selection.id]) return null;
    walkUpstream(selection.id);
    walkDownstream(selection.id);
  } else {
    const link = graph.linkById[selection.id];
    if (!link) return null;
    linkIds.add(link.id);
    walkUpstream(link.sourceId);
    walkDownstream(link.targetId);
  }

  return { nodeIds, linkIds };
}
