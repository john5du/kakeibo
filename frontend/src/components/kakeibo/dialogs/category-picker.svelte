<script lang="ts">
  import type { Category } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let { categories, categoryId = $bindable() }: {
    categories: Category[];
    categoryId: string;
  } = $props();
</script>

<fieldset class="min-w-0 space-y-1.5">
  <legend class="font-body text-sm font-medium">分类</legend>
  <div class={cn(
    "grid grid-cols-3 gap-1.5 sm:grid-cols-4",
    (categories.length > 9 || categories.length === 8 || categories.length === 4) && "min-[380px]:grid-cols-4"
  )}>
    {#each categories as category (category.id)}
      {const selected = $derived(categoryId === String(category.id))}
      <button
        type="button"
        aria-pressed={selected}
        title={category.name}
        onclick={() => (categoryId = String(category.id))}
        class={cn(
          "surface-transition focus-ring-inset flex min-h-11 min-w-0 flex-nowrap items-center justify-center gap-1 rounded-pill border px-1 py-1.5 font-display text-[13px] font-medium sm:min-h-9 sm:px-1.5 sm:text-sm pointer-coarse:min-h-11",
          (category.name.length > 4 || !category.isActive) && "max-sm:col-span-2",
          selected
            ? "border-primary-signal bg-selection text-selection-foreground"
            : "border-border bg-sheet hover:border-rule-2 hover:bg-surface-subtle"
        )}
      >
        {#if category.emoji}<span class="shrink-0" aria-hidden="true">{category.emoji}</span>{/if}
        <span class="min-w-0 leading-snug text-balance [overflow-wrap:anywhere]">{category.name}</span>
        {#if !category.isActive}<span class="shrink-0 text-[11px] text-muted-foreground">停用</span>{/if}
      </button>
    {:else}
      <p class="col-span-full text-sm text-muted-foreground">暂无可用分类，请在设置中启用或新增分类。</p>
    {/each}
  </div>
</fieldset>
