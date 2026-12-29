<script lang="ts">
  import type { HTMLTextareaAttributes } from "svelte/elements";
  import { cn } from "@/lib/utils";

  type Props = Omit<HTMLTextareaAttributes, "value"> & {
    value?: string;
    ref?: HTMLTextAreaElement | null;
  };

  let {
    class: className,
    value = $bindable(""),
    ref = $bindable<HTMLTextAreaElement | null>(null),
    rows = 3,
    ...rest
  }: Props = $props();
</script>

<textarea
  bind:this={ref}
  bind:value
  {rows}
  {...rest}
  class={cn(
    "ui-field surface-transition focus-ring-inset flex w-full resize-y rounded-pill border border-input bg-card px-3 py-2 font-body text-sm text-foreground placeholder:text-muted-foreground hover:bg-surface-subtle/50 aria-invalid:border-destructive disabled:cursor-not-allowed disabled:opacity-55",
    className
  )}
></textarea>
