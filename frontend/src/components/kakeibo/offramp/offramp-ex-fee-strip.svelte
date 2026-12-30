<script lang="ts">
  import { formatRate, formatSignedCNY, formatSignedPct, pnlTextClass } from "@/components/kakeibo/offramp/formatters";
  import { formatCNY } from "@/lib/format";
  import { cn } from "@/lib/utils";

  let {
    feeCny,
    grossSpendCny,
    exFeeRate = null,
    exFeeCostDiffCny = null,
    exFeeCostDiffPct = null,
    spacerClass
  }: {
    feeCny: string;
    grossSpendCny: string;
    exFeeRate?: string | null;
    exFeeCostDiffCny?: string | null;
    exFeeCostDiffPct?: string | null;
    spacerClass: string;
  } = $props();
</script>

<div class="border-t border-dashed border-border/80 bg-surface-subtle/35 px-4 py-2 sm:px-6">
  <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 text-xs md:hidden">
    <span class="font-body text-muted-foreground">
      不含手续费 <span class="num font-mono text-warning-muted">(费 {formatCNY(feeCny)})</span>
    </span>
    <div class="num flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5 font-mono">
      <span class="text-foreground">实付 {formatCNY(grossSpendCny)}</span>
      <span class="text-muted-foreground">
        汇率 <span class="text-foreground">{formatRate(exFeeRate, 4)}</span>
      </span>
      {#if exFeeCostDiffCny}
        <span class={pnlTextClass(exFeeCostDiffCny)}>
          {formatSignedCNY(exFeeCostDiffCny)}{#if exFeeCostDiffPct} ({formatSignedPct(exFeeCostDiffPct)}){/if}
        </span>
      {/if}
    </div>
  </div>

  <div class="hidden items-center justify-between gap-4 md:flex lg:justify-end">
    <div class="grid grid-cols-[11.5rem_8.5rem_6.5rem_6.5rem] items-start gap-x-4 text-right xl:gap-x-5">
      <div>
        <p class="font-body text-xs whitespace-nowrap text-muted-foreground">不含手续费</p>
        <p class="num font-mono text-[11px] whitespace-nowrap text-warning-muted">
          支付手续费 {formatCNY(feeCny)}
        </p>
      </div>
      <div>
        <p class="num font-mono text-xs whitespace-nowrap text-foreground">
          {formatCNY(grossSpendCny)}
        </p>
        <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">含费实付总额</p>
      </div>
      <div>
        <p class="num font-mono text-xs whitespace-nowrap text-foreground">
          {formatRate(exFeeRate, 4)}
        </p>
        <p class="font-body text-[11px] whitespace-nowrap text-muted-foreground">不含费汇率</p>
      </div>
      <div>
        {#if exFeeCostDiffCny}
          <p class={cn("num font-mono text-xs font-medium whitespace-nowrap", pnlTextClass(exFeeCostDiffCny))}>
            {formatSignedCNY(exFeeCostDiffCny)}
          </p>
          {#if exFeeCostDiffPct}
            <p class={cn("num font-mono text-[11px] whitespace-nowrap", pnlTextClass(exFeeCostDiffPct))}>
              {formatSignedPct(exFeeCostDiffPct)}
            </p>
          {/if}
        {:else}
          <p class="num font-mono text-xs whitespace-nowrap text-muted-foreground">—</p>
        {/if}
      </div>
    </div>
    <div class={cn("shrink-0", spacerClass)} aria-hidden="true"></div>
  </div>
</div>
