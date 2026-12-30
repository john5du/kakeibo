<script lang="ts">
  import { Globe, Sparkles } from "@lucide/svelte";

  import { Input } from "@/components/ui/input";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import { preferredForeignCurrency, type EntryDraft } from "@/lib/entry";
  import { entryAmountError, formatImpliedRate } from "@/lib/format";
  import type { Account, NoteSuggestion } from "@/lib/types";

  let {
    draft = $bindable(),
    availableAccounts,
    currencyChoices,
    isTrip,
    recurring = false,
    suggestions = [],
    invalid,
    noteId,
    foreignId,
    errorId
  }: {
    draft: EntryDraft;
    availableAccounts: Account[];
    currencyChoices: string[];
    isTrip: boolean;
    recurring?: boolean;
    suggestions?: NoteSuggestion[];
    invalid: boolean;
    noteId: string;
    foreignId: string;
    errorId: string;
  } = $props();

  const selectedAccount = $derived(
    availableAccounts.find((a) => String(a.id) === draft.accountId)
  );

  const impliedRate = $derived(
    draft.showForeign && !entryAmountError(draft.amountCny, draft.foreignAmount)
      ? formatImpliedRate(draft.amountCny, draft.foreignAmount, draft.foreignCurrency)
      : null
  );

  function handleAccountChange(nextId: string) {
    draft.accountId = nextId;
    const currency = preferredForeignCurrency(selectedAccount);
    if (currency) {
      draft.showForeign = true;
      draft.foreignCurrency = currency;
    }
  }
</script>

<div class="space-y-1.5">
  <span class="block font-body text-sm font-medium text-foreground">
    {isTrip ? "支付账户" : "账户"}
  </span>
  <Select
    value={draft.accountId}
    disabled={!availableAccounts.length}
    onValueChange={handleAccountChange}
    items={availableAccounts.map((a) => ({
      value: String(a.id),
      label: `${a.name} (${a.defaultCurrency})`
    }))}
  >
    <SelectTrigger aria-label={isTrip ? "选择支付账户" : "选择账户"}>
      <span>
        {#if selectedAccount}
          {selectedAccount.name}
          <span class="ml-1.5 font-mono text-xs text-muted-foreground">
            {selectedAccount.defaultCurrency}
          </span>
        {:else}
          {availableAccounts.length ? "请选择账户" : "暂无可用账户"}
        {/if}
      </span>
    </SelectTrigger>
    <SelectContent>
      {#each availableAccounts as acc (acc.id)}
        <SelectItem value={String(acc.id)} label={acc.name}>
          <span class="flex w-full items-center justify-between gap-2">
            <span>
              {acc.name}
              {#if !acc.isActive}
                <span class="ml-1 text-xs text-muted-foreground">（已停用）</span>
              {/if}
            </span>
            <span class="font-mono text-xs text-muted-foreground">
              {acc.defaultCurrency}
            </span>
          </span>
        </SelectItem>
      {/each}
    </SelectContent>
  </Select>
  {#if !availableAccounts.length}
    <p class="text-sm text-muted-foreground">请先在设置中启用或新增账户。</p>
  {/if}
</div>

<div class="space-y-1.5">
  <label for={noteId} class="block font-body text-sm font-medium text-foreground">
    备注（选填）
  </label>
  <Input
    id={noteId}
    type="text"
    placeholder={recurring ? "例如：房租、工资、会员订阅" : isTrip ? "例如：酒店住宿、JR Pass、特色晚餐…" : "例如：午餐、停车费、话费…"}
    bind:value={draft.note}
  />
  {#if suggestions.length > 0}
    <div class="flex flex-wrap items-center gap-1.5 pt-1">
      <span class="inline-flex items-center gap-1 font-body text-xs text-muted-foreground">
        <Sparkles class="size-3" aria-hidden="true" />
        常用
      </span>
      {#each suggestions as item (item.note)}
        <button
          type="button"
          onclick={() => (draft.note = item.note)}
          title={item.note}
          class="surface-transition focus-ring min-h-8 min-w-0 max-w-full truncate rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-body text-xs text-foreground hover:border-rule-2 hover:bg-surface-hover sm:min-h-7 sm:py-0.5"
        >
          {item.note}
        </button>
      {/each}
    </div>
  {/if}
</div>

<div class="border-t border-border pt-3.5">
  <div class="flex items-center justify-between gap-2">
    <span class="inline-flex items-center gap-1.5 font-body text-sm font-medium text-foreground">
      <Globe class="size-3.5 text-muted-foreground" aria-hidden="true" />
      外币金额（选填）
    </span>
    <button
      type="button"
      aria-expanded={draft.showForeign}
      onclick={() => {
        draft.showForeign = !draft.showForeign;
        if (!draft.showForeign) draft.foreignAmount = "";
      }}
      class="focus-ring whitespace-nowrap px-2 py-0.5 font-display text-sm text-muted-foreground underline decoration-border underline-offset-4 hover:text-foreground hover:decoration-primary-signal pointer-coarse:-my-1.5"
    >
      {draft.showForeign ? "收起" : "展开填写"}
    </button>
  </div>

  {#if draft.showForeign}
    <div class="mt-3 grid grid-cols-[minmax(0,1fr)_6.75rem] gap-2.5 sm:grid-cols-2">
      <div class="min-w-0 space-y-1">
        <label for={foreignId} class="block font-body text-sm text-muted-foreground">
          原币金额<span class="hidden text-xs sm:inline">（最多 4 位小数）</span>
        </label>
        <Input
          id={foreignId}
          aria-invalid={invalid}
          aria-describedby={invalid ? errorId : undefined}
          type="text"
          inputmode="decimal"
          placeholder={isTrip ? "例如：19.38" : "例如：6.88"}
          bind:value={draft.foreignAmount}
          size="sm"
          class="num font-mono"
        />
      </div>

      <div class="min-w-0 space-y-1">
        <span class="block font-body text-sm text-muted-foreground">原币币种</span>
        <Select
          value={draft.foreignCurrency}
          onValueChange={(v) => (draft.foreignCurrency = v)}
          items={currencyChoices.map((c) => ({ value: c, label: c }))}
        >
          <SelectTrigger size="sm" aria-label="选择外币币种">
            <span class="font-mono">{draft.foreignCurrency}</span>
          </SelectTrigger>
          <SelectContent>
            {#each currencyChoices as cur (cur)}
              <SelectItem value={cur} label={cur}>
                <span class="font-mono">{cur}</span>
              </SelectItem>
            {/each}
          </SelectContent>
        </Select>
      </div>
    </div>

    {#if impliedRate}
      <p class="mt-2 font-body text-sm text-info-muted">
        隐含汇率：<span class="num font-mono text-xs">{impliedRate}</span>
      </p>
    {/if}
  {/if}
</div>
