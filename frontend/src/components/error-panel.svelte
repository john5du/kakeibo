<script lang="ts">
  import { CircleAlert } from "@lucide/svelte";
  import { Button } from "@/components/ui/button";
  import { cn } from "@/lib/utils";

  let { error, reset, title, embedded = false }: {
    error: unknown;
    reset: () => void;
    title?: string;
    embedded?: boolean;
  } = $props();

  const message = $derived(error instanceof Error ? error.message : String(error ?? ""));
</script>

<div class={cn(
  "flex w-full min-w-0 flex-wrap items-center justify-between gap-3 p-4 sm:p-6",
  !embedded && "almanac-sheet mx-auto max-w-lg border-destructive-border"
)}>
  <div role="alert" class="min-w-[min(100%,10rem)] flex-1 space-y-1.5 [overflow-wrap:anywhere]">
    <h2 class="flex items-center gap-2 text-base">
      <CircleAlert class="size-4 shrink-0 text-destructive-muted" aria-hidden="true" />
      <span>{title ?? "应用出现异常"}</span>
    </h2>
    {#if message}
      <p class="text-sm leading-relaxed text-muted-foreground max-md:text-balance">{message}</p>
    {/if}
  </div>
  <Button type="button" size="sm" variant="outline" onclick={reset}>重试</Button>
</div>
