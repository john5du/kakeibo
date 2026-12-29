<script lang="ts">
  import { onMount } from "svelte";
  import { CalendarClock, Pencil, Plus, Trash2 } from "@lucide/svelte";
  import ErrorPanel from "@/components/error-panel.svelte";
  import TransactionDialog from "@/components/kakeibo/dialogs/transaction-dialog.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
  import Spinner from "@/components/ui/spinner.svelte";
  import Switch from "@/components/ui/switch.svelte";
  import { deleteRecurringRule, fetchRecurringRules, saveRecurringRule } from "@/lib/api";
  import { formatCNY, formatForeign, formatFullDateTime, ledgerTimezoneLabel } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import type { Account, Category, RecurringRule } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let { categories, accounts }: { categories: Category[]; accounts: Account[] } = $props();

  let rules = $state<RecurringRule[] | null>(null);
  let loadError = $state<string | null>(null);
  let editorOpen = $state(false);
  let editing = $state<RecurringRule | null>(null);
  let deleting = $state<RecurringRule | null>(null);
  let confirmOpen = $state(false);
  let busy = $state(false);
  let requestSeq = 0;

  const rows = $derived((rules ?? []).map((rule) => {
    const category = categories.find((c) => c.id === rule.categoryId);
    const account = accounts.find((a) => a.id === rule.accountId);
    const label = rule.note || category?.name || "自动记账";
    const unavailable = !category?.isActive || !account?.isActive;
    return { rule, category, account, label, unavailable };
  }));
  const activeCount = $derived(rows.filter(({ rule }) => rule.isActive).length);

  async function load() {
    const seq = ++requestSeq;
    try {
      const next = await fetchRecurringRules();
      if (seq !== requestSeq) return;
      rules = next;
      loadError = null;
    } catch (err) {
      if (seq === requestSeq) loadError = err instanceof Error ? err.message : "加载自动记账失败";
    }
  }

  onMount(() => {
    void load();
    return () => { requestSeq++; };
  });

  // Refresh after the next scheduled posting, including a same-minute save.
  $effect(() => {
    if (loadError) {
      const retry = window.setInterval(load, 30_000);
      return () => window.clearInterval(retry);
    }
    if (!rules) return;
    const next = Math.min(...rules.map((rule) => rule.nextRunAt ? Date.parse(rule.nextRunAt) : Infinity));
    if (!Number.isFinite(next)) return;
    const delay = Math.min(2_147_483_647, Math.max(5_000, next - Date.now() + 1_000));
    const timer = window.setTimeout(load, delay);
    return () => window.clearTimeout(timer);
  });

  function openEditor(rule: RecurringRule | null) {
    editing = rule;
    editorOpen = true;
  }

  async function toggle(rule: RecurringRule, isActive: boolean) {
    busy = true;
    try {
      await saveRecurringRule({ ...rule, isActive }, rule.id);
      emitToast({ level: "success", message: isActive ? "自动记账已恢复" : "自动记账已暂停" });
      await load();
    } catch (err) {
      emitToast({ level: "error", message: err instanceof Error ? err.message : "更新自动记账失败" });
    } finally {
      busy = false;
    }
  }

  async function remove() {
    if (!deleting) return;
    busy = true;
    try {
      await deleteRecurringRule(deleting.id);
      confirmOpen = false;
      deleting = null;
      emitToast({ level: "success", message: "已删除自动记账规则" });
      await load();
    } catch (err) {
      emitToast({ level: "error", message: err instanceof Error ? err.message : "删除自动记账失败" });
    } finally {
      busy = false;
    }
  }
</script>

<div class="almanac-sheet">
  <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-4 py-4 sm:px-6">
    <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1 max-[24rem]:flex-col">
      <h2 class="text-base">每月自动记账</h2>
      {#if rules?.length}
        <span class="text-xs text-muted-foreground">已启用 <span class="num">{activeCount} / {rules.length}</span></span>
      {/if}
    </div>
    <Button type="button" size="sm" disabled={busy} onclick={() => openEditor(null)}>
      <Plus class="size-3.5" aria-hidden="true" />
      添加规则
    </Button>
  </div>

  {#if loadError}
    <ErrorPanel embedded title="无法加载自动记账规则" error={loadError} reset={load} />
  {:else if !rules}
    <div class="flex items-center justify-center gap-2 py-10 text-sm text-muted-foreground" role="status">
      <Spinner class="size-4" />正在加载规则…
    </div>
  {:else if !rules.length}
    <div class="space-y-2 px-4 py-10 text-center text-sm sm:py-14">
      <CalendarClock class="mx-auto mb-3 size-7 text-muted-foreground" aria-hidden="true" />
      <h3 class="text-base">还没有自动记账规则</h3>
      <p class="text-muted-foreground">可以为工资、房租或订阅费分别设置记账日期和金额。</p>
    </div>
  {:else}
    <ul class="divide-y divide-border">
      {#each rows as { rule, category, account, label, unavailable } (rule.id)}
        <li class="rule-row grid items-center gap-x-3 gap-y-2 px-4 py-3 text-sm sm:px-6 sm:py-4">
          <div class="details min-w-0 space-y-1 [overflow-wrap:anywhere]">
            <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
              <span class="font-medium"><span aria-hidden="true">{category?.emoji ?? ""}</span> {label}</span>
              {#if !rule.isActive}<Badge variant="outline">已暂停</Badge>{/if}
            </div>
            <div class="flex flex-wrap items-center gap-x-2 gap-y-1 text-muted-foreground">
              <span>{rule.direction === "income" ? "收入" : "支出"}{rule.note && category ? ` · ${category.name}` : ""}</span>
              <Badge variant="secondary">{account?.name}</Badge>
            </div>
            {#if unavailable}
              <p class="text-xs text-warning-muted">分类或账户已停用，请编辑规则后再启用。</p>
            {/if}
          </div>

          <div class="schedule min-w-0 space-y-1">
            <div>每月 <span class="num">{rule.dayOfMonth}</span> 日 <span class="num">{rule.timeOfDay}</span></div>
            {#if rule.nextRunAt}
              <div class="text-xs text-muted-foreground">
                下次 <time class="num" datetime={rule.nextRunAt}>{formatFullDateTime(rule.nextRunAt)}</time>
              </div>
            {/if}
          </div>

          <div class="amount num space-y-1 text-right">
            <div class={cn("font-medium", rule.direction === "income" && "text-success-muted")}>
              {rule.direction === "expense" ? "−" : "+"}{formatCNY(rule.amountCny)}
            </div>
            {#if rule.foreignAmount && rule.foreignCurrency}
              <div class="text-xs text-info-muted">{formatForeign(rule.foreignAmount, rule.foreignCurrency)}</div>
            {/if}
          </div>

          <div class="actions flex items-center justify-end gap-1 text-muted-foreground">
            <Switch checked={rule.isActive} disabled={busy || unavailable} class="mr-1"
              title={rule.isActive ? "暂停" : "恢复"} aria-label={`启用自动记账 ${label}`}
              onCheckedChange={(active) => toggle(rule, active)} />
            <Button type="button" variant="ghost" size="icon-sm" disabled={busy} title="编辑"
              aria-label={`编辑自动记账 ${label}`} class="text-inherit hover:text-foreground" onclick={() => openEditor(rule)}>
              <Pencil class="size-3.5" aria-hidden="true" />
            </Button>
            <Button type="button" variant="ghost" size="icon-sm" disabled={busy} title="删除"
              aria-label={`删除自动记账 ${label}`} class="text-inherit hover:text-destructive-muted"
              onclick={() => { deleting = rule; confirmOpen = true; }}>
              <Trash2 class="size-3.5" aria-hidden="true" />
            </Button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}

  <p class="border-t border-border bg-surface-subtle/50 px-4 py-3 text-sm leading-relaxed text-muted-foreground sm:px-6">
    每月按账本时区{ledgerTimezoneLabel()}记入主账本。若当月没有指定日期，改在月末记账。暂停期间不补记。
  </p>
</div>

<TransactionDialog
  bind:open={editorOpen}
  recurring={{ rule: editing }}
  {categories}
  {accounts}
  onSaved={load}
/>
<ConfirmDialog
  bind:open={confirmOpen}
  title="删除自动记账规则"
  description={deleting
    ? `确定删除每月 ${deleting.dayOfMonth} 日 ${deleting.timeOfDay} 的「${deleting.note || formatCNY(deleting.amountCny)}」吗？已生成的流水会保留。`
    : "已生成的流水会保留。"}
  confirmLabel="确认删除"
  {busy}
  onConfirm={remove}
/>

<style>
  .rule-row {
    grid-template-areas: "details amount" "schedule actions";
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .details { grid-area: details; }
  .schedule { grid-area: schedule; }
  .amount { grid-area: amount; }
  .actions { grid-area: actions; margin-right: -0.5rem; }
  @media (width < 24rem) {
    .rule-row { grid-template-areas: "details amount" "schedule schedule" "actions actions"; }
    .actions { margin-block: -0.25rem; }
  }
  @media (width >= 48rem) {
    .rule-row {
      grid-template-areas: "details schedule amount actions";
      grid-template-columns: minmax(0, 1.3fr) minmax(11rem, 1fr) minmax(9rem, auto) auto;
      column-gap: var(--space-lg);
    }
  }
</style>
