import type { VariantProps } from "class-variance-authority"
import { cva } from "class-variance-authority"

export { default as Button } from "./Button.vue"

export const buttonVariants = cva(
  "inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-sm text-sm font-medium transition-all duration-200 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:size-4 [&_svg]:shrink-0",
  {
    variants: {
      variant: {
        default:
          "bg-primary text-primary-foreground border border-primary hover:bg-primary/85 hover:shadow-[0_0_20px_-6px_rgba(0,255,194,0.75)]",
        destructive:
          "bg-destructive/15 text-destructive border border-destructive/50 hover:bg-destructive/25",
        outline:
          "border border-border bg-transparent text-foreground hover:border-primary/60 hover:text-primary hover:bg-primary/5",
        secondary:
          "bg-secondary text-secondary-foreground border border-border hover:bg-border",
        ghost:
          "text-muted-foreground hover:bg-accent hover:text-foreground",
        link: "text-primary underline-offset-4 hover:underline",
      },
      size: {
        "default": "h-9 px-4 py-2",
        "xs": "h-7 px-2 text-[11px]",
        "sm": "h-8 px-3 text-xs",
        "lg": "h-10 px-6",
        "icon": "h-9 w-9",
        "icon-sm": "size-8",
        "icon-lg": "size-10",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  },
)

export type ButtonVariants = VariantProps<typeof buttonVariants>
