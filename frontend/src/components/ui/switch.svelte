<script lang="ts">
  import type { HTMLButtonAttributes } from "svelte/elements";
  import { cn } from "@/lib/utils";

  type Props = Omit<HTMLButtonAttributes, "onchange"> & {
    checked?: boolean;
    onCheckedChange?: (checked: boolean) => void;
    class?: string;
  };

  let {
    class: className,
    checked = false,
    onCheckedChange,
    disabled,
    onclick,
    ...rest
  }: Props = $props();
</script>

<button
  type="button"
  role="switch"
  aria-checked={checked}
  {disabled}
  {...rest}
  class={cn(
    "ui-switch focus-ring inline-flex shrink-0 cursor-pointer items-center justify-center whitespace-nowrap rounded-pill disabled:cursor-not-allowed disabled:opacity-55",
    className
  )}
  onclick={(event) => {
    onclick?.(event);
    if (disabled || event.defaultPrevented) return;
    onCheckedChange?.(!checked);
  }}
>
  <span
    aria-hidden="true"
    class={cn(
      "surface-transition pointer-events-none flex h-5 w-10 items-center rounded-pill border p-0.5",
      checked
        ? "border-primary bg-primary"
        : "border-input bg-surface-subtle"
    )}
  >
    <span
      class={cn(
        "h-3.5 w-3.5 rounded-pill transition-transform",
        checked ? "translate-x-5 bg-primary-foreground" : "bg-muted-foreground"
      )}
    ></span>
  </span>
</button>
