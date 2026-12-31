<script lang="ts">
  import { untrack } from "svelte";
  import {
    ChevronDown,
    ChevronUp,
    KeyRound,
    RefreshCw,
    RotateCcw,
    Search,
    Smartphone
  } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import { Badge, type BadgeVariant } from "@/components/ui/badge";
  import Pagination from "@/components/kakeibo/pagination.svelte";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import { fetchOperationLogs } from "@/lib/api";
  import { formatDateTimeWithSeconds } from "@/lib/format";
  import type {
    OperationLog,
    OperationLogFilterParams,
    OperationLogListResult,
    OperationResourceType,
    OperationSource
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const PAGE_SIZE = 50;

  const SOURCE_OPTIONS: { value: string; label: string }[] = [
    { value: "all", label: "全部来源" },
    { value: "web", label: "网页端" },
    { value: "recurring", label: "自动记账" },
    { value: "shortcut", label: "快捷指令" },
    { value: "import", label: "批量导入" }
  ];

  const RESOURCE_OPTIONS: { value: string; label: string }[] = [
    { value: "all", label: "全部模块" },
    { value: "transaction", label: "主账流水" },
    { value: "recurring_rule", label: "自动记账规则" },
    { value: "trip", label: "旅行账本" },
    { value: "trip_expense", label: "旅行明细" },
    { value: "category", label: "分类" },
    { value: "account", label: "账户" },
    { value: "settings", label: "账本配置" },
    { value: "api_token", label: "指令 Token" },
    { value: "offramp", label: "出金资金池" },
    { value: "import", label: "批量导入" }
  ];

  const ACTION_META: Record<string, { label: string; variant: BadgeVariant }> = {
    "transaction.create": { label: "新增流水", variant: "success" },
    "transaction.update": { label: "编辑流水", variant: "info" },
    "transaction.delete": { label: "删除流水", variant: "destructive" },
    "recurring_rule.create": { label: "新增自动记账", variant: "success" },
    "recurring_rule.update": { label: "更新自动记账", variant: "info" },
    "recurring_rule.delete": { label: "删除自动记账", variant: "destructive" },
    "trip.create": { label: "新建旅行", variant: "success" },
    "trip.update": { label: "编辑旅行", variant: "info" },
    "trip.delete": { label: "删除旅行", variant: "destructive" },
    "trip.settle": { label: "旅行结账", variant: "info" },
    "trip.unsettle": { label: "撤销结账", variant: "warning" },
    "trip_expense.create": { label: "新增旅行明细", variant: "success" },
    "trip_expense.update": { label: "编辑旅行明细", variant: "info" },
    "trip_expense.delete": { label: "删除旅行明细", variant: "destructive" },
    "category.create": { label: "新增分类", variant: "success" },
    "category.update": { label: "更新分类", variant: "info" },
    "category.delete": { label: "删除分类", variant: "destructive" },
    "category.reorder": { label: "分类排序", variant: "secondary" },
    "account.create": { label: "新增账户", variant: "success" },
    "account.update": { label: "更新账户", variant: "info" },
    "account.delete": { label: "删除账户", variant: "destructive" },
    "account.reorder": { label: "账户排序", variant: "secondary" },
    "settings.update": { label: "更新配置", variant: "info" },
    "token.create": { label: "生成 Token", variant: "success" },
    "token.revoke": { label: "吊销 Token", variant: "warning" },
    "token.delete": { label: "删除 Token", variant: "destructive" },
    "import.bundle": { label: "批量导入", variant: "success" },
    "offramp.import": { label: "导入出金台账", variant: "success" },
    "offramp_cost_period.create": { label: "新增成本期次", variant: "success" },
    "offramp_cost_period.update": { label: "更新成本期次", variant: "info" },
    "offramp_cost_period.delete": { label: "删除成本期次", variant: "destructive" },
    "offramp_batch.create": { label: "新增出金批次", variant: "success" },
    "offramp_batch.update": { label: "更新出金批次", variant: "info" },
    "offramp_batch.delete": { label: "删除出金批次", variant: "destructive" },
    "offramp_hkd_usage.create": { label: "新增 HKD 去向", variant: "success" },
    "offramp_hkd_usage.update": { label: "更新 HKD 去向", variant: "info" },
    "offramp_hkd_usage.delete": { label: "删除 HKD 去向", variant: "destructive" },
    "offramp_usdt_usage.create": { label: "新增直刷消费", variant: "success" },
    "offramp_usdt_usage.update": { label: "更新直刷消费", variant: "info" },
    "offramp_usdt_usage.delete": { label: "删除直刷消费", variant: "destructive" },
    "offramp_hkd_usage.batch_create": { label: "批量新增 HKD 去向", variant: "success" },
    "offramp_usdt_usage.batch_create": { label: "批量新增直刷消费", variant: "success" },
    "offramp_channel.create": { label: "新增消费渠道", variant: "success" },
    "offramp_channel.update": { label: "更新消费渠道", variant: "info" },
    "offramp_channel.delete": { label: "删除消费渠道", variant: "destructive" },
    "offramp_cashback_rule.create": { label: "新增返现规则", variant: "success" },
    "offramp_cashback_rule.update": { label: "更新返现规则", variant: "info" },
    "offramp_cashback_rule.delete": { label: "删除返现规则", variant: "destructive" },
    "offramp_reconciliation.create": { label: "新增返现核对", variant: "success" },
    "offramp_reconciliation.update": { label: "更新返现核对", variant: "info" },
    "offramp_reconciliation.delete": { label: "删除返现核对", variant: "destructive" },
    "offramp_settings.update": { label: "更新出金参数", variant: "info" }
  };

  let {
    refreshSignal = 0
  }: {
    refreshSignal?: number;
  } = $props();

  let filterSource = $state<string>("all");
  let filterResource = $state<string>("all");
  let searchInput = $state<string>("");
  let appliedQuery = $state<string>("");
  let page = $state<number>(1);
  let panel: HTMLElement;

  let loading = $state<boolean>(true);
  let refreshing = $state<boolean>(false);
  let error = $state<string | null>(null);
  let result = $state<OperationLogListResult | null>(null);
  let expanded = $state<Record<number, boolean>>({});
  let requestSeq = 0;

  $effect(() => {
    const trimmed = searchInput.trim();
    const timer = window.setTimeout(() => {
      if (appliedQuery !== trimmed) {
        appliedQuery = trimmed;
        page = 1;
      }
    }, 260);
    return () => window.clearTimeout(timer);
  });

  const filterParams = $derived.by<OperationLogFilterParams>(() => {
    const params: OperationLogFilterParams = {
      page,
      pageSize: PAGE_SIZE
    };
    if (filterSource !== "all") {
      params.source = filterSource as OperationSource;
    }
    if (filterResource !== "all") {
      params.resourceType = filterResource as OperationResourceType;
    }
    if (appliedQuery) {
      params.q = appliedQuery;
    }
    return params;
  });

  const hasActiveFilters = $derived(
    filterSource !== "all" || filterResource !== "all" || appliedQuery !== ""
  );

  const selectedSourceLabel = $derived(
    SOURCE_OPTIONS.find((item) => item.value === filterSource)?.label ?? "全部来源"
  );
  const selectedResourceLabel = $derived(
    RESOURCE_OPTIONS.find((item) => item.value === filterResource)?.label ?? "全部模块"
  );

  const totalPages = $derived(
    result ? Math.max(1, Math.ceil(result.total / result.pageSize)) : 1
  );

  const displayItems = $derived(
    (result?.items ?? []).map((item) => ({
      item,
      meta: actionBadge(item.action)
    }))
  );

  async function loadLogs(params: OperationLogFilterParams, isManualRefresh = false) {
    const seq = ++requestSeq;
    error = null;
    if (result === null) {
      loading = true;
    } else if (isManualRefresh) {
      refreshing = true;
    }
    try {
      const next = await fetchOperationLogs(params);
      if (seq !== requestSeq) return;
      result = next;
    } catch (err) {
      if (seq !== requestSeq) return;
      error = err instanceof Error ? err.message : "加载操作日志失败";
    } finally {
      if (seq === requestSeq) {
        loading = false;
        refreshing = false;
      }
    }
  }

  $effect(() => {
    const params = filterParams;
    void refreshSignal;
    untrack(() => {
      void loadLogs(params);
    });
  });

  function changePage(next: number) {
    page = Math.max(1, Math.min(totalPages, next));
    panel.scrollIntoView({ block: "start" });
  }

  function resetFilters() {
    filterSource = "all";
    filterResource = "all";
    searchInput = "";
    appliedQuery = "";
    page = 1;
  }

  function actionBadge(action: string): { label: string; variant: BadgeVariant } {
    return ACTION_META[action] ?? { label: action, variant: "outline" };
  }

  function hasDetail(log: OperationLog): boolean {
    return Boolean(log.detail && Object.keys(log.detail).length > 0);
  }

  function toggleDetail(id: number) {
    expanded[id] = !expanded[id];
  }
</script>

<section bind:this={panel} class="space-y-2.5">
  <!-- Header -->
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div class="flex items-baseline gap-2">
      <h2 class="font-display text-base font-semibold text-foreground">操作日志</h2>
      {#if result}
        <span class="num font-mono text-xs text-muted-foreground" aria-live="polite">{result.total} 条</span>
      {/if}
    </div>

    <Button
      type="button"
      variant="outline"
      size="sm"
      disabled={loading || refreshing}
      onclick={() => loadLogs(filterParams, true)}
    >
      <RefreshCw class={cn("size-3.5", refreshing && "animate-spin")} aria-hidden="true" />
      <span>刷新</span>
    </Button>
  </div>

  <div class="almanac-sheet overflow-hidden">
  <!-- Filter Bar -->
  <div class="grid grid-cols-2 items-center gap-2 border-b border-border bg-surface-subtle/40 px-4 py-3 sm:px-5 lg:flex">
    <div class="min-w-0 lg:w-32">
      <Select
        value={filterSource}
        onValueChange={(v) => {
          filterSource = v;
          page = 1;
        }}
      >
        <SelectTrigger size="sm" aria-label="按来源筛选">
          <span>{selectedSourceLabel}</span>
        </SelectTrigger>
        <SelectContent>
          {#each SOURCE_OPTIONS as opt (opt.value)}
            <SelectItem value={opt.value} label={opt.label}>{opt.label}</SelectItem>
          {/each}
        </SelectContent>
      </Select>
    </div>

    <div class="min-w-0 lg:w-36">
      <Select
        value={filterResource}
        onValueChange={(v) => {
          filterResource = v;
          page = 1;
        }}
      >
        <SelectTrigger size="sm" aria-label="按模块筛选">
          <span>{selectedResourceLabel}</span>
        </SelectTrigger>
        <SelectContent>
          {#each RESOURCE_OPTIONS as opt (opt.value)}
            <SelectItem value={opt.value} label={opt.label}>{opt.label}</SelectItem>
          {/each}
        </SelectContent>
      </Select>
    </div>

    <div class="col-span-2 flex min-w-0 flex-1 items-center gap-2">
      <div class="relative min-w-0 flex-1 sm:max-w-sm">
        <Search
          class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
          aria-hidden="true"
        />
        <Input
          type="search"
          size="sm"
          bind:value={searchInput}
          placeholder="搜索摘要、备注或 IP"
          aria-label="搜索操作日志"
          class="pl-8"
        />
      </div>

      {#if hasActiveFilters}
        <Button type="button" variant="ghost" size="sm" onclick={resetFilters}>
          <RotateCcw class="size-3.5" aria-hidden="true" />
          <span>重置</span>
        </Button>
      {/if}
    </div>
  </div>

  <!-- Body -->
  {#if loading}
    <div class="flex items-center justify-center gap-2 py-12 font-body text-sm text-muted-foreground">
      <Spinner class="size-4" />
      <span>正在加载操作日志…</span>
    </div>
  {:else if error}
    <ErrorPanel embedded {error} title="加载操作日志失败" reset={() => loadLogs(filterParams, true)} />
  {:else if !result || result.items.length === 0}
    <div class="px-4 py-12 text-center font-body text-sm text-muted-foreground">
      {hasActiveFilters ? "没有匹配当前筛选条件的操作日志。" : "暂无操作日志。修改账本或使用快捷指令后，记录会显示在这里。"}
    </div>
  {:else}
    <div class="divide-y divide-border">
      {#each displayItems as { item, meta } (item.id)}
        <div class="surface-transition space-y-2 px-4 py-2.5 hover:bg-surface-subtle/40 sm:px-5 sm:py-3.5">
          <div class="flex flex-col gap-1 sm:flex-row sm:items-start sm:justify-between sm:gap-4">
            <div class="min-w-0 flex-1 space-y-1.5">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="num mr-1 font-mono text-xs text-muted-foreground max-[360px]:w-full">
                  {formatDateTimeWithSeconds(item.occurredAt)}
                </span>

                <Badge variant={meta.variant}>{meta.label}</Badge>

                {#if item.source === "shortcut"}
                  <Badge variant="info" class="gap-1">
                    <Smartphone class="size-3 shrink-0" aria-hidden="true" />
                    <span>快捷指令</span>
                  </Badge>
                  {#if item.apiTokenName}
                    <Badge
                      variant="default"
                      class="gap-1"
                      title={item.apiTokenPrefix ? `Token 前缀：${item.apiTokenPrefix}…` : undefined}
                    >
                      <KeyRound class="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
                      <span>{item.apiTokenName}</span>
                    </Badge>
                  {:else}
                    <Badge variant="outline">管理员密钥</Badge>
                  {/if}
                {:else if item.source === "import"}
                  <Badge variant="outline">批量导入</Badge>
                {:else if item.source === "recurring"}
                  <Badge variant="outline">自动记账</Badge>
                {:else}
                  <Badge variant="secondary">网页端</Badge>
                {/if}
              </div>

              <p class="[overflow-wrap:anywhere] font-body text-sm text-foreground">
                {item.summary}
              </p>
            </div>

            <div class="flex min-w-0 items-center justify-between gap-2 sm:max-w-[45%] sm:justify-end">
              {#if item.remoteAddr}
                <span class="num text-xs text-muted-foreground [overflow-wrap:anywhere]" title="请求来源 IP">
                  {item.remoteAddr}
                </span>
              {/if}

              {#if hasDetail(item)}
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  class="ml-auto shrink-0 px-2 text-sm text-muted-foreground hover:text-foreground"
                  aria-expanded={Boolean(expanded[item.id])}
                  onclick={() => toggleDetail(item.id)}
                >
                  <span>详情</span>
                  {#if expanded[item.id]}
                    <ChevronUp class="size-3.5" aria-hidden="true" />
                  {:else}
                    <ChevronDown class="size-3.5" aria-hidden="true" />
                  {/if}
                </Button>
              {/if}
            </div>
          </div>

          {#if expanded[item.id] && item.detail}
            <pre class="whitespace-pre-wrap [overflow-wrap:anywhere] border border-border bg-surface-subtle/60 p-3 font-mono text-xs leading-relaxed text-foreground">{JSON.stringify(item.detail, null, 2)}</pre>
          {/if}
        </div>
      {/each}
    </div>

    {#if totalPages > 1}
      <Pagination {result} {page} {totalPages} onChange={changePage} class="bg-surface-subtle/40 px-4 py-3 sm:px-5" />
    {/if}
  {/if}
  </div>
</section>
