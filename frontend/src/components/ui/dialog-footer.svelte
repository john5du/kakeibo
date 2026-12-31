<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";
  import { cn } from "@/lib/utils";

  let { class: className, children, error, errorId, ...rest }: HTMLAttributes<HTMLDivElement> & { children?: Snippet; error?: string | null; errorId?: string } =
    $props();
</script>

{#if error}
  <p id={errorId} role="alert" class="surface-status-destructive max-h-[20dvh] shrink-0 overflow-y-auto border-t px-4 py-2 text-sm [overflow-wrap:anywhere] sm:px-6">
    {error}
  </p>
{/if}
<div
  {...rest}
  class={cn(
    "shrink-0 grid grid-cols-[minmax(0,1fr)_minmax(0,1.8fr)] gap-2 border-t border-border bg-surface-subtle/60 px-4 pt-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] [&>:only-child]:col-span-full max-sm:[&>button]:h-auto max-sm:[&>button]:min-h-11 max-sm:[&>button]:whitespace-normal max-sm:[&>button]:px-2 max-sm:[&>button]:py-2 sm:flex sm:items-center sm:justify-end sm:px-6 sm:py-3.5 short-screen:pt-2 short-screen:pb-[max(0.5rem,env(safe-area-inset-bottom))]",
    className
  )}
>
  {@render children?.()}
</div>
