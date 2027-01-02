<script lang="ts">
  import { Input } from "@/components/ui/input";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import type { OfframpChannel } from "@/lib/types";

  let {
    channels,
    accountName,
    rateId,
    channelCode = $bindable(),
    lockedCashbackRate = $bindable()
  }: {
    channels: OfframpChannel[];
    accountName?: string;
    rateId: string;
    channelCode: string;
    lockedCashbackRate: string;
  } = $props();
</script>

<div class="min-w-0 space-y-1.5">
  <span class="block font-body text-sm font-medium text-foreground">消费渠道</span>
  <Select bind:value={channelCode}>
    <SelectTrigger aria-label="选择消费渠道">
      <span>{channelCode}{#if accountName}<span class="hidden md:inline">（{accountName}）</span>{/if}</span>
    </SelectTrigger>
    <SelectContent>
      {#each channels as ch (ch.code)}
        <SelectItem value={ch.code} label={ch.code}>
          {ch.code}
          {#if ch.accountName}
            <span class="ml-1.5 text-xs text-muted-foreground">→ {ch.accountName}</span>
          {/if}
        </SelectItem>
      {/each}
    </SelectContent>
  </Select>
</div>

<div class="min-w-0 space-y-1.5">
  <label for={rateId} class="block font-body text-sm font-medium text-foreground">锁定返现率（%）</label>
  <Input id={rateId} type="text" inputmode="decimal" placeholder="留空按规则计算" bind:value={lockedCashbackRate} class="num" />
</div>
{#if accountName}
  <p class="col-span-full text-xs text-muted-foreground [overflow-wrap:anywhere] md:hidden">
    绑定账户 <span class="text-foreground">{accountName}</span>
  </p>
{/if}
