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
    computeFlowHighlight,
    layoutOfframpFlow,
    type FlowLink,
    type FlowNode,
    type FlowSelection,
    type LayoutNode
  } from "@/components/kakeibo/offramp/offramp-flow";
  import { formatCentsToDecimal, formatCNY } from "@/lib/format";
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
  const flowKey = $derived(
    `${graph.totalCostCents}:${graph.nodes.map((n) => `${n.id}=${n.costCents}`).join(",")}`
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
    return formatCNY(formatCentsToDecimal(cents));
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

  function handleFocusSelection(event: FocusEvent, sel: FlowSelection) {
    if ((event.currentTarget as Element | null)?.matches(":focus-visible")) {
      hovered = sel;
    }
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if (event.key !== "Escape" || event.defaultPrevented || !validPinned) return;
    if (
      event.target instanceof Element &&
      event.target.closest("[role='dialog'], [role='alertdialog']")
    ) {
      return;
    }
    pinned = null;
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

<svelte:window onkeydown={handleWindowKeydown} />

{#if graph.canRender && layout}
  <div class="almanac-sheet overflow-hidden">
    <!-- Sheet Header -->
    <div class="almanac-rule-firm flex flex-wrap items-baseline justify-between gap-2 px-4 py-3 sm:px-6">
      <div class="flex flex-wrap items-baseline gap-2">
        <h2 class="font-display text-base font-semibold">资金成本流向</h2>
        <span class="font-body text-xs text-muted-foreground">CNY 成本守恒</span>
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
              {formatCNY(formatCentsToDecimal(activeNode.costCents))}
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
                {formatCNY(formatCentsToDecimal(activeNode.realizedCents))}
              </span>
            </span>
            <span class="font-body text-muted-foreground">
              成本差
              <span class={cn("num ml-1 font-mono font-medium", pnlTextClass(formatCentsToDecimal(activeNode.costDiffCents)))}>
                {formatSignedCNY(formatCentsToDecimal(activeNode.costDiffCents))}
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
              {formatCNY(formatCentsToDecimal(activeLink.costCents))}
            </span>
            <span class="num ml-1 font-mono text-muted-foreground">
              (总 {activeLink.shareOfTotalPct.toFixed(1)}% · 上游 {activeLink.shareOfSourcePct.toFixed(1)}%)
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
                {formatCNY(formatCentsToDecimal(activeLink.realizedCents))}
              </span>
            </span>
            <span class="font-body text-muted-foreground">
              成本差
              <span class={cn("num ml-1 font-mono font-medium", pnlTextClass(formatCentsToDecimal(activeLink.costDiffCents)))}>
                {formatSignedCNY(formatCentsToDecimal(activeLink.costDiffCents))}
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
              {formatCNY(formatCentsToDecimal(graph.totalCostCents))}
            </span>
          </span>
          <span class="font-body text-muted-foreground">
            已结转
            <span class="num ml-1 font-mono text-foreground">
              {formatCNY(formatCentsToDecimal(graph.realizedCostCents))}
            </span>
            <span class="num ml-0.5 font-mono">({realizedSharePct.toFixed(1)}%)</span>
          </span>
          <span class="font-body text-muted-foreground">
            未闭环
            <span class="num ml-1 font-mono text-foreground">
              {formatCNY(formatCentsToDecimal(graph.holdingCostCents))}
            </span>
            <span class="num ml-0.5 font-mono">({holdingSharePct.toFixed(1)}%)</span>
          </span>
          {#if graph.realizedCostCents > 0}
            <span class="font-body text-muted-foreground">
              成本差
              <span class={cn("num ml-1 font-mono font-medium", pnlTextClass(formatCentsToDecimal(graph.realizedCostDiffCents)))}>
                {formatSignedCNY(formatCentsToDecimal(graph.realizedCostDiffCents))}
              </span>
              {#if graph.realizedCostDiffPct !== null}
                <span class={cn("num ml-0.5 font-mono", pnlTextClass(String(graph.realizedCostDiffPct)))}>
                  ({formatSignedPct(String(graph.realizedCostDiffPct))})
                </span>
              {/if}
            </span>
          {/if}
        </div>
        <span class="hidden font-body text-[11px] text-muted-foreground sm:inline">
          悬停或点击追踪路径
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

          {#key flowKey}
            <defs>
              {#each [0, 1, 2] as col (col)}
                <clipPath id={`offramp-flow-reveal-${col}`}>
                  <rect
                    x={layout.columnX[col]}
                    y="0"
                    width={Math.max(1, layout.width - layout.columnX[col])}
                    height={layout.height}
                    class="flow-clip-rect"
                    style:--col-delay={`${col * 120 + 60}ms`}
                  />
                </clipPath>
              {/each}
              <linearGradient id="offramp-flow-sheen-grad" x1="0%" y1="0%" x2="100%" y2="0%">
                <stop offset="0%" stop-color="#000000" />
                <stop offset="30%" stop-color="#383838" />
                <stop offset="50%" stop-color="#ffffff" />
                <stop offset="70%" stop-color="#383838" />
                <stop offset="100%" stop-color="#000000" />
              </linearGradient>
              <mask
                id="offramp-flow-sheen-mask"
                maskUnits="userSpaceOnUse"
                x="0"
                y="0"
                width={layout.width}
                height={layout.height}
              >
                <rect x="0" y="0" width={layout.width} height={layout.height} fill="#000000" />
                <rect
                  x="0"
                  y="0"
                  width={Math.round(layout.width * 0.28)}
                  height={layout.height}
                  fill="url(#offramp-flow-sheen-grad)"
                  class="flow-sheen-band"
                  style:--sheen-from={`${-Math.round(layout.width * 0.32)}px`}
                  style:--sheen-to={`${layout.width + 24}px`}
                />
              </mask>
            </defs>

            <!-- Links (Closed Bézier Ribbons) -->
            <g class="flow-links">
              {#each layout.links as ll (ll.link.id)}
                {const src = $derived(graph.nodeById[ll.link.sourceId])}
                {const tgt = $derived(graph.nodeById[ll.link.targetId])}
                {const direct = $derived(isDirectlySelected("link", ll.link.id))}
                {const isPinnedLink = $derived(validPinned?.type === "link" && validPinned.id === ll.link.id)}
                <path
                  d={ll.path}
                  fill={ll.link.color}
                  fill-opacity={linkFillOpacity(ll.link)}
                  stroke={direct || isPinnedLink ? ll.link.color : "none"}
                  stroke-width={direct ? (isPinnedLink ? 1.5 : 1) : isPinnedLink ? 1 : 0}
                  stroke-opacity={direct ? 0.9 : isPinnedLink ? 0.55 : 0}
                  stroke-dasharray={isPinnedLink && !direct ? "4 3" : undefined}
                  clip-path={`url(#offramp-flow-reveal-${ll.sourceColumn})`}
                  class="flow-link cursor-pointer"
                  role="button"
                  tabindex="0"
                  aria-label={`${src?.label ?? ""} 流向 ${tgt?.label ?? ""}，成本 ${formatCNY(formatCentsToDecimal(ll.link.costCents))}，占总投入 ${ll.link.shareOfTotalPct.toFixed(1)}%`}
                  aria-pressed={isPinnedLink}
                  onmousedown={(event) => event.preventDefault()}
                  onpointerenter={(event) => {
                    if (event.pointerType === "mouse") {
                      hovered = { type: "link", id: ll.link.id };
                    }
                  }}
                  onpointerleave={(event) => {
                    if (
                      event.pointerType === "mouse" &&
                      hovered?.type === "link" &&
                      hovered.id === ll.link.id
                    ) {
                      hovered = null;
                    }
                  }}
                  onfocus={(event) => handleFocusSelection(event, { type: "link", id: ll.link.id })}
                  onblur={() => {
                    if (hovered?.type === "link" && hovered.id === ll.link.id) hovered = null;
                  }}
                  onclick={(event) => {
                    event.stopPropagation();
                    togglePin({ type: "link", id: ll.link.id });
                  }}
                  onkeydown={(event) => handleKeySelection(event, { type: "link", id: ll.link.id })}
                />
              {/each}
            </g>

            <!-- Synchronized Ribbon-Wide Tonal Sheen Sweep -->
            <g
              class="flow-sheen-layer"
              mask="url(#offramp-flow-sheen-mask)"
              pointer-events="none"
              aria-hidden="true"
            >
              {#each layout.links as ll (ll.link.id)}
                {const focused = $derived(Boolean(highlight && highlight.linkIds.has(ll.link.id)))}
                {const sheenOpacity = $derived(highlight ? (focused ? 0.34 : 0) : 0.16)}
                <path
                  d={ll.path}
                  fill={ll.link.color}
                  fill-opacity={sheenOpacity}
                  clip-path={`url(#offramp-flow-reveal-${ll.sourceColumn})`}
                  class="flow-sheen-ribbon"
                />
              {/each}
            </g>

            <!-- Nodes, Leader Ticks, Labels & Interactive Groups -->
            <g class="flow-nodes">
              {#each layout.nodes as ln (ln.node.id)}
                {const lit = $derived(isNodeHighlighted(ln.node.id))}
                {const isPinned = $derived(validPinned?.type === "node" && validPinned.id === ln.node.id)}
                {const direct = $derived(isDirectlySelected("node", ln.node.id))}
                {const pinnedIdle = $derived(isPinned && !direct)}
                {const peer = $derived(Boolean(highlight) && lit && !direct && !isPinned)}
                {const hit = $derived(labelHitBox(ln))}
                <g
                  class={[
                    "flow-node hit-target cursor-pointer",
                    {
                      hovered: direct && !isPinned,
                      pinned: direct && isPinned,
                      "pinned-idle": pinnedIdle,
                      peer
                    }
                  ]}
                  style:--node-color={ln.node.color}
                  opacity={lit ? 1 : pinnedIdle ? 0.48 : 0.22}
                  role="button"
                  tabindex="0"
                  aria-label={`${ln.node.label}，${ln.node.groupLabel}，成本 ${formatCNY(formatCentsToDecimal(ln.node.costCents))}，占比 ${ln.node.sharePct.toFixed(1)}%`}
                  aria-pressed={isPinned}
                  onmousedown={(event) => event.preventDefault()}
                  onpointerenter={(event) => {
                    if (event.pointerType === "mouse") {
                      hovered = { type: "node", id: ln.node.id };
                    }
                  }}
                  onpointerleave={(event) => {
                    if (
                      event.pointerType === "mouse" &&
                      hovered?.type === "node" &&
                      hovered.id === ln.node.id
                    ) {
                      hovered = null;
                    }
                  }}
                  onfocus={(event) => handleFocusSelection(event, { type: "node", id: ln.node.id })}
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
                      class="node-leader flow-label-enter"
                      style:--label-delay={`${ln.node.column * 120 + 55}ms`}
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

                  <!-- Framed Bar: Detached Same-Color Outer Frame with Crisp Paper Moat -->
                  <rect
                    x={ln.x - 2.75}
                    y={ln.y0 - 2.75}
                    width={ln.width + 5.5}
                    height={ln.height + 5.5}
                    class="node-select-frame"
                    pointer-events="none"
                  />

                  <!-- Square Almanac Node Bar -->
                  <rect
                    x={ln.x}
                    y={ln.y0}
                    width={ln.width}
                    height={ln.height}
                    fill={ln.node.color}
                    stroke="var(--color-sheet)"
                    stroke-width="0.75"
                    class="flow-node-bar"
                    style:--node-delay={`${ln.node.column * 120}ms`}
                  />

                  <!-- Keyboard-Only Geometry-Fitted Focus Ring -->
                  <rect
                    x={ln.x - 5}
                    y={ln.y0 - 5}
                    width={ln.width + 10}
                    height={ln.height + 10}
                    class="node-focus-ring"
                    pointer-events="none"
                  />

                  <!-- Crisp Haloed Label -->
                  {#if ln.labelSide === "top"}
                    <text
                      x={ln.labelX}
                      y={ln.labelY}
                      text-anchor={ln.labelAnchor}
                      class="node-label flow-label-enter"
                      style:--label-delay={`${ln.node.column * 120 + 55}ms`}
                    >
                      {ln.node.label}
                    </text>
                  {:else if ln.showSubline}
                    <text
                      x={ln.labelX}
                      y={ln.labelY - 2}
                      text-anchor={ln.labelAnchor}
                      class="node-label flow-label-enter"
                      style:--label-delay={`${ln.node.column * 120 + 55}ms`}
                    >
                      {ln.node.label}
                    </text>
                    <text
                      x={ln.labelX}
                      y={ln.labelY + 11}
                      text-anchor={ln.labelAnchor}
                      class="node-sublabel flow-label-enter"
                      style:--label-delay={`${ln.node.column * 120 + 55}ms`}
                    >
                      {formatCompactCost(ln.node.costCents)} · {ln.node.sharePct.toFixed(1)}%
                    </text>
                  {:else}
                    <text
                      x={ln.labelX}
                      y={ln.labelY + 4}
                      text-anchor={ln.labelAnchor}
                      class="node-label flow-label-enter"
                      style:--label-delay={`${ln.node.column * 120 + 55}ms`}
                    >
                      {ln.node.label}
                    </text>
                  {/if}
                </g>
              {/each}
            </g>
          {/key}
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
  .node-leader {
    stroke: var(--color-rule-2);
    stroke-width: 1;
    transition:
      stroke 160ms var(--ease-expo-out),
      stroke-width 160ms var(--ease-expo-out);
  }
  .flow-node.hovered .node-leader,
  .flow-node.pinned .node-leader {
    stroke: var(--node-color);
    stroke-width: 1.5;
  }
  .flow-node.pinned-idle .node-leader {
    stroke: var(--node-color);
    stroke-width: 1.25;
  }
  .node-select-frame {
    --frame-wash: 18%;
    fill: var(--color-sheet);
    stroke: var(--node-color);
    stroke-width: 1.25;
    opacity: 0;
    transition:
      opacity 160ms var(--ease-expo-out),
      fill 160ms var(--ease-expo-out),
      stroke-width 160ms var(--ease-expo-out),
      stroke-opacity 160ms var(--ease-expo-out);
  }
  :global(:root.dark) .node-select-frame,
  :global([data-mode="dark"]) .node-select-frame {
    --frame-wash: 24%;
  }
  .flow-node.hovered .node-select-frame {
    fill: var(--color-sheet);
    stroke-width: 1.25;
    stroke-opacity: 0.85;
    opacity: 1;
  }
  .flow-node.pinned .node-select-frame {
    fill: color-mix(in oklab, var(--node-color) var(--frame-wash), var(--color-sheet));
    stroke-width: 1.75;
    stroke-opacity: 1;
    opacity: 1;
  }
  .flow-node.pinned-idle .node-select-frame {
    fill: transparent;
    stroke-width: 1.25;
    stroke-opacity: 0.72;
    stroke-dasharray: 3 2;
    opacity: 1;
  }
  .node-focus-ring {
    fill: none;
    stroke: var(--color-focus);
    stroke-width: 1.5;
    opacity: 0;
    transition: opacity 140ms var(--ease-expo-out);
  }
  .hit-target:focus-visible .node-focus-ring {
    opacity: 1;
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
    transition: fill 160ms var(--ease-expo-out);
  }
  .flow-node.peer .node-label {
    fill: var(--color-ink-2);
  }
  .flow-node.hovered .node-label,
  .flow-node.pinned .node-label {
    font-weight: 600;
    fill: var(--color-ink);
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
    transition: fill 160ms var(--ease-expo-out);
  }
  .flow-node.hovered .node-sublabel {
    fill: var(--color-ink);
    font-weight: 500;
  }
  .flow-node.pinned .node-sublabel {
    fill: var(--color-accent-signal);
    font-weight: 600;
  }
  @keyframes flow-sheen-sweep {
    0% {
      transform: translateX(var(--sheen-from, -240px));
    }
    72%, 100% {
      transform: translateX(var(--sheen-to, 960px));
    }
  }
  @keyframes flow-node-grow {
    from {
      opacity: 0;
      transform: scaleY(0.18);
    }
    to {
      opacity: 1;
      transform: scaleY(1);
    }
  }
  @keyframes flow-label-fade {
    from {
      opacity: 0;
      transform: translateX(-5px);
    }
    to {
      opacity: 1;
      transform: translateX(0);
    }
  }
  .flow-clip-rect {
    transform-box: fill-box;
    transform-origin: 0% 50%;
    animation: almanac-bar-x 460ms var(--ease-expo-out) var(--col-delay, 0ms) both;
  }
  .flow-node-bar {
    transform-box: fill-box;
    transform-origin: 50% 50%;
    animation: flow-node-grow 380ms var(--ease-expo-out) var(--node-delay, 0ms) both;
  }
  .flow-label-enter {
    animation: flow-label-fade 320ms var(--ease-expo-out) var(--label-delay, 0ms) both;
  }
  .flow-link {
    transition: fill-opacity 180ms var(--ease-expo-out);
    -webkit-tap-highlight-color: transparent;
  }
  .flow-node {
    transition: opacity 180ms var(--ease-expo-out);
  }
  .flow-sheen-band {
    animation: flow-sheen-sweep 4.6s cubic-bezier(0.37, 0, 0.63, 1) infinite;
  }
  .flow-sheen-ribbon {
    transition: fill-opacity 180ms var(--ease-expo-out);
  }
  .hit-target {
    -webkit-tap-highlight-color: transparent;
  }
  .hit-target:focus-visible {
    outline: none;
  }
  .flow-link:focus-visible {
    outline: none;
    stroke: var(--color-focus);
    stroke-width: 1.5;
    stroke-opacity: 0.95;
  }
  @media (prefers-reduced-motion: reduce) {
    .flow-link,
    .flow-node,
    .flow-sheen-ribbon,
    .node-leader,
    .node-select-frame,
    .node-focus-ring,
    .node-label,
    .node-sublabel {
      transition: none;
    }
    .flow-clip-rect,
    .flow-node-bar,
    .flow-label-enter,
    .flow-sheen-band {
      animation: none;
    }
    .flow-sheen-layer {
      display: none;
    }
  }
</style>
