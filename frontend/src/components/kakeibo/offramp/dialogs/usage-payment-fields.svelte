<script lang="ts">
  import { Input } from "@/components/ui/input";
  import { formatCNY, grossSpendWithFee } from "@/lib/format";
  import type { OfframpUsageScope } from "@/lib/types";

  let {
    scope,
    currency,
    foreignAmount = $bindable(),
    spendCny = $bindable(),
    feeCny = $bindable()
  }: {
    scope: OfframpUsageScope;
    currency: string;
    foreignAmount: string;
    spendCny: string;
    feeCny: string;
  } = $props();

  const required = $derived(scope === "usdt");
  const amountId = $derived(scope === "usdt" ? "us-usdc" : "hk-used");
  const cnyId = $derived(scope === "usdt" ? "us-cny" : "hk-cny");
  const feeId = $derived(scope === "usdt" ? "us-fee" : "hk-fee");
  const grossSpend = $derived(grossSpendWithFee(spendCny, feeCny));
</script>

<div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
  <div class="space-y-1.5">
    <label for={amountId} class="block font-body text-sm font-medium text-foreground">毛额 {currency}（返现前）</label>
    <Input
      id={amountId}
      type="text"
      inputmode="decimal"
      placeholder={scope === "usdt" ? "0.000" : "0.00"}
      bind:value={foreignAmount}
      class="num"
      {required}
    />
  </div>
  <div class="space-y-1.5">
    <label for={cnyId} class="block font-body text-sm font-medium text-foreground">消费 CNY（已扣手续费）</label>
    <Input id={cnyId} type="text" inputmode="decimal" placeholder="0.00" bind:value={spendCny} class="num" {required} />
  </div>
</div>

<div class="grid grid-cols-1 gap-3 sm:grid-cols-2 sm:items-end">
  <div class="space-y-1.5">
    <label for={feeId} class="block font-body text-sm font-medium text-foreground">支付手续费 CNY（选填）</label>
    <Input id={feeId} type="text" inputmode="decimal" placeholder="0.00" bind:value={feeCny} class="num" />
  </div>
  <div class="pb-1.5 font-body text-xs text-muted-foreground">
    {#if grossSpend}
      含费实付 <span class="num font-mono font-medium text-foreground">{formatCNY(grossSpend)}</span>，用于对照不含费汇率与成本差。
    {:else}
      用于对照不含费汇率与成本差。
    {/if}
  </div>
</div>
