<script lang="ts">
  import { ChevronDown, ChevronRight, Pencil, Plus, Trash2 } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import {
    checkBadgeVariant,
    entryModeBadgeVariant,
    formatCashbackRatePct,
    formatQty,
    formatRate,
    formatSignedCNY,
    formatSignedPct,
    HKD_ENTRY_MODE_LABELS,
    HKD_USAGE_TYPE_LABELS,
    pnlTextClass
  } from "@/components/kakeibo/offramp/formatters";
  import { formatCNY } from "@/lib/format";
  import type {
    ComputedAllocation,
    ComputedHKDUsage,
    ComputedUSDTUsage,
    OfframpHKDUsageType
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let {
    subView = $bindable<"usdt" | "hkd" | "allocations">("usdt"),
    hkdUsages = [],
    usdtUsages = [],
    allocations = [],
    onAddHKD,
    onEditHKD,
    onDeleteHKD,
    onAddUSDT,
    onEditUSDT,
    onDeleteUSDT
  }: {
    subView?: "usdt" | "hkd" | "allocations";
    hkdUsages: ComputedHKDUsage[];
    usdtUsages: ComputedUSDTUsage[];
    allocations: ComputedAllocation[];
    onAddHKD: () => void;
    onEditHKD: (u: ComputedHKDUsage) => void;
    onDeleteHKD: (u: ComputedHKDUsage) => void;
    onAddUSDT: () => void;
    onEditUSDT: (u: ComputedUSDTUsage) => void;
    onDeleteUSDT: (u: ComputedUSDTUsage) => void;
  } = $props();

  let hkdFilter = $state<"all" | "card_spend" | "fx_to_cny" | "attention">("all");
  let expandedHkdId = $state<number | null>(null);

  const attentionCount = $derived(hkdUsages.filter((u) => u.needsAttention).length);

  const filteredHKD = $derived.by(() => {
    const rev = [...hkdUsages].reverse();
    switch (hkdFilter) {
      case "card_spend":
        return rev.filter((u) => u.usageType === "card_spend");
      case "fx_to_cny":
        return rev.filter((u) => u.usageType === "fx_to_cny" || u.usageType === "planned_fx");
      case "attention":
        return rev.filter((u) => u.needsAttention);
      default:
        return rev;
    }
  });

  const reversedUSDT = $derived([...usdtUsages].reverse());
  const reversedAllocs = $derived([...allocations].reverse());
</script>

<div class="space-y-4">
  <!-- Sub-view Switcher -->
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div class="inline-flex border border-rule-2 bg-card p-0.5 text-sm">
      <button
        type="button"
        onclick={() => (subView = "usdt")}
        class={cn(
          "focus-ring-inset px-3 py-1.5 font-display text-xs font-medium sm:text-sm",
          subView === "usdt" ? "bg-foreground text-card" : "text-muted-foreground hover:text-foreground"
        )}
      >
        USDT 直刷 <span class="num ml-1 opacity-75">{usdtUsages.length}</span>
      </button>
      <button
        type="button"
        onclick={() => (subView = "hkd")}
        class={cn(
          "focus-ring-inset px-3 py-1.5 font-display text-xs font-medium sm:text-sm",
          subView === "hkd" ? "bg-foreground text-card" : "text-muted-foreground hover:text-foreground"
        )}
      >
        HKD 去向 <span class="num ml-1 opacity-75">{hkdUsages.length}</span>
      </button>
      <button
        type="button"
        onclick={() => (subView = "allocations")}
        class={cn(
          "focus-ring-inset px-3 py-1.5 font-display text-xs font-medium sm:text-sm",
          subView === "allocations" ? "bg-foreground text-card" : "text-muted-foreground hover:text-foreground"
        )}
      >
        FIFO 分摊明细 <span class="num ml-1 opacity-75">{allocations.length}</span>
      </button>
    </div>

    <div class="flex items-center gap-2">
      {#if subView === "usdt"}
        <Button type="button" variant="outline" size="sm" onclick={onAddUSDT}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>登记直刷消费</span>
        </Button>
      {:else if subView === "hkd"}
        <Button type="button" variant="outline" size="sm" onclick={onAddHKD}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>登记 HKD 去向</span>
        </Button>
      {/if}
    </div>
  </div>

  <!-- 1. HKD Usages -->
  {#if subView === "hkd"}
    <div class="almanac-sheet overflow-hidden">
      <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
        <div class="space-y-0.5">
          <h2 class="font-display text-base font-semibold">HKD 资金去向</h2>
          <p class="font-body text-xs text-muted-foreground">
            刷卡消费支持从 Kakeibo 主账 + 旅行明细一键同步，按返现截断抵扣净用量后 FIFO 分摊（统一负数亏损）。
          </p>
        </div>

        <div class="inline-flex border border-border bg-surface-subtle p-0.5 text-xs">
          {#each [
            { id: "all", label: "全部" },
            { id: "card_spend", label: "刷卡消费" },
            { id: "fx_to_cny", label: "换汇 / 计划" },
            { id: "attention", label: `待核 (${attentionCount})` }
          ] as f (f.id)}
            <button
              type="button"
              onclick={() => (hkdFilter = f.id as typeof hkdFilter)}
              class={cn(
                "focus-ring-inset px-2.5 py-1 font-display font-medium transition-colors",
                hkdFilter === f.id ? "bg-card text-foreground" : "text-muted-foreground hover:text-foreground"
              )}
            >
              {f.label}
            </button>
          {/each}
        </div>
      </div>

      {#if filteredHKD.length === 0}
        <p class="px-6 py-12 text-center font-body text-sm text-muted-foreground">暂无匹配的 HKD 去向记录。</p>
      {:else}
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead class="border-b border-border bg-surface-subtle/50 font-body text-xs text-muted-foreground">
              <tr>
                <th class="px-4 py-2 sm:px-6">流水 / 期间</th>
                <th class="px-2.5 py-2">类型 / 渠道</th>
                <th class="px-2.5 py-2 text-right">使用 / 返现 / 净用 HKD</th>
                <th class="px-2.5 py-2 text-right">实际 CNY</th>
                <th class="px-2.5 py-2 text-right">分摊成本 CNY</th>
                <th class="px-2.5 py-2 text-right">成本差 / 比例</th>
                <th class="px-2.5 py-2">状态</th>
                <th class="px-4 py-2 text-right sm:px-6">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              {#each filteredHKD as u (u.id)}
                <tr class={cn("hover:bg-surface-subtle/40", u.entryMode === "excluded" && "opacity-60")}>
                  <td class="px-4 py-2.5 whitespace-nowrap sm:px-6">
                    <div class="flex items-center gap-1.5">
                      {#if u.allocations.length > 0}
                        <button
                          type="button"
                          onclick={() => (expandedHkdId = expandedHkdId === u.id ? null : u.id)}
                          class="focus-ring inline-flex items-center gap-0.5 font-mono text-sm font-medium text-foreground hover:underline"
                        >
                          {#if expandedHkdId === u.id}
                            <ChevronDown class="size-3.5 text-muted-foreground" aria-hidden="true" />
                          {:else}
                            <ChevronRight class="size-3.5 text-muted-foreground" aria-hidden="true" />
                          {/if}
                          <span class="num">{u.usageCode}</span>
                        </button>
                      {:else}
                        <span class="num pl-4 font-mono text-sm font-medium text-foreground">{u.usageCode}</span>
                      {/if}
                      <Badge variant={entryModeBadgeVariant(u.entryMode)} class="text-[10px]">
                        {HKD_ENTRY_MODE_LABELS[u.entryMode]}
                      </Badge>
                      {#if u.splitCount > 1}
                        <Badge variant="outline" class="text-[10px]">跨 {u.splitCount} 批</Badge>
                      {/if}
                    </div>
                    <p class="num pl-4 font-mono text-xs text-muted-foreground">
                      {u.periodInput || "未填日期"}
                      {#if u.ledgerTxCount}
                        <span class="ml-1.5 font-body">· 账本 {u.ledgerTxCount} 笔</span>
                      {/if}
                    </p>
                    {#if u.note || u.auditNote}
                      <p class="max-w-52 truncate pl-4 font-body text-xs text-muted-foreground" title={u.auditNote || u.note}>
                        {u.auditNote || u.note}
                      </p>
                    {/if}
                  </td>

                  <td class="px-2.5 py-2.5 whitespace-nowrap">
                    <span class="font-body text-foreground">{HKD_USAGE_TYPE_LABELS[u.usageType]}</span>
                    {#if u.channelCode}
                      <div class="mt-0.5 flex items-center gap-1 text-xs text-muted-foreground">
                        <span class="font-mono font-medium text-foreground">{u.channelCode}</span>
                        {#if u.appliedCashbackRate}
                          <span class="num">({formatCashbackRatePct(u.appliedCashbackRate)})</span>
                        {/if}
                      </div>
                    {/if}
                  </td>

                  <td class="num px-2.5 py-2.5 text-right font-mono whitespace-nowrap">
                    <div class="text-foreground">{formatQty(u.netUsedHkd ?? u.usedHkd, 2)}</div>
                    {#if u.cashbackHkd && Number(u.cashbackHkd) > 0}
                      <div class="text-[11px] text-muted-foreground">
                        毛 {formatQty(u.usedHkd, 2)} · 返 -{formatQty(u.cashbackHkd, 2)}
                      </div>
                    {/if}
                  </td>

                  <td class="num px-2.5 py-2.5 text-right font-mono whitespace-nowrap">
                    {u.realizedCny ? formatCNY(u.realizedCny) : "—"}
                  </td>

                  <td class="num px-2.5 py-2.5 text-right font-mono text-muted-foreground whitespace-nowrap">
                    {u.allocatedCostCny ? formatCNY(u.allocatedCostCny) : "—"}
                  </td>

                  <td class="num px-2.5 py-2.5 text-right font-mono whitespace-nowrap">
                    <div class={pnlTextClass(u.costDiffCny)}>{formatSignedCNY(u.costDiffCny)}</div>
                    {#if u.costDiffPct}
                      <div class={cn("text-xs", pnlTextClass(u.costDiffPct))}>{formatSignedPct(u.costDiffPct)}</div>
                    {/if}
                  </td>

                  <td class="px-2.5 py-2.5 whitespace-nowrap">
                    <Badge variant={checkBadgeVariant(u.checkStatusCode)}>{u.checkStatus || "OK"}</Badge>
                  </td>

                  <td class="px-4 py-2.5 text-right whitespace-nowrap sm:px-6">
                    <div class="inline-flex items-center gap-1">
                      <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditHKD(u)} aria-label={`编辑 ${u.usageCode}`}>
                        <Pencil class="size-3.5" aria-hidden="true" />
                      </Button>
                      <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteHKD(u)} aria-label={`删除 ${u.usageCode}`}>
                        <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
                      </Button>
                    </div>
                  </td>
                </tr>

                {#if expandedHkdId === u.id && u.allocations.length > 0}
                  <tr class="bg-paper-2">
                    <td colspan="8" class="px-4 py-3 sm:px-8">
                      <div class="space-y-2 text-xs">
                        <div class="flex flex-wrap items-center gap-4 text-muted-foreground">
                          <span>有效汇率 <span class="num text-foreground">{formatRate(u.effectiveRateCnyPerHkd, 4)}</span> CNY/HKD</span>
                          <span>成本汇率 <span class="num text-foreground">{formatRate(u.costRateCnyPerHkd, 4)}</span> CNY/HKD</span>
                          <span>结算日 <span class="num text-foreground">{u.settlementDate}</span></span>
                        </div>
                        <div class="overflow-x-auto border border-border bg-card">
                          <table class="w-full text-left text-xs">
                            <thead class="border-b border-border bg-surface-subtle/50 font-body text-muted-foreground">
                              <tr>
                                <th class="px-3 py-1">来源批次</th>
                                <th class="px-2 py-1 text-right">分摊 HKD</th>
                                <th class="px-2 py-1 text-right">批次单价 (CNY/HKD)</th>
                                <th class="px-2 py-1 text-right">分摊成本 CNY</th>
                                <th class="px-2 py-1 text-right">实现 CNY</th>
                                <th class="px-3 py-1 text-right">成本差 CNY</th>
                              </tr>
                            </thead>
                            <tbody class="divide-y divide-border">
                              {#each u.allocations as a (`${a.batchCode}-${a.legIndex}`)}
                                <tr>
                                  <td class="num px-3 py-1.5 font-mono font-medium">{a.batchCode}</td>
                                  <td class="num px-2 py-1.5 text-right font-mono">{formatQty(a.allocatedHkd, 2)}</td>
                                  <td class="num px-2 py-1.5 text-right font-mono text-muted-foreground">{formatRate(a.unitCostCny, 6)}</td>
                                  <td class="num px-2 py-1.5 text-right font-mono">{formatCNY(a.allocatedCostCny)}</td>
                                  <td class="num px-2 py-1.5 text-right font-mono">{formatCNY(a.realizedCny)}</td>
                                  <td class={cn("num px-3 py-1.5 text-right font-mono", pnlTextClass(a.pnlCny))}>
                                    {formatSignedCNY(a.pnlCny)}
                                  </td>
                                </tr>
                              {/each}
                            </tbody>
                          </table>
                        </div>
                      </div>
                    </td>
                  </tr>
                {/if}
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>
  {:else if subView === "usdt"}
    <!-- 2. USDT Direct-Spend Usages -->
    <div class="almanac-sheet overflow-hidden">
      <div class="almanac-rule-firm px-4 py-3 sm:px-6">
        <h2 class="font-display text-base font-semibold">USDT / USDC 加密卡直刷（ether.fi）</h2>
        <p class="font-body text-xs text-muted-foreground">
          直接扣减统一原池库存，按消费月的「上月末原池均价」结转成本。
        </p>
      </div>

      {#if reversedUSDT.length === 0}
        <p class="px-6 py-12 text-center font-body text-sm text-muted-foreground">暂无 USDT/USDC 直刷记录。</p>
      {:else}
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead class="border-b border-border bg-surface-subtle/50 font-body text-xs text-muted-foreground">
              <tr>
                <th class="px-4 py-2 sm:px-6">流水 / 期间</th>
                <th class="px-2.5 py-2">渠道 / 返现</th>
                <th class="px-2.5 py-2 text-right">毛扣 / 返现 / 净扣 USDC</th>
                <th class="px-2.5 py-2 text-right">消费 CNY</th>
                <th class="px-2.5 py-2 text-right">上月末均价 / 成本</th>
                <th class="px-2.5 py-2 text-right">成本差 / 比例</th>
                <th class="px-2.5 py-2">状态</th>
                <th class="px-4 py-2 text-right sm:px-6">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              {#each reversedUSDT as u (u.id)}
                <tr class="hover:bg-surface-subtle/40">
                  <td class="px-4 py-2.5 whitespace-nowrap sm:px-6">
                    <div class="flex items-center gap-1.5">
                      <span class="num font-mono font-medium text-foreground">{u.usageCode}</span>
                      <span class="num font-mono text-xs text-muted-foreground">{u.periodInput}</span>
                    </div>
                    <p class="font-body text-xs text-muted-foreground">
                      取价 <span class="num">{u.pricingPeriodCode}</span>
                      {#if u.ledgerTxCount} · 账本 {u.ledgerTxCount} 笔{/if}
                    </p>
                    {#if u.note}
                      <p class="max-w-48 truncate font-body text-xs text-muted-foreground" title={u.note}>{u.note}</p>
                    {/if}
                  </td>
                  <td class="px-2.5 py-2.5 whitespace-nowrap">
                    <span class="font-display font-medium text-foreground">{u.channelCode}</span>
                    <div class="text-xs text-muted-foreground">
                      <span class="num">{formatCashbackRatePct(u.appliedCashbackRate)}</span>
                      {#if u.isCashbackRateLocked}
                        <Badge variant="outline" class="ml-1 text-[10px]">锁定</Badge>
                      {/if}
                    </div>
                  </td>
                  <td class="num px-2.5 py-2.5 text-right font-mono whitespace-nowrap">
                    <div class="font-medium text-foreground">{formatQty(u.netUsdc, 3)}</div>
                    <div class="text-[11px] text-muted-foreground">
                      毛 {formatQty(u.grossUsdc, 3)} · 返 -{formatQty(u.cashbackUsdc, 2)}
                    </div>
                  </td>
                  <td class="num px-2.5 py-2.5 text-right font-mono whitespace-nowrap">
                    <div>{formatCNY(u.spendCny)}</div>
                    <div class="text-[11px] text-muted-foreground">实率 {formatRate(u.effectiveRateCny, 4)}</div>
                  </td>
                  <td class="num px-2.5 py-2.5 text-right font-mono whitespace-nowrap">
                    <div>{u.netCostCny ? formatCNY(u.netCostCny) : "—"}</div>
                    <div class="text-[11px] text-muted-foreground">均价 {formatRate(u.prevMonthUnitCost, 4)}</div>
                  </td>
                  <td class="num px-2.5 py-2.5 text-right font-mono whitespace-nowrap">
                    <div class={pnlTextClass(u.costDiffCny)}>{formatSignedCNY(u.costDiffCny)}</div>
                    {#if u.costDiffPct}
                      <div class={cn("text-xs", pnlTextClass(u.costDiffPct))}>{formatSignedPct(u.costDiffPct)}</div>
                    {/if}
                  </td>
                  <td class="px-2.5 py-2.5 whitespace-nowrap">
                    <Badge variant={checkBadgeVariant(u.checkStatusCode)}>{u.checkStatus}</Badge>
                  </td>
                  <td class="px-4 py-2.5 text-right whitespace-nowrap sm:px-6">
                    <div class="inline-flex items-center gap-1">
                      <Button type="button" variant="ghost" size="icon-sm" onclick={() => onEditUSDT(u)} aria-label={`编辑 ${u.usageCode}`}>
                        <Pencil class="size-3.5" aria-hidden="true" />
                      </Button>
                      <Button type="button" variant="ghost" size="icon-sm" onclick={() => onDeleteUSDT(u)} aria-label={`删除 ${u.usageCode}`}>
                        <Trash2 class="size-3.5 text-destructive-muted" aria-hidden="true" />
                      </Button>
                    </div>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>
  {:else}
    <!-- 3. Full FIFO Allocation Audit Ledger -->
    <div class="almanac-sheet overflow-hidden">
      <div class="almanac-rule-firm px-4 py-3 sm:px-6">
        <h2 class="font-display text-base font-semibold">HKD 资金分摊审计明细</h2>
        <p class="font-body text-xs text-muted-foreground">
          引擎每次实时计算生成。展示每笔 HKD 消费/换汇如何匹配到具体出金批次及其单位成本。
        </p>
      </div>

      {#if reversedAllocs.length === 0}
        <p class="px-6 py-12 text-center font-body text-sm text-muted-foreground">暂无已入账的 HKD 分摊记录。</p>
      {:else}
        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="border-b border-border bg-surface-subtle/50 font-body text-muted-foreground">
              <tr>
                <th class="px-4 py-2 sm:px-6">去向流水</th>
                <th class="px-2 py-2">结算日</th>
                <th class="px-2 py-2">类型 / 渠道</th>
                <th class="px-2 py-2">出金批次</th>
                <th class="px-2 py-2">方式</th>
                <th class="px-2 py-2 text-right">分摊 HKD</th>
                <th class="px-2 py-2 text-right">批次单价</th>
                <th class="px-2 py-2 text-right">分摊成本 CNY</th>
                <th class="px-2 py-2 text-right">实现 CNY</th>
                <th class="px-4 py-2 text-right sm:px-6">成本差 / 比例</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              {#each reversedAllocs as a (`${a.usageCode}-${a.batchCode}-${a.legIndex}`)}
                <tr class="hover:bg-surface-subtle/40">
                  <td class="num px-4 py-2 font-mono font-medium sm:px-6">{a.usageCode}</td>
                  <td class="num px-2 py-2 font-mono text-muted-foreground">{a.settlementDate}</td>
                  <td class="px-2 py-2 font-body">
                    {HKD_USAGE_TYPE_LABELS[a.usageType as OfframpHKDUsageType] ?? a.usageType}
                    {#if a.channelCode}<span class="ml-1 text-muted-foreground">· {a.channelCode}</span>{/if}
                  </td>
                  <td class="num px-2 py-2 font-mono">{a.batchCode}</td>
                  <td class="px-2 py-2">
                    <Badge variant={a.mode === "pinned" ? "outline" : "info"} class="text-[10px]">
                      {a.mode === "pinned" ? "原批次" : "FIFO"}
                      {#if a.splitCount > 1} {a.legIndex}/{a.splitCount}{/if}
                    </Badge>
                  </td>
                  <td class="num px-2 py-2 text-right font-mono">{formatQty(a.allocatedHkd, 2)}</td>
                  <td class="num px-2 py-2 text-right font-mono text-muted-foreground">{formatRate(a.unitCostCny, 6)}</td>
                  <td class="num px-2 py-2 text-right font-mono text-muted-foreground">{formatCNY(a.allocatedCostCny)}</td>
                  <td class="num px-2 py-2 text-right font-mono">{formatCNY(a.realizedCny)}</td>
                  <td class={cn("num px-4 py-2 text-right font-mono sm:px-6", pnlTextClass(a.pnlCny))}>
                    {formatSignedCNY(a.pnlCny)} ({formatSignedPct(a.costDiffPct)})
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>
  {/if}
</div>
