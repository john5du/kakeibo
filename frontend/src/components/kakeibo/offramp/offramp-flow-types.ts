import type { OfframpTab } from "@/lib/types";

export type FlowColumnIndex = 0 | 1 | 2 | 3;

export type FlowNodeKind =
  | "buy"
  | "pool"
  | "route_direct"
  | "route_batch"
  | "dest_direct"
  | "dest_hkd_spend"
  | "dest_hkd_fx"
  | "dest_direct_cny"
  | "holding_hkd"
  | "holding_transit"
  | "holding_usdt"
  | "unsettled";

export interface FlowNode {
  id: string;
  column: FlowColumnIndex;
  kind: FlowNodeKind;
  label: string;
  groupLabel: string;
  color: string;
  costCents: number;
  sharePct: number;
  realizedCents: number | null;
  realizedCostCents: number | null;
  costDiffCents: number | null;
  costDiffPct: number | null;
  qty: number | null;
  qtyCurrency: string;
  count: number;
  isHolding: boolean;
  targetTab: OfframpTab;
}

export interface FlowLink {
  id: string;
  sourceId: string;
  targetId: string;
  costCents: number;
  shareOfTotalPct: number;
  shareOfSourcePct: number;
  realizedCents: number | null;
  realizedCostCents: number | null;
  costDiffCents: number | null;
  costDiffPct: number | null;
  qty: number | null;
  qtyCurrency: string;
  color: string;
  isSkipColumn: boolean;
}

export interface FlowGraph {
  canRender: boolean;
  buyGranularity: "year" | "quarter" | "month";
  columnTitles: [string, string, string, string];
  totalCostCents: number;
  realizedCostCents: number;
  holdingCostCents: number;
  realizedCostDiffCents: number;
  realizedCostDiffPct: number | null;
  nodes: FlowNode[];
  links: FlowLink[];
  nodeById: Record<string, FlowNode>;
  linkById: Record<string, FlowLink>;
}

export interface LayoutNode {
  node: FlowNode;
  x: number;
  y0: number;
  y1: number;
  width: number;
  height: number;
  labelX: number;
  labelY: number;
  labelAnchor: "start" | "middle" | "end";
  labelSide: "left" | "right" | "top";
  showSubline: boolean;
  leaderLine: { x1: number; y1: number; x2: number; y2: number } | null;
}

export interface LayoutLink {
  link: FlowLink;
  path: string;
  sourceColumn: FlowColumnIndex;
  sy0: number;
  ty0: number;
}

export interface FlowLayout {
  width: number;
  height: number;
  columnX: [number, number, number, number];
  columnHeaderX: [number, number, number, number];
  columnHeaderAnchor: ["end" | "middle" | "start", "middle", "start", "start"];
  headerY: number;
  nodes: LayoutNode[];
  links: LayoutLink[];
}

export interface FlowSelection {
  type: "node" | "link";
  id: string;
}

export interface FlowHighlight {
  nodeIds: Set<string>;
  linkIds: Set<string>;
}
