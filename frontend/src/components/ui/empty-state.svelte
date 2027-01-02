<script lang="ts">
  import type { LucideIcon } from "@lucide/svelte";

  let { icon: Icon, title, description }: {
    icon: LucideIcon;
    title: string;
    description?: string;
  } = $props();
</script>

<div class="empty-state flex flex-col items-center gap-2 px-6 py-10 text-center sm:py-14">
  <Icon class="size-7 text-muted-foreground" aria-hidden="true" />
  <h3 class="text-base">{title}</h3>
  {#if description}
    <p class="max-w-sm text-sm leading-relaxed text-balance text-muted-foreground">{description}</p>
  {/if}
</div>
