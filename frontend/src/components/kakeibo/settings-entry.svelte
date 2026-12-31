<script lang="ts">
  import { ArrowDown, ArrowUp, Pencil, Trash2 } from "@lucide/svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import Switch from "@/components/ui/switch.svelte";
  import { formatAccountFeeBadge } from "@/lib/format";
  import type { Account, Category } from "@/lib/types";
  import { cn } from "@/lib/utils";

  let { item, index, count, reordering, onMove, onToggle, onEdit, onDelete }: {
    item: Category | Account;
    index: number;
    count: number;
    reordering: boolean;
    onMove: (delta: -1 | 1) => void;
    onToggle: (active: boolean) => void;
    onEdit: () => void;
    onDelete: () => void;
  } = $props();

  const label = $derived(`${"emoji" in item ? "分类" : "账户"} ${item.name}`);
  const feeBadge = $derived("defaultCurrency" in item ? formatAccountFeeBadge(item) : null);
</script>

<div class="settings-entry">
  <div class="row flex flex-wrap items-center gap-x-1 gap-y-1 px-2.5 py-2 min-[375px]:px-3 sm:px-5 sm:py-3">
    <div class="name flex min-w-0 max-w-full flex-wrap items-center gap-x-1.5 gap-y-1 text-sm">
      {#if "emoji" in item}
        <span class="size-2.5 shrink-0 border border-rule-2" style:background-color={item.color || "var(--color-ink)"} aria-hidden="true"></span>
      {/if}
      <span class={cn("font-display font-medium [overflow-wrap:anywhere]", !item.isActive && "text-muted-foreground line-through")}>
        {#if "emoji" in item && item.emoji}<span aria-hidden="true">{item.emoji}</span> {/if}{item.name}
      </span>
      {#if "defaultCurrency" in item}
        <Badge variant={item.defaultCurrency !== "CNY" ? "info" : "secondary"} class="num px-1.5 font-mono">{item.defaultCurrency}</Badge>
      {/if}
      {#if feeBadge}
        <Badge variant="warning" class="num px-1.5 font-mono">{feeBadge}</Badge>
      {/if}
      {#if !item.isActive}
        <Badge variant="outline">已停用</Badge>
      {/if}
    </div>
    <div class="actions flex shrink-0 items-center text-muted-foreground sm:gap-1.5">
      <div class="flex items-center sm:gap-1.5">
        <Button type="button" variant="ghost" size="icon-sm" class="text-inherit"
          title="上移" aria-label={`上移${label}`} disabled={index === 0 || reordering} onclick={() => onMove(-1)}>
          <ArrowUp class="size-3.5" aria-hidden="true" />
        </Button>
        <Button type="button" variant="ghost" size="icon-sm" class="text-inherit"
          title="下移" aria-label={`下移${label}`} disabled={index === count - 1 || reordering} onclick={() => onMove(1)}>
          <ArrowDown class="size-3.5" aria-hidden="true" />
        </Button>
      </div>
      <div class="flex items-center sm:gap-1.5">
        <Switch
          checked={item.isActive}
          title={item.isActive ? "停用" : "启用"}
          aria-label={`启用或停用${label}`}
          onCheckedChange={onToggle}
          class="sm:mx-1"
        />
        <Button type="button" variant="ghost" size="icon-sm" class="text-inherit hover:text-foreground"
          title="编辑" aria-label={`编辑${label}`} onclick={onEdit}>
          <Pencil class="size-3.5" aria-hidden="true" />
        </Button>
        <Button type="button" variant="ghost" size="icon-sm" class="text-inherit hover:text-destructive-muted"
          title="删除" aria-label={`删除${label}`} onclick={onDelete}>
          <Trash2 class="size-3.5" aria-hidden="true" />
        </Button>
      </div>
    </div>
  </div>
</div>

<style>
  .settings-entry { container-type: inline-size; }
  .name { flex: 1 1 6rem; }
  @container (width < 28rem) {
    .name { flex: 1 0 max-content; min-width: 5.5rem; }
    .actions { justify-content: space-between; flex: 1 0 auto; }
  }
  @container (width < 19.5rem) {
    .row { padding-block: var(--space-sm) var(--space-2xs); }
    .name { flex-basis: 100%; }
    .actions { width: 100%; }
  }
</style>
