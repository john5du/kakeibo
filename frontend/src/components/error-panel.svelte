<script lang="ts">
  import { CircleAlert } from "@lucide/svelte";
  import { Button } from "@/components/ui/button";

  let { error, reset, title }: { error: unknown; reset: () => void; title?: string } = $props();
  const message = $derived(error instanceof Error ? error.message : String(error ?? ""));
</script>

<div class="flex h-full overflow-y-auto p-4 sm:p-6">
  <div class="almanac-sheet m-auto flex w-full max-w-md flex-col items-start gap-4 border-t-destructive p-5 sm:p-6">
    <div role="alert" class="w-full space-y-2">
      <h1 class="flex min-w-0 items-center gap-2 break-words font-display text-xl font-semibold text-foreground">
        <CircleAlert class="size-5 shrink-0 text-destructive-muted" aria-hidden="true" />
        <span>{title ?? "应用出现异常"}</span>
      </h1>
      {#if message}
        <p class="break-words font-body text-sm leading-relaxed text-muted-foreground">{message}</p>
      {/if}
    </div>
    <Button type="button" variant="outline" onclick={reset}>重试连接</Button>
  </div>
</div>
