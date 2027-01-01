import { cva, type VariantProps } from "class-variance-authority";

export const buttonVariants = cva(
  "ui-control surface-transition focus-ring inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-pill border font-display font-medium text-sm disabled:cursor-not-allowed disabled:opacity-55",
  {
    variants: {
      variant: {
        default:
          "border-primary bg-primary text-primary-foreground hover:border-primary-hover hover:bg-primary-hover active:bg-primary-pressed",
        destructive:
          "border-destructive bg-destructive text-destructive-foreground hover:opacity-90 active:opacity-80",
        outline:
          "border-rule-strong bg-transparent text-foreground hover:bg-surface-subtle active:bg-surface-strong",
        secondary:
          "border-border bg-surface-subtle text-foreground hover:border-rule-2 hover:bg-surface-hover active:bg-surface-strong",
        ghost:
          "border-transparent bg-transparent text-foreground hover:bg-surface-subtle active:bg-surface-strong"
      },
      size: {
        default: "h-9 px-4 lg:h-10 lg:px-5",
        sm: "h-9 px-3.5 text-sm",
        "icon-sm": "h-9 w-9 shrink-0 max-md:[&>svg]:min-h-4 max-md:[&>svg]:min-w-4"
      }
    },
    defaultVariants: {
      variant: "default",
      size: "default"
    }
  }
);

export type ButtonVariantProps = VariantProps<typeof buttonVariants>;
