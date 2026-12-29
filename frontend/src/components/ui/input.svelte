<script lang="ts">
  import type { HTMLInputAttributes } from "svelte/elements";
  import { cva, type VariantProps } from "class-variance-authority";
  import { cn } from "@/lib/utils";

  const inputVariants = cva(
    "ui-field surface-transition focus-ring-inset flex w-full min-w-0 rounded-pill border border-input bg-card font-body text-sm text-foreground file:border-0 file:bg-transparent file:text-sm file:font-medium placeholder:text-muted-foreground hover:bg-surface-subtle/50 aria-invalid:border-destructive disabled:cursor-not-allowed disabled:opacity-55",
    {
      variants: {
        size: {
          default: "h-9 px-3 py-1.5 lg:h-10 lg:py-2",
          sm: "h-9 px-3 py-1.5"
        }
      },
      defaultVariants: {
        size: "default"
      }
    }
  );

  type Props = Omit<HTMLInputAttributes, "size" | "value"> &
    VariantProps<typeof inputVariants> & {
      value?: string | number | null;
      ref?: HTMLInputElement | null;
    };

  let {
    class: className,
    type = "text",
    size = "default",
    value = $bindable(""),
    ref = $bindable<HTMLInputElement | null>(null),
    ...rest
  }: Props = $props();
</script>

<input bind:this={ref} bind:value {type} {...rest} class={cn(inputVariants({ size }), className)} />
