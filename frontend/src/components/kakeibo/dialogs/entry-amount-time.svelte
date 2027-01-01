<script lang="ts">
  import DateTimeField from "./datetime-field.svelte";
  import { Input } from "@/components/ui/input";
  import { ledgerTimezoneLabel } from "@/lib/format";

  let {
    prefix,
    amount = $bindable(),
    occurredAt = $bindable(),
    scheduled = false,
    invalid,
    dialogOpen
  }: {
    prefix: string;
    amount: string;
    occurredAt: string;
    scheduled?: boolean;
    invalid: boolean;
    dialogOpen: boolean;
  } = $props();
</script>

<div class={["grid gap-3", !scheduled && "entry-grid grid-cols-2 items-end"]}>
  <div class="amount min-w-0 space-y-1.5" style:--amount-chars={amount.length}>
    <label for={`${prefix}-amount`} class="block font-body text-sm font-medium text-foreground">
      金额（CNY）
    </label>
    <div class="relative">
      <span
        class="pointer-events-none absolute top-1/2 left-2 -translate-y-1/2 font-mono text-sm text-muted-foreground sm:left-3"
        aria-hidden="true"
      >
        ¥
      </span>
      <Input
        id={`${prefix}-amount`}
        aria-invalid={invalid}
        aria-describedby={invalid ? `${prefix}-error` : undefined}
        type="text"
        inputmode="decimal"
        placeholder="0.00"
        bind:value={amount}
        required
        class="num pl-7 font-mono text-base font-medium max-sm:pr-1.5 max-sm:pl-[1.375rem]"
      />
    </div>
  </div>
  {#if !scheduled}
    <DateTimeField
      id={`${prefix}-time`}
      label={`交易时间${ledgerTimezoneLabel()}`}
      bind:value={occurredAt}
      {dialogOpen}
    />
  {/if}
</div>

<style>
  @media (width < 40rem) {
    .entry-grid {
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-xs);
    }
    /* Keep the cents visible. A long amount wraps the date onto its own row. */
    .entry-grid .amount {
      flex: 3 1 6rem;
      min-width: min(100%, 2rem + var(--amount-chars) * 0.625rem);
    }
    .entry-grid :global(input) { height: 2.875rem; }
    .entry-grid :global(.date-field) {
      flex: 5 1 10rem;
      min-width: min(100%, 11.5rem);
    }
    .entry-grid :global(.date-panel),
    .entry-grid :global(.time-picker) { flex-basis: 100%; min-width: 0; }
  }
</style>
