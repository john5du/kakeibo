<script lang="ts">
  import type { Category } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let { categories, categoryId = $bindable(), label }: {
    categories: Category[];
    categoryId: string;
    label: string;
  } = $props();
</script>

<fieldset class="min-w-0 space-y-1.5">
  <legend class="font-body text-sm font-medium">{label}</legend>
  <div class="grid grid-cols-3 gap-1.5 sm:grid-cols-4">
    {#each categories as category (category.id)}
      {const selected = $derived(categoryId === String(category.id))}
      <button
        type="button"
        aria-pressed={selected}
        title={category.name}
        onclick={() => (categoryId = String(category.id))}
        class={cn(
          "surface-transition focus-ring-inset flex min-h-9 min-w-0 flex-nowrap items-center justify-center gap-1 rounded-pill border px-1.5 py-1.5 font-display text-[13px] font-medium sm:text-sm pointer-coarse:min-h-11",
          selected
            ? "border-primary-signal bg-selection text-selection-foreground"
            : "border-border bg-sheet hover:border-rule-2 hover:bg-surface-subtle"
        )}
      >
        {#if category.emoji}<span class="shrink-0" aria-hidden="true">{category.emoji}</span>{/if}
        <span class="min-w-0 leading-snug [overflow-wrap:anywhere]">{category.name}</span>
        {#if !category.isActive}<span class="shrink-0 text-[11px] text-muted-foreground">停用</span>{/if}
      </button>
    {:else}
      <p class="col-span-full text-sm text-muted-foreground">暂无可用分类，请在设置中启用或新增分类。</p>
    {/each}
  </div>
</fieldset>
