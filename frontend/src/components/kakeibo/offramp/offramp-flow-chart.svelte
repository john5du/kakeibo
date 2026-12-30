<script lang="ts">
  import { ArrowRight, X } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import {
    formatQty,
    formatSignedCNY,
    formatSignedPct,
    pnlTextClass
  } from "@/components/kakeibo/offramp/formatters";
  import {
    buildOfframpFlowGraph,
    centsToDecimalString,
    computeFlowHighlight,
    layoutOfframpFlow,
    type FlowLink,
    type FlowNode,
    type FlowSelection,
    type LayoutNode
  } from "@/components/kakeibo/offramp/offramp-flow";
  import { formatCNY } from "@/lib/format";
  import type { OfframpTab, OfframpWorkspace } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    workspace,
    onJumpTab
  }: {
    workspace: OfframpWorkspace;
    onJumpTab?: (tab: OfframpTab) => void;
  } = $props();

  let containerWidth = $state(900);
  let hovered = $state<FlowSelection | null>(null);
  let pinned = $state<FlowSelection | null>(null);

  const graph = $derived(buildOfframpFlowGraph(workspace));

  // Clear stale selection if underlying workspace no longer contains the pinned item
  const validPinned = $derived.by((): FlowSelection | null => {
    if (!pinned) return null;
    if (pinned.type === "node") {
      return graph.nodeById[pinned.id] ? pinned : null;
    }
    return graph.linkById[pinned.id] ? pinned : null;
  });

  const activeSelection = $derived(hovered ?? validPinned);
  const highlight = $derived(computeFlowHighlight(graph, activeSelection));
  const layout = $derived(
    graph.canRender ? layoutOfframpFlow(graph, { width: Math.max(680, containerWidth) }) : null
  );

  const activeNode = $derived<FlowNode | null>(
    activeSelection?.type === "node" ? (graph.nodeById[activeSelection.id] ?? null) : null
  );
  const activeLink = $derived<FlowLink | null>(
    activeSelection?.type === "link" ? (graph.linkById[activeSelection.id] ?? null) : null
  );
  const activeLinkSource = $derived<FlowNode | null>(
    activeLink ? (graph.nodeById[activeLink.sourceId] ?? null) : null
  );
  const activeLinkTarget = $derived<FlowNode | null>(
    activeLink ? (graph.nodeById[activeLink.targetId] ?? null) : null
  );

  const hasRoutes = $derived(graph.nodes.some((n) => n.column === 2));
  const realizedSharePct = $derived(
    graph.totalCostCents > 0 ? Math.round((graph.realizedCostCents / graph.totalCostCents) * 1000) / 10 : 0
  );
  const holdingSharePct = $derived(
    graph.totalCostCents > 0 ? Math.round((graph.holdingCostCents / graph.totalCostCents) * 1000) / 10 : 0
  );

  function formatCompactCost(cents: number): string {
    const yuan = cents / 100;
    if (yuan >= 1_000_000) {
      return `¥${(yuan / 10_000).toFixed(1)}万`;
    }
    if (yuan >= 10_000) {
      return `¥${(yuan / 10_000).toFixed(2)}万`;
    }
    return formatCNY(centsToDecimalString(cents));
  }

  function countUnitForNode(node: FlowNode): string {
    switch (node.kind) {
      case "buy":
        return "个月";
      case "pool":
        return "期";
      case "route_batch":
      case "holding_transit":
      case "holding_hkd":
      case "dest_direct_cny":
        return "批";
      default:
        return "笔";
    }
  }

  function targetTabLabel(tab: OfframpTab): string {
    switch (tab) {
      case "cost":
        return "成本池";
      case "batches":
        return "出金批次";
      case "usages":
        return "资金去向";
      case "reconciliations":
        return "返现核对";
      default:
        return "总览";
    }
  }

  function togglePin(sel: FlowSelection) {
    if (validPinned && validPinned.type === sel.type && validPinned.id === sel.id) {
      pinned = null;
    } else {
      pinned = sel;
    }
  }

  function clearSelection() {
    pinned = null;
    hovered = null;
  }

  function handleKeySelection(event: KeyboardEvent, sel: FlowSelection) {
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      togglePin(sel);
    } else if (event.key === "Escape") {
      event.preventDefault();
      clearSelection();
    }
  }

  function isLinkHighlighted(linkId: string): boolean {
    if (!highlight) return true;
    return highlight.linkIds.has(linkId);
  }

  function isNodeHighlighted(nodeId: string): boolean {
    if (!highlight) return true;
    return highlight.nodeIds.has(nodeId);
  }

  function isDirectlySelected(type: "node" | "link", id: string): boolean {
    return activeSelection?.type === type && activeSelection.id === id;
  }

  function linkFillOpacity(link: FlowLink): number {
    if (isDirectlySelected("link", link.id)) return 0.66;
    if (highlight) {
      return highlight.linkIds.has(link.id) ? 0.52 : 0.06;
    }
    return link.isSkipColumn ? 0.18 : 0.24;
  }

  function labelHitBox(ln: LayoutNode): { x: number; y: number; width: number; height: number } {
    const h = ln.showSubline ? 28 : 18;
    if (ln.labelSide === "left") {
      const w = Math.max(76, ln.x - 10);
      return { x: ln.x - w, y: ln.labelY - h / 2, width: w, height: h };
    }
    if (ln.labelSide === "top") {
      return { x: ln.labelX - 46, y: ln.labelY - 14, width: 92, height: 22 };
    }
    const w = ln.node.column === 3 ? 148 : 124;
    return { x: ln.x + ln.width, y: ln.labelY - h / 2, width: w, height: h };
  }
</script>

{#if graph.canRender && layout}
  <div class="almanac-sheet overflow-hidden">
    <!-- Sheet Header -->
    <div class="almanac-rule-firm flex flex-wrap items-baseline justify-between gap-2 px-4 py-3 sm:px-6">
      <div class="flex flex-wrap items-baseline gap-2">
        <h2 class="font-display text-base font-semibold">资金成本流向</h2>
        <span class="font-body text-xs text-muted-foreground">投入成本 CNY 守恒拓扑</span>
      </div>

      <div class="flex flex-wrap items-center gap-x-3.5 gap-y-1 font-body text-xs text-muted-foreground">
        <span class="inline-flex items-center gap-1.5">
          <span class="size-2 shrink-0" style="background-color: var(--chart-swatch-3)" aria-hidden="true"></span>
          <span>已结转</span>
        </span>
        <span class="inline-flex items-center gap-1.5">
          <span class="size-2 shrink-0" style="background-color: var(--chart-swatch-6)" aria-hidden="true"></span>
          <span>HKD 池</span>
        </span>
        <span class="inline-flex items-center gap-1.5">
          <span class="size-2 shrink-0" style="background-color: var(--chart-swatch-4)" aria-hidden="true"></span>
          <span>在途</span>
        </span>
        <span class="inline-flex items-center gap-1.5">
          <span class="size-2 shrink-0" style="background-color: var(--chart-swatch-2)" aria-hidden="true"></span>
          <span>原池</span>
        </span>
      </div>
    </div>

    <!-- Interactive Readout Strip -->
    <div class="flex min-h-[2.75rem] flex-wrap items-center justify-between gap-x-4 gap-y-1.5 border-b border-border bg-surface-subtle/40 px-4 py-2.5 text-xs sm:px-6">
      {#if activeNode}
        <div class="flex flex-wrap items-center gap-x-3.5 gap-y-1">
          <span class="inline-flex items-center gap-1.5 font-display text-sm font-semibold text-foreground">
            <span class="size-2.5 shrink-0" style={`background-color: ${activeNode.color}`} aria-hidden="true"></span>
            <span>{activeNode.label}</span>
          </span>
          <Badge variant="secondary" class="text-[11px]">{activeNode.groupLabel}</Badge>

          <span class="font-body text-muted-foreground">
            {activeNode.isHolding ? "沉淀成本" : "流转成本"}
            <span class="num ml-1 font-mono font-medium text-foreground">
              {formatCNY(centsToDecimalString(activeNode.costCents))}
            </span>
            <span class="num ml-1 font-mono text-muted-foreground">({activeNode.sharePct.toFixed(1)}%)</span>
          </span>

          {#if activeNode.qty !== null && activeNode.qtyCurrency}
            <span class="font-body text-muted-foreground">
              数量
              <span class="num ml-1 font-mono text-foreground">
                {formatQty(String(activeNode.qty), activeNode.qtyCurrency === "HKD" ? 2 : 3)} {activeNode.qtyCurrency}
              </span>
            </span>
          {/if}

          {#if activeNode.realizedCents !== null && activeNode.costDiffCents !== null}
            <span class="font-body text-muted-foreground">
              已实现
              <span class="num ml-1 font-mono text-foreground">
                {formatCNY(centsToDecimalString(activeNode.realizedCents))}
              </span>
            </span>
            <span class="font-body text-muted-foreground">
              成本差
              <span class={cn("num ml-1 font-mono font-medium", pnlTextClass(centsToDecimalString(activeNode.costDiffCents)))}>
                {formatSignedCNY(centsToDecimalString(activeNode.costDiffCents))}
              </span>
              {#if activeNode.costDiffPct !== null}
                <span class={cn("num ml-0.5 font-mono", pnlTextClass(String(activeNode.costDiffPct)))}>
                  ({formatSignedPct(String(activeNode.costDiffPct))})
                </span>
              {/if}
            </span>
          {/if}

          {#if activeNode.count > 0 && activeNode.kind !== "holding_usdt"}
            <span class="num font-mono text-muted-foreground">
              {activeNode.count} {countUnitForNode(activeNode)}
            </span>
          {/if}
        </div>

        <div class="flex items-center gap-3">
          {#if validPinned && onJumpTab && activeNode.targetTab !== "overview"}
            <button
              type="button"
              onclick={() => onJumpTab(activeNode.targetTab)}
              class="focus-ring inline-flex items-center gap-1 font-display text-xs font-medium text-primary-signal hover:underline"
            >
              <span>查看{targetTabLabel(activeNode.targetTab)}</span>
              <ArrowRight class="size-3" aria-hidden="true" />
            </button>
          {/if}
          {#if validPinned}
            <button
              type="button"
              onclick={clearSelection}
              class="focus-ring inline-flex items-center gap-1 font-display text-xs text-muted-foreground hover:text-foreground"
            >
              <X class="size-3" aria-hidden="true" />
              <span>取消锁定</span>
            </button>
          {/if}
        </div>
      {:else if activeLink && activeLinkSource && activeLinkTarget}
        <div class="flex flex-wrap items-center gap-x-3.5 gap-y-1">
          <span class="inline-flex items-center gap-1.5 font-display text-sm font-semibold text-foreground">
            <span class="size-2.5 shrink-0" style={`background-color: ${activeLink.color}`} aria-hidden="true"></span>
            <span>{activeLinkSource.label}</span>
            <ArrowRight class="size-3 text-muted-foreground" aria-hidden="true" />
            <span>{activeLinkTarget.label}</span>
          </span>

          <span class="font-body text-muted-foreground">
            成本
            <span class="num ml-1 font-mono font-medium text-foreground">
              {formatCNY(centsToDecimalString(activeLink.costCents))}
            </span>
            <span class="num ml-1 font-mono text-muted-foreground">
              (占总 {activeLink.shareOfTotalPct.toFixed(1)}% · 占上游 {activeLink.shareOfSourcePct.toFixed(1)}%)
            </span>
          </span>

          {#if activeLink.qty !== null && activeLink.qtyCurrency}
            <span class="font-body text-muted-foreground">
              数量
              <span class="num ml-1 font-mono text-foreground">
                {formatQty(String(activeLink.qty), activeLink.qtyCurrency === "HKD" ? 2 : 3)} {activeLink.qtyCurrency}
              </span>
            </span>
          {/if}

          {#if activeLink.realizedCents !== null && activeLink.costDiffCents !== null}
            <span class="font-body text-muted-foreground">
              已实现
              <span class="num ml-1 font-mono text-foreground">
                {formatCNY(centsToDecimalString(activeLink.realizedCents))}
              </span>
            </span>
            <span class="font-body text-muted-foreground">
              成本差
              <span class={cn("num ml-1 font-mono font-medium", pnlTextClass(centsToDecimalString(activeLink.costDiffCents)))}>
                {formatSignedCNY(centsToDecimalString(activeLink.costDiffCents))}
              </span>
              {#if activeLink.costDiffPct !== null}
                <span class={cn("num ml-0.5 font-mono", pnlTextClass(String(activeLink.costDiffPct)))}>
                  ({formatSignedPct(String(activeLink.costDiffPct))})
                </span>
              {/if}
            </span>
          {/if}
        </div>

        {#if validPinned}
          <button
            type="button"
            onclick={clearSelection}
            class="focus-ring inline-flex items-center gap-1 font-display text-xs text-muted-foreground hover:text-foreground"
          >
            <X class="size-3" aria-hidden="true" />
            <span>取消锁定</span>
          </button>
        {/if}
      {:else}
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
          <span class="font-body text-muted-foreground">
            总投入
            <span class="num ml-1 font-mono font-medium text-foreground">
              {formatCNY(centsToDecimalString(graph.totalCostCents))}
            </span>
          </span>
          <span class="font-body text-muted-foreground">
            已结转成本
            <span class="num ml-1 font-mono text-foreground">
              {formatCNY(centsToDecimalString(graph.realizedCostCents))}
            </span>
            <span class="num ml-0.5 font-mono">({realizedSharePct.toFixed(1)}%)</span>
          </span>
          <span class="font-body text-muted-foreground">
            未闭环沉淀
            <span class="num ml-1 font-mono text-foreground">
              {formatCNY(centsToDecimalString(graph.holdingCostCents))}
            </span>
            <span class="num ml-0.5 font-mono">({holdingSharePct.toFixed(1)}%)</span>
          </span>
          {#if graph.realizedCostCents > 0}
            <span class="font-body text-muted-foreground">
              成本差
              <span class={cn("num ml-1 font-mono font-medium", pnlTextClass(centsToDecimalString(graph.realizedCostDiffCents)))}>
                {formatSignedCNY(centsToDecimalString(graph.realizedCostDiffCents))}
              </span>
              {#if graph.realizedCostDiffPct !== null}
                <span class={cn("num ml-0.5 font-mono", pnlTextClass(String(graph.realizedCostDiffPct)))}>
                  ({formatSignedPct(String(graph.realizedCostDiffPct))})
                </span>
              {/if}
            </span>
          {/if}
        </div>
        <span class="font-body text-[11px] text-muted-foreground">
          悬停或点击节点 / 流带追踪路径
        </span>
      {/if}
    </div>

    <!-- Scrollable Responsive SVG Canvas -->
    <div class="overflow-x-auto px-2 py-3 sm:px-4">
      <div class="min-w-[680px] w-full" bind:clientWidth={containerWidth}>
        <svg
          viewBox={`0 0 ${layout.width} ${layout.height}`}
          width="100%"
          height={layout.height}
          class="block select-none"
          role="group"
          aria-label="出金资金成本四层流向图"
          onpointerleave={() => (hovered = null)}
          onpointerdown={(event) => {
            if (event.target === event.currentTarget && validPinned) {
              pinned = null;
            }
          }}
        >
          <!-- Column Headers & Subtle Architectural Guide Rules -->
          {#each graph.columnTitles as title, colIdx (title)}
            <text
              x={layout.columnHeaderX[colIdx]}
              y={layout.headerY}
              text-anchor={layout.columnHeaderAnchor[colIdx]}
              class="col-header"
              opacity={colIdx === 2 && !hasRoutes ? 0.45 : 1}
            >
              {title}
            </text>
            <line
              x1={layout.columnX[colIdx] + 5}
              x2={layout.columnX[colIdx] + 5}
              y1={layout.headerY + 12}
              y2={layout.height - 14}
              stroke="var(--color-rule)"
              stroke-opacity={colIdx === 2 && !hasRoutes ? 0.2 : 0.45}
              stroke-dasharray="2 3"
              pointer-events="none"
            />
          {/each}

          <!-- Links (Closed Bézier Ribbons) -->
          <g class="flow-links">
            {#each layout.links as ll (ll.link.id)}
              {const src = $derived(graph.nodeById[ll.link.sourceId])}
              {const tgt = $derived(graph.nodeById[ll.link.targetId])}
              {const direct = $derived(isDirectlySelected("link", ll.link.id))}
              {const lit = $derived(isLinkHighlighted(ll.link.id))}
              <path
                d={ll.path}
                fill={ll.link.color}
                fill-opacity={linkFillOpacity(ll.link)}
                stroke={direct ? ll.link.color : "none"}
                stroke-width={direct ? 1 : 0}
                stroke-opacity={direct ? 0.85 : 0}
                class="flow-link cursor-pointer"
                role="button"
                tabindex="0"
                aria-label={`${src?.label ?? ""} 流向 ${tgt?.label ?? ""}，成本 ${formatCNY(centsToDecimalString(ll.link.costCents))}，占总投入 ${ll.link.shareOfTotalPct.toFixed(1)}%`}
                aria-pressed={validPinned?.type === "link" && validPinned.id === ll.link.id}
                onpointerenter={(event) => {
                  if (event.pointerType === "mouse") {
                    hovered = { type: "link", id: ll.link.id };
                  }
                }}
                onfocus={() => (hovered = { type: "link", id: ll.link.id })}
                onblur={() => {
                  if (hovered?.type === "link" && hovered.id === ll.link.id) hovered = null;
                }}
                onclick={(event) => {
                  event.stopPropagation();
                  togglePin({ type: "link", id: ll.link.id });
                }}
                onkeydown={(event) => handleKeySelection(event, { type: "link", id: ll.link.id })}
                data-lit={lit ? "true" : "false"}
              />
            {/each}
          </g>

          <!-- Nodes, Leader Ticks, Labels & Interactive Groups -->
          <g class="flow-nodes">
            {#each layout.nodes as ln (ln.node.id)}
              {const lit = $derived(isNodeHighlighted(ln.node.id))}
              {const direct = $derived(isDirectlySelected("node", ln.node.id))}
              {const hit = $derived(labelHitBox(ln))}
              <g
                class="flow-node hit-target cursor-pointer"
                opacity={lit ? 1 : 0.22}
                role="button"
                tabindex="0"
                aria-label={`${ln.node.label}，${ln.node.groupLabel}，成本 ${formatCNY(centsToDecimalString(ln.node.costCents))}，占比 ${ln.node.sharePct.toFixed(1)}%`}
                aria-pressed={validPinned?.type === "node" && validPinned.id === ln.node.id}
                onpointerenter={(event) => {
                  if (event.pointerType === "mouse") {
                    hovered = { type: "node", id: ln.node.id };
                  }
                }}
                onfocus={() => (hovered = { type: "node", id: ln.node.id })}
                onblur={() => {
                  if (hovered?.type === "node" && hovered.id === ln.node.id) hovered = null;
                }}
                onclick={(event) => {
                  event.stopPropagation();
                  togglePin({ type: "node", id: ln.node.id });
                }}
                onkeydown={(event) => handleKeySelection(event, { type: "node", id: ln.node.id })}
              >
                {#if ln.leaderLine}
                  <line
                    x1={ln.leaderLine.x1}
                    y1={ln.leaderLine.y1}
                    x2={ln.leaderLine.x2}
                    y2={ln.leaderLine.y2}
                    stroke="var(--color-rule-2)"
                    stroke-width="1"
                  />
                {/if}

                <!-- Interactive Hit Area covering Node Bar & Label Text -->
                <rect
                  x={ln.x - 4}
                  y={ln.y0 - 3}
                  width={ln.width + 8}
                  height={ln.height + 6}
                  fill="transparent"
                />
                <rect
                  x={hit.x}
                  y={hit.y}
                  width={hit.width}
                  height={hit.height}
                  fill="transparent"
                />

                <!-- Square Almanac Node Bar -->
                <rect
                  x={ln.x}
                  y={ln.y0}
                  width={ln.width}
                  height={ln.height}
                  fill={ln.node.color}
                  stroke={direct ? "var(--color-ink)" : "var(--color-sheet)"}
                  stroke-width={direct ? 1.5 : 0.75}
                />

                <!-- Crisp Haloed Label -->
                {#if ln.labelSide === "top"}
                  <text
                    x={ln.labelX}
                    y={ln.labelY}
                    text-anchor={ln.labelAnchor}
                    class={["node-label", { selected: direct }]}
                  >
                    {ln.node.label}
                  </text>
                {:else if ln.showSubline}
                  <text
                    x={ln.labelX}
                    y={ln.labelY - 2}
                    text-anchor={ln.labelAnchor}
                    class={["node-label", { selected: direct }]}
                  >
                    {ln.node.label}
                  </text>
                  <text
                    x={ln.labelX}
                    y={ln.labelY + 11}
                    text-anchor={ln.labelAnchor}
                    class="node-sublabel"
                  >
                    {formatCompactCost(ln.node.costCents)} · {ln.node.sharePct.toFixed(1)}%
                  </text>
                {:else}
                  <text
                    x={ln.labelX}
                    y={ln.labelY + 4}
                    text-anchor={ln.labelAnchor}
                    class={["node-label", { selected: direct }]}
                  >
                    {ln.node.label}
                  </text>
                {/if}
              </g>
            {/each}
          </g>
        </svg>
      </div>
    </div>

    <div class="border-t border-border bg-surface-subtle/25 px-4 py-1.5 text-center font-body text-[11px] text-muted-foreground sm:hidden">
      左右滑动查看完整流向 · 点击节点锁定路径
    </div>
  </div>
{/if}

<style>
  .col-header {
    font-family: var(--font-display);
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.04em;
    fill: var(--color-muted);
  }
  .node-label {
    font-family: var(--font-display);
    font-size: 12px;
    font-weight: 500;
    fill: var(--color-ink);
    paint-order: stroke;
    stroke: var(--color-sheet);
    stroke-width: 4px;
    stroke-linejoin: round;
    pointer-events: none;
  }
  .node-label.selected {
    font-weight: 600;
  }
  .node-sublabel {
    font-family: var(--font-outlier);
    font-size: 10.5px;
    fill: var(--color-muted);
    paint-order: stroke;
    stroke: var(--color-sheet);
    stroke-width: 3.5px;
    stroke-linejoin: round;
    pointer-events: none;
  }
  .flow-link {
    transition: fill-opacity var(--dur-micro) ease;
    -webkit-tap-highlight-color: transparent;
  }
  .flow-node {
    transition: opacity var(--dur-micro) ease;
  }
  .hit-target {
    -webkit-tap-highlight-color: transparent;
  }
  .flow-link:focus-visible,
  .hit-target:focus-visible {
    outline: 2px solid var(--color-focus);
    outline-offset: 1px;
  }
  @media (prefers-reduced-motion: reduce) {
    .flow-link,
    .flow-node {
      transition: none;
    }
  }
</style>
