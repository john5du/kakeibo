<script lang="ts">
  import { decimalToNumber, formatCNY } from "@/lib/format";
  import type { CategoryAggregate } from "@/lib/types";

  let { title, items, highlightedId = $bindable(null), onSelect }: {
    title: string;
    items: CategoryAggregate[];
    highlightedId?: number | null;
    onSelect: (item: CategoryAggregate) => void;
  } = $props();

  const radius = 68;
  const circumference = 2 * Math.PI * radius;
  const positive = $derived(items.filter((item) => decimalToNumber(item.amountCny) > 0)
    .sort((a, b) => decimalToNumber(b.amountCny) - decimalToNumber(a.amountCny)));
  const slices = $derived.by(() => {
    const total = positive.reduce((sum, item) => sum + decimalToNumber(item.amountCny), 0);
    let offset = 0;
    return positive.map((item) => {
      const length = (decimalToNumber(item.amountCny) / total) * circumference;
      const slice = { item, length, offset };
      offset += length;
      return slice;
    });
  });
  const active = $derived(positive.find((item) => item.categoryId === highlightedId));
  const readout = $derived(active ?? positive[0]);
</script>

{#if readout}
  <div class="flex items-center justify-center gap-4 border-b border-border px-4 py-3 sm:gap-8 sm:py-4">
    <div class="relative size-24 shrink-0 min-[360px]:size-28 sm:size-36">
      <svg viewBox="0 0 168 168" class="size-full" role="group" aria-label={`${title}占比`}>
        <g transform="rotate(-90 84 84)">
          {#each slices as slice (slice.item.categoryId)}
            {const selected = $derived(active?.categoryId === slice.item.categoryId)}
            <circle
              cx="84" cy="84" r={radius}
              fill="none"
              stroke={slice.item.color || "var(--color-ink)"}
              stroke-width={selected ? 26 : 22}
              stroke-dasharray={`${Math.max(slice.length - (slices.length > 1 ? 1.5 : 0), 0.5)} ${circumference}`}
              stroke-dashoffset={-slice.offset}
              opacity={active && !selected ? 0.32 : 1}
              class="cursor-pointer transition-opacity duration-150"
              role="button"
              tabindex="0"
              aria-label={`${slice.item.name} ${formatCNY(slice.item.amountCny)} 占比 ${slice.item.percentage}%`}
              onmouseenter={() => (highlightedId = slice.item.categoryId)}
              onmouseleave={() => (highlightedId = null)}
              onfocus={() => (highlightedId = slice.item.categoryId)}
              onblur={() => (highlightedId = null)}
              onclick={() => onSelect(slice.item)}
              onkeydown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  onSelect(slice.item);
                }
              }}
            />
          {/each}
        </g>
      </svg>
      <div class="pointer-events-none absolute inset-0 flex items-center justify-center">
        <span class="num text-sm font-medium sm:text-base">{readout.percentage}%</span>
      </div>
    </div>

    <div class="readout min-w-0 w-44 space-y-1">
      <span class="block text-xs text-muted-foreground">{active ? "当前分类" : "占比最高"}</span>
      <span class="block truncate text-sm font-medium" title={readout.name}>
        <span aria-hidden="true">{readout.emoji}</span> {readout.name}
      </span>
      <span class="num block font-medium [overflow-wrap:anywhere]">{formatCNY(readout.amountCny)}</span>
    </div>
  </div>
{/if}

<style>
  .readout { container-type: inline-size; }
  .readout .num { font-size: clamp(var(--text-xs), 9cqi, var(--text-md)); }
</style>
