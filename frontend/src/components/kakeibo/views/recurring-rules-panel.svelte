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
  import { formatCNY, formatForeign, formatFullDateTime, ledgerTimezoneLabel, splitTransactionFee } from "@/lib/format";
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
    const feeSplit = splitTransactionFee(rule.amountCny, rule.feeCny);
    return { rule, category, account, label, unavailable, feeSplit };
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

<section class="recurring-panel space-y-2.5">
  <div class="flex items-center justify-between gap-3">
    <div class="flex min-w-0 flex-wrap items-baseline gap-x-2.5 gap-y-0.5">
      <h2 class="font-display text-base font-semibold text-foreground">每月自动记账</h2>
      {#if rules?.length}
        <span class="text-xs text-muted-foreground">已启用 <span class="num">{activeCount} / {rules.length}</span></span>
      {/if}
    </div>
    <Button type="button" size="sm" class="shrink-0" disabled={busy} onclick={() => openEditor(null)}>
      <Plus class="size-3.5" aria-hidden="true" />
      添加规则
    </Button>
  </div>

  <div class="almanac-sheet overflow-hidden">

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
      {#each rows as { rule, category, account, label, unavailable, feeSplit } (rule.id)}
        <li
          class={cn(
            "rule-row surface-transition px-4 py-3.5 text-sm hover:bg-surface-subtle/40 sm:px-5 sm:py-4",
            !rule.isActive && "bg-surface-subtle/35"
          )}
        >
          <div class="rule-main flex items-start justify-between gap-3">
            <div class="details min-w-0 flex-1 space-y-1 [overflow-wrap:anywhere]">
              <div class="flex flex-wrap items-center gap-x-1.5 gap-y-1">
                <span class={cn("font-display font-semibold leading-snug text-foreground", !rule.isActive && "text-muted-foreground")}>
                  {#if category?.emoji}<span class="mr-0.5" aria-hidden="true">{category.emoji}</span>{/if}{label}
                </span>
                {#if !rule.isActive}<Badge variant="outline">已暂停</Badge>{/if}
              </div>
              <div class="rule-meta flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
                <span>{rule.direction === "income" ? "收入" : "支出"}{rule.note && category ? ` · ${category.name}` : ""}</span>
                {#if account?.name}
                  <Badge variant="secondary" class="px-1.5 py-0.5">{account.name}</Badge>
                {/if}
              </div>
            </div>

            <div class="amount num shrink-0 space-y-0.5 text-right">
              <div
                class={cn(
                  "amount-cny text-[0.9375rem] font-medium leading-snug",
                  !rule.isActive
                    ? "text-muted-foreground"
                    : rule.direction === "income"
                      ? "text-success-muted"
                      : "text-foreground"
                )}
              >
                {rule.direction === "expense" ? "−" : "+"}{formatCNY(rule.amountCny)}
              </div>
              {#if feeSplit?.hasFee}
                <div class="text-xs text-muted-foreground">
                  {formatCNY(feeSplit.actualCny)} + 手续费 {formatCNY(feeSplit.feeCny)}
                </div>
              {/if}
              {#if rule.foreignAmount && rule.foreignCurrency}
                <div class={cn("text-xs", rule.isActive ? "text-info-muted" : "text-muted-foreground")}>
                  {formatForeign(rule.foreignAmount, rule.foreignCurrency)}
                </div>
              {/if}
            </div>
          </div>

          {#if unavailable}
            <p class="unavailable mt-2 border-l-2 border-warning bg-warning-soft/65 px-2.5 py-1 text-xs leading-relaxed text-warning-muted">
              分类或账户已停用，请编辑规则后再启用。
            </p>
          {/if}

          <div class="rule-footer mt-2.5 flex items-center justify-between gap-x-2 gap-y-1.5 border-t border-dashed border-border pt-2">
            <div class="schedule min-w-0 space-y-0.5">
              <div class="schedule-time flex items-center gap-1.5 text-xs font-medium text-foreground">
                <CalendarClock class="schedule-icon size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
                <span>每月 <span class="num">{rule.dayOfMonth}</span> 日 <span class="num">{rule.timeOfDay}</span></span>
              </div>
              {#if rule.nextRunAt}
                <div class="text-xs text-muted-foreground">
                  下次 <time class="num whitespace-nowrap" datetime={rule.nextRunAt}>{formatFullDateTime(rule.nextRunAt)}</time>
                </div>
              {/if}
            </div>

            <div class="actions flex shrink-0 items-center justify-end text-muted-foreground">
              <Switch checked={rule.isActive} disabled={busy || unavailable} class="rule-switch"
                title={rule.isActive ? "暂停" : "恢复"} aria-label={`启用自动记账 ${label}`}
                onCheckedChange={(active) => toggle(rule, active)} />
              <div class="action-buttons flex items-center">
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
            </div>
          </div>
        </li>
      {/each}
    </ul>
  {/if}

  <p class="border-t border-border bg-surface-subtle/50 px-4 py-3 text-xs leading-relaxed text-muted-foreground sm:px-5 sm:text-sm">
    每月按账本时区{ledgerTimezoneLabel()}记入主账本。若当月没有指定日期，改在月末记账。暂停期间不补记。
  </p>
  </div>
</section>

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
  .recurring-panel {
    container-type: inline-size;
  }
  .action-buttons {
    margin-right: -0.5rem;
  }
  @media (pointer: coarse) {
    .action-buttons {
      margin-right: -0.75rem;
    }
  }
  @container (width < 42rem) {
    @media (pointer: coarse) {
      .actions {
        margin-block: -0.375rem;
      }
    }
  }
  @container (width < 22rem) {
    .rule-footer {
      flex-wrap: wrap;
    }
    .schedule {
      flex: 1 0 100%;
    }
    .actions {
      flex: 1 0 100%;
      justify-content: space-between;
    }
  }
  @container (width >= 42rem) {
    .rule-row {
      display: grid;
      grid-template-areas: "details schedule amount actions";
      grid-template-columns: minmax(0, 1.3fr) minmax(10.5rem, 1fr) minmax(8rem, auto) auto;
      align-items: center;
      column-gap: var(--space-md);
    }
    .rule-main,
    .rule-footer {
      display: contents;
    }
    .details { grid-area: details; }
    .schedule { grid-area: schedule; }
    .amount { grid-area: amount; }
    .actions {
      grid-area: actions;
      gap: 0.25rem;
    }
    .action-buttons {
      gap: 0.25rem;
    }
    .actions :global(.rule-switch) {
      margin-right: 0.25rem;
    }
    .rule-meta,
    .amount-cny,
    .schedule-time {
      font-size: var(--text-sm);
    }
    .schedule-time {
      font-weight: 400;
    }
    .schedule-icon {
      display: none;
    }
    .unavailable {
      grid-column: 1 / -1;
      margin-top: 0.25rem;
      border-left: 0;
      background: transparent;
      padding: 0;
    }
  }
</style>
