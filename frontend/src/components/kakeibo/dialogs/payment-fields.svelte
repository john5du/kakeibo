<script lang="ts">
  import { tick, untrack } from "svelte";
  import { MediaQuery } from "svelte/reactivity";
  import { ChevronDown, Globe, Percent, Sparkles } from "@lucide/svelte";

  import { Badge } from "@/components/ui/badge";
  import { Input } from "@/components/ui/input";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Switch from "@/components/ui/switch.svelte";
  import { preferredForeignCurrency, type EntryDraft } from "@/lib/entry";
  import {
    calculateAccountFeeCents,
    entryAmountError,
    formatAccountFeeBadge,
    formatCentsToDecimal,
    formatCNY,
    formatImpliedRate,
    parseDecimalToCents,
    splitTransactionFee
  } from "@/lib/format";
  import type { Account, Direction, NoteSuggestion } from "@/lib/types";
  import { cn, prefersReducedMotion } from "@/lib/utils";

  let {
    draft = $bindable(),
    availableAccounts,
    currencyChoices,
    direction = "expense",
    recurring = false,
    enableSuggestions = false,
    suggestions = [],
    suggestionsLoading = false,
    hasNoteQuery = false,
    invalid,
    feeInvalid = false,
    noteId,
    feeId = "entry-fee-amount",
    foreignId,
    errorId
  }: {
    draft: EntryDraft;
    availableAccounts: Account[];
    currencyChoices: string[];
    direction?: Direction;
    recurring?: boolean;
    enableSuggestions?: boolean;
    suggestions?: NoteSuggestion[];
    suggestionsLoading?: boolean;
    hasNoteQuery?: boolean;
    invalid: boolean;
    feeInvalid?: boolean;
    noteId: string;
    feeId?: string;
    foreignId: string;
    errorId: string;
  } = $props();

  const isExpense = $derived(direction === "expense");
  const selectedAccount = $derived(
    availableAccounts.find((a) => String(a.id) === draft.accountId)
  );
  const mobile = new MediaQuery("(width < 48rem), (height < 30rem)");
  const manualOptions = $derived(mobile.current && isExpense && !selectedAccount?.feeEnabled);
  const selectedFeeBadge = $derived(formatAccountFeeBadge(selectedAccount));

  const amountCents = $derived(parseDecimalToCents(draft.amountCny));
  const currentFeeCents = $derived(
    draft.feeEnabled && draft.feeCny.trim() ? parseDecimalToCents(draft.feeCny) : 0
  );
  const ruleFee = $derived(
    isExpense && amountCents && amountCents > 0 && selectedAccount?.feeEnabled
      ? calculateAccountFeeCents(amountCents, selectedAccount)
      : null
  );
  const currentFeeSplit = $derived(
    isExpense && draft.feeEnabled ? splitTransactionFee(draft.amountCny, draft.feeCny) : null
  );

  const impliedRate = $derived(
    draft.showForeign && !entryAmountError(draft.amountCny, draft.foreignAmount)
      ? formatImpliedRate(draft.amountCny, draft.foreignAmount, draft.foreignCurrency)
      : null
  );
  const actualImpliedRate = $derived(
    impliedRate && currentFeeSplit?.hasFee
      ? formatImpliedRate(currentFeeSplit.actualCny, draft.foreignAmount, draft.foreignCurrency)
      : null
  );

  // Auto-calculate fee from the selected account rule for new entries (until manually overridden).
  $effect(() => {
    if (!isExpense) {
      untrack(() => {
        if (draft.feeEnabled || draft.feeCny) {
          draft.feeEnabled = false;
          draft.feeCny = "";
        }
      });
      return;
    }
    if (!draft.feeAuto) return;
    const nextFee = ruleFee?.feeCents ?? 0;
    untrack(() => {
      if (nextFee > 0) {
        const formatted = formatCentsToDecimal(nextFee);
        draft.feeEnabled = true;
        if (draft.feeCny !== formatted) {
          draft.feeCny = formatted;
        }
      } else {
        draft.feeEnabled = false;
        if (draft.feeCny !== "") {
          draft.feeCny = "";
        }
      }
    });
  });

  function handleAccountChange(nextId: string) {
    draft.accountId = nextId;
    const nextAcc = availableAccounts.find((a) => String(a.id) === nextId);
    const currency = preferredForeignCurrency(nextAcc);
    if (currency) {
      draft.showForeign = true;
      draft.foreignCurrency = currency;
    }
  }

  async function revealField(id: string) {
    await tick();
    document.getElementById(id)?.scrollIntoView({
      block: "nearest", behavior: prefersReducedMotion() ? "instant" : "smooth"
    });
  }

  function toggleForeign() {
    draft.showForeign = !draft.showForeign;
    if (draft.showForeign) void revealField(foreignId);
    else draft.foreignAmount = "";
  }

  function handleFeeToggle(checked: boolean) {
    draft.feeAuto = false;
    draft.feeEnabled = checked;
    if (checked) {
      if (!draft.feeCny.trim() && ruleFee && ruleFee.feeCents > 0) {
        draft.feeCny = formatCentsToDecimal(ruleFee.feeCents);
      }
      void revealField(feeId);
    } else {
      draft.feeCny = "";
    }
  }

  function applyAccountRuleFee() {
    if (!ruleFee || ruleFee.feeCents <= 0) return;
    draft.feeAuto = true;
    draft.feeEnabled = true;
    draft.feeCny = formatCentsToDecimal(ruleFee.feeCents);
  }
</script>

{#if availableAccounts.length > 0 && availableAccounts.length <= 6}
  <fieldset class="min-w-0 space-y-1.5">
    <legend class="font-body text-sm font-medium text-foreground">
      账户
    </legend>
    <div class={cn(
      "grid grid-cols-2 gap-1.5 sm:grid-cols-3",
      availableAccounts.length % 3 === 0 && availableAccounts.every((account) => account.name.length <= 3 && !account.feeEnabled)
        ? "grid-cols-3"
        : "max-sm:[&>button:last-child:nth-child(odd)]:col-span-2"
    )}>
      {#each availableAccounts as acc (acc.id)}
        {const selected = $derived(draft.accountId === String(acc.id))}
        {const accFeeBadge = $derived(formatAccountFeeBadge(acc))}
        <button
          type="button"
          aria-pressed={selected}
          onclick={() => handleAccountChange(String(acc.id))}
          class={cn(
            "surface-transition focus-ring-inset flex min-h-9 min-w-0 flex-col items-start justify-center rounded-pill border px-2 py-1.5 text-left sm:px-2.5 pointer-coarse:min-h-11",
            selected
              ? "border-primary-signal bg-selection text-selection-foreground"
              : "border-border bg-sheet hover:border-rule-2 hover:bg-surface-subtle"
          )}
        >
          <span class="flex w-full min-w-0 items-center justify-between gap-1.5">
            <span class="min-w-0 font-display text-[13px] font-medium leading-snug text-balance [overflow-wrap:anywhere] sm:text-sm">
              {acc.name}
            </span>
            <span class="shrink-0 font-mono text-[11px] leading-none text-muted-foreground">
              {acc.defaultCurrency}
            </span>
          </span>
          {#if accFeeBadge || !acc.isActive}
            <span class="mt-0.5 flex w-full flex-wrap items-center gap-x-1.5 text-xs leading-tight">
              {#if accFeeBadge}
                <span class="num [overflow-wrap:anywhere] text-warning-muted">{accFeeBadge}</span>
              {/if}
              {#if !acc.isActive}
                <span class="shrink-0 text-muted-foreground">停用</span>
              {/if}
            </span>
          {/if}
        </button>
      {/each}
    </div>
  </fieldset>
{:else}
  <div class="space-y-1.5">
    <span class="block font-body text-sm font-medium text-foreground">
      账户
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
      <SelectTrigger aria-label="选择账户">
        <span class="flex min-w-0 items-center gap-1.5 max-md:flex-wrap">
          {#if selectedAccount}
            <span class="md:truncate">{selectedAccount.name}</span>
            <span class="shrink-0 font-mono text-xs text-muted-foreground">
              {selectedAccount.defaultCurrency}
            </span>
            {#if selectedFeeBadge}
              <span class="num shrink-0 font-mono text-xs text-warning-muted">
                · {selectedFeeBadge}
              </span>
            {/if}
          {:else}
            {availableAccounts.length ? "请选择账户" : "暂无可用账户"}
          {/if}
        </span>
      </SelectTrigger>
      <SelectContent>
        {#each availableAccounts as acc (acc.id)}
          <SelectItem value={String(acc.id)} label={acc.name}>
            <span class="flex w-full min-w-0 items-center justify-between gap-2 max-md:flex-wrap">
              <span class="min-w-0 [overflow-wrap:anywhere]">
                {acc.name}
                {#if !acc.isActive}
                  <span class="ml-1 text-xs text-muted-foreground">（已停用）</span>
                {/if}
              </span>
              <span class="flex shrink-0 items-center gap-1.5 font-mono text-xs text-muted-foreground">
                {#if formatAccountFeeBadge(acc)}
                  <span class="num text-warning-muted">{formatAccountFeeBadge(acc)}</span>
                {/if}
                <span>{acc.defaultCurrency}</span>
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
{/if}

{#snippet noteField()}
  <div class="space-y-1.5">
    <label for={noteId} class="block font-body text-sm font-medium text-foreground">
      备注（选填）
    </label>
    <Input
      id={noteId}
      type="text"
      placeholder={recurring ? "例如：房租、工资、会员订阅" : "例如：午餐、停车费、话费…"}
      bind:value={draft.note}
    />
    {#if enableSuggestions}
      <div class={cn(
        "flex min-h-8 items-center gap-1.5 overflow-x-auto py-0.5 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden",
        suggestions.length === 0 && mobile.current && "hidden"
      )}>
        <span class="inline-flex shrink-0 items-center gap-1 font-body text-xs text-muted-foreground">
          <Sparkles class="size-3" aria-hidden="true" />
          常用
        </span>
        {#if suggestions.length > 0}
          {#each suggestions as item (item.note)}
            <button
              type="button"
              onclick={() => (draft.note = item.note)}
              title={item.note}
              class="surface-transition focus-ring-inset min-h-7 min-w-0 max-w-[14rem] shrink-0 truncate max-sm:max-w-[40%] rounded-pill border border-border bg-surface-subtle px-2.5 py-0.5 font-body text-xs text-foreground hover:border-rule-2 hover:bg-surface-hover pointer-coarse:min-h-11"
            >
              {item.note}
            </button>
          {/each}
        {:else if suggestionsLoading}
          <span class="almanac-skeleton h-6 w-12 shrink-0 rounded-pill" aria-hidden="true"></span>
          <span class="almanac-skeleton h-6 w-16 shrink-0 rounded-pill" aria-hidden="true"></span>
          <span class="almanac-skeleton h-6 w-14 shrink-0 rounded-pill" aria-hidden="true"></span>
        {:else}
          <span class="shrink-0 font-body text-xs text-muted-foreground/75">
            {hasNoteQuery ? "无匹配常用备注" : "暂无常用备注"}
          </span>
        {/if}
      </div>
    {:else if suggestions.length > 0}
      <div class="flex items-center gap-1.5 overflow-x-auto py-0.5 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden sm:flex-wrap sm:overflow-visible">
        <span class="inline-flex shrink-0 items-center gap-1 font-body text-xs text-muted-foreground">
          <Sparkles class="size-3" aria-hidden="true" />
          常用
        </span>
        {#each suggestions as item (item.note)}
          <button
            type="button"
            onclick={() => (draft.note = item.note)}
            title={item.note}
            class="surface-transition focus-ring-inset min-h-8 min-w-0 max-w-[14rem] shrink-0 truncate max-sm:max-w-[40%] rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-body text-xs text-foreground hover:border-rule-2 hover:bg-surface-hover sm:min-h-7 sm:max-w-full sm:py-0.5 pointer-coarse:min-h-11"
          >
            {item.note}
          </button>
        {/each}
      </div>
    {/if}
  </div>
{/snippet}

{#snippet optionToggle(label: string, Icon: typeof Percent, expanded: boolean, toggle: () => void)}
  <button
    type="button"
    class="group focus-ring-inset surface-transition flex min-h-11 items-center gap-1.5 rounded-pill border border-border bg-surface-subtle/40 px-2 font-display text-sm text-muted-foreground aria-expanded:border-primary-signal aria-expanded:bg-selection/50 aria-expanded:text-primary-signal"
    aria-expanded={expanded}
    onclick={toggle}
  >
    <Icon class="size-3.5" aria-hidden="true" />
    {label}
    <ChevronDown class="ml-auto size-4 group-aria-expanded:rotate-180" aria-hidden="true" />
  </button>
{/snippet}

{#if manualOptions}
  {@render noteField()}
  <div class="grid grid-cols-2 gap-2">
    {@render optionToggle("交易手续费", Percent, draft.feeEnabled, () => handleFeeToggle(!draft.feeEnabled))}
    {@render optionToggle("外币金额", Globe, draft.showForeign, toggleForeign)}
  </div>
{/if}

{#if isExpense}
  {#if selectedAccount?.feeEnabled || draft.feeEnabled}
    <div class="space-y-2.5 rounded-card border border-border bg-surface-subtle/50 px-3 py-2.5">
      {#if !manualOptions}
        <div class="flex items-center justify-between gap-2">
          <div class="flex min-w-0 flex-wrap items-center gap-1.5">
            <Percent class="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
            <span class="font-body text-sm font-medium text-foreground">交易手续费</span>
            {#if selectedFeeBadge}
              <Badge variant="warning" class="num px-1.5 font-mono">{selectedFeeBadge}</Badge>
            {/if}
          </div>
          <Switch
            checked={draft.feeEnabled}
            onCheckedChange={handleFeeToggle}
            aria-label="本次交易含手续费"
          />
        </div>
      {/if}
      {#if draft.feeEnabled}
        <div class="grid grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)] items-center gap-2 sm:grid-cols-[minmax(0,11rem)_minmax(0,1fr)]">
          <div class="relative">
            <span
              class="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 font-mono text-xs text-muted-foreground"
              aria-hidden="true"
            >
              ¥
            </span>
            <Input
              id={feeId}
              aria-label="手续费金额（CNY）"
              aria-invalid={feeInvalid}
              aria-describedby={feeInvalid ? errorId : undefined}
              type="text"
              inputmode="decimal"
              placeholder={manualOptions ? "手续费" : "0.00"}
              value={draft.feeCny}
              oninput={(event) => {
                draft.feeAuto = false;
                draft.feeCny = event.currentTarget.value;
              }}
              size="sm"
              class="num pl-6 font-mono"
            />
          </div>

          <div class="min-w-0 space-y-0.5 text-xs [overflow-wrap:anywhere]">
            {#if currentFeeSplit?.hasFee}
              <p class="font-body text-foreground max-sm:grid max-sm:gap-1">
                <span class="max-sm:flex max-sm:flex-wrap max-sm:justify-between max-sm:gap-x-1">
                  实际交易 <span class="num font-mono font-medium">{formatCNY(currentFeeSplit.actualCny)}</span>
                </span>
                <span class="max-sm:hidden">+</span>
                <span class="max-sm:flex max-sm:flex-wrap max-sm:justify-between max-sm:gap-x-1">
                  手续费 <span class="num font-mono font-medium">{formatCNY(currentFeeSplit.feeCny)}</span>
                </span>
              </p>
            {:else if amountCents && amountCents > 0}
              <p class="font-body text-muted-foreground">
                填写本次包含的手续费（须小于 {formatCNY(formatCentsToDecimal(amountCents))}）
              </p>
            {:else}
              <p class="font-body text-muted-foreground">输入金额后自动拆分实际交易价与手续费</p>
            {/if}

            {#if !draft.feeAuto && ruleFee && ruleFee.feeCents > 0 && currentFeeCents !== ruleFee.feeCents}
              <button
                type="button"
                onclick={applyAccountRuleFee}
                class="focus-ring font-display text-xs text-primary-signal underline underline-offset-4"
              >
                按规则重算（{formatCNY(formatCentsToDecimal(ruleFee.feeCents))}）
              </button>
            {/if}
          </div>
        </div>
      {:else if selectedAccount?.feeEnabled}
        <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
          {#if ruleFee && ruleFee.feeCents > 0}
            <span>已关闭本次手续费</span>
            <button
              type="button"
              onclick={applyAccountRuleFee}
              class="focus-ring font-display text-xs text-primary-signal underline underline-offset-4"
            >
              按规则启用（{formatCNY(formatCentsToDecimal(ruleFee.feeCents))}）
            </button>
          {:else if amountCents && amountCents > 0}
            <span>当前金额未超过起收阈值，免收手续费</span>
          {:else}
            <span>输入超过阈值的实付总额后，将自动反推实际交易价与手续费</span>
          {/if}
        </div>
      {/if}
    </div>
  {:else if !manualOptions}
    <div class="flex items-center justify-between gap-2 border-t border-border pt-3">
      <span class="inline-flex items-center gap-1.5 font-body text-sm font-medium text-foreground">
        <Percent class="size-3.5 text-muted-foreground" aria-hidden="true" />
        交易手续费（选填）
      </span>
      <button
        type="button"
        aria-expanded={false}
        onclick={() => handleFeeToggle(true)}
        class="focus-ring whitespace-nowrap px-2 py-0.5 font-display text-sm text-muted-foreground underline decoration-border underline-offset-4 hover:text-foreground hover:decoration-primary-signal pointer-coarse:-my-1.5"
      >
        手动填写
      </button>
    </div>
  {/if}
{/if}

{#if !manualOptions}
  {@render noteField()}
{/if}

{#if !manualOptions || draft.showForeign}
  <div class={!manualOptions ? "border-t border-border pt-3.5" : undefined}>
    {#if !manualOptions}
      <div class="flex items-center justify-between gap-2">
        <span class="inline-flex items-center gap-1.5 font-body text-sm font-medium text-foreground">
          <Globe class="size-3.5 text-muted-foreground" aria-hidden="true" />
          外币金额（选填）
        </span>
        <button
          type="button"
          aria-expanded={draft.showForeign}
          onclick={toggleForeign}
          class="focus-ring whitespace-nowrap px-2 py-0.5 font-display text-sm text-muted-foreground underline decoration-border underline-offset-4 hover:text-foreground hover:decoration-primary-signal pointer-coarse:-my-1.5"
        >
          {draft.showForeign ? "收起" : "展开填写"}
        </button>
      </div>
    {/if}
    {#if draft.showForeign}
      <div class={["grid grid-cols-[minmax(0,1fr)_6.75rem] gap-2.5 sm:grid-cols-2", !manualOptions && "mt-3"]}>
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
            placeholder="例如：6.88"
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
          {#if actualImpliedRate}
            <span class="ml-1 text-xs text-muted-foreground">（按实际交易价 <span class="num font-mono">{actualImpliedRate}</span>）</span>
          {/if}
        </p>
      {/if}
    {/if}
  </div>
{/if}
