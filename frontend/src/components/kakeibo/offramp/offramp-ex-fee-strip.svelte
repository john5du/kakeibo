<script lang="ts">
  import { formatRate, formatSignedCNY, formatSignedPct, pnlTextClass } from "@/components/kakeibo/offramp/formatters";
  import { formatCNY, maxCNYLength } from "@/lib/format";
  import { cn } from "@/lib/utils";

  let {
    feeCny,
    grossSpendCny,
    exFeeRate = null,
    exFeeCostDiffCny = null,
    exFeeCostDiffPct = null
  }: {
    feeCny: string;
    grossSpendCny: string;
    exFeeRate?: string | null;
    exFeeCostDiffCny?: string | null;
    exFeeCostDiffPct?: string | null;
  } = $props();
</script>

<div class="border-t border-dashed border-border/80 bg-surface-subtle/35 px-4 py-2 [overflow-wrap:anywhere] sm:px-6">
  <dl
    class="grid grid-cols-2 gap-x-4 gap-y-2 text-xs text-muted-foreground sm:grid-cols-4 sm:text-right lg:hidden"
    data-long={maxCNYLength(feeCny, grossSpendCny, exFeeCostDiffCny ?? "0") > 13}
  >
    <div>
      <dt>手续费</dt>
      <dd class="num text-sm text-warning-muted">{formatCNY(feeCny)}</dd>
    </div>
    <div class="text-right">
      <dt>含费实付</dt>
      <dd class="num text-sm text-foreground">{formatCNY(grossSpendCny)}</dd>
    </div>
    <div>
      <dt>不含费汇率</dt>
      <dd class="num text-sm text-foreground">{formatRate(exFeeRate, 4)}</dd>
    </div>
    <div class="text-right">
      <dt>不含费成本差 / 比例</dt>
      <dd class={cn("num", pnlTextClass(exFeeCostDiffCny))}>
        <span class="block text-sm font-medium">{formatSignedCNY(exFeeCostDiffCny)}</span>
        {#if exFeeCostDiffCny && exFeeCostDiffPct}
          <span>{formatSignedPct(exFeeCostDiffPct)}</span>
        {/if}
      </dd>
    </div>
  </dl>

  <div class="hidden items-center justify-end gap-4 lg:flex">
    <div class="grid grid-cols-[11.5rem_8.5rem_6.5rem_6.5rem] items-start gap-x-4 text-right xl:gap-x-5">
      <div>
        <p class="font-body text-xs text-muted-foreground">不含费</p>
        <p class="num font-mono text-[11px] text-warning-muted">
          手续费 {formatCNY(feeCny)}
        </p>
      </div>
      <div>
        <p class="num font-mono text-xs text-foreground">
          {formatCNY(grossSpendCny)}
        </p>
        <p class="font-body text-[11px] text-muted-foreground">含费实付</p>
      </div>
      <div>
        <p class="num font-mono text-xs text-foreground">
          {formatRate(exFeeRate, 4)}
        </p>
        <p class="font-body text-[11px] text-muted-foreground">不含费汇率</p>
      </div>
      <div>
        {#if exFeeCostDiffCny}
          <p class={cn("num font-mono text-xs font-medium", pnlTextClass(exFeeCostDiffCny))}>
            {formatSignedCNY(exFeeCostDiffCny)}
          </p>
          {#if exFeeCostDiffPct}
            <p class={cn("num font-mono text-[11px]", pnlTextClass(exFeeCostDiffPct))}>
              {formatSignedPct(exFeeCostDiffPct)}
            </p>
          {/if}
        {:else}
          <p class="num font-mono text-xs text-muted-foreground">—</p>
        {/if}
      </div>
    </div>
    <div class="w-[4.75rem] shrink-0 pointer-coarse:w-[5.75rem]" aria-hidden="true"></div>
  </div>
</div>

<style>
  @media (width < 24rem) {
    dl[data-long="true"] { grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--space-xs); }
    dl[data-long="true"] > div { display: contents; }
    dl[data-long="true"] dt { text-align: left; }
    dl[data-long="true"] dd { text-align: right; }
  }
  @media (40rem <= width < 48rem) {
    dl[data-long="true"] { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  }
</style>
