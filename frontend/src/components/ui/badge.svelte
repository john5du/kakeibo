<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLAttributes } from "svelte/elements";
  import { cva, type VariantProps } from "class-variance-authority";
  import { cn } from "@/lib/utils";

  const badgeVariants = cva(
    "surface-transition inline-flex max-w-full items-center [overflow-wrap:anywhere] rounded-pill border px-2 py-0.5 font-body text-xs font-medium leading-tight",
    {
      variants: {
        variant: {
          default: "border-rule-2 bg-transparent text-foreground",
          secondary: "border-border bg-surface-subtle text-muted-foreground",
          destructive: "border-destructive-border bg-destructive-soft text-destructive-muted",
          outline: "border-border bg-transparent text-muted-foreground",
          success: "border-success-border bg-success-soft text-success-muted",
          warning: "border-warning-border bg-warning-soft text-warning-muted",
          info: "border-info-border bg-info-soft text-info-muted"
        }
      },
      defaultVariants: {
        variant: "default"
      }
    }
  );

  type Props = HTMLAttributes<HTMLDivElement> &
    VariantProps<typeof badgeVariants> & { children?: Snippet };

  let { variant = "default", class: className, children, ...rest }: Props = $props();
</script>

<div {...rest} class={cn(badgeVariants({ variant }), className)}>
  {@render children?.()}
</div>
