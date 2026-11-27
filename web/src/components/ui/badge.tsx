"use client"

import * as React from "react"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "@/lib/utils"

const badgeVariants = cva(
  "inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-semibold transition-colors focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2",
  {
    variants: {
      variant: {
        default: "border border-[var(--color-border)] bg-[var(--color-bg)] text-[var(--color-text-primary)] hover:bg-[var(--color-border)]",
        secondary: "border border-[var(--color-border)] bg-[var(--color-bg)] text-[var(--color-text-secondary)] hover:bg-[var(--color-border)]",
        destructive: "border border-[var(--color-error)] bg-[var(--color-error-bg)] text-[var(--color-error-text)] hover:bg-[var(--color-error)]/90",
        outline: "border border-[var(--color-border)] bg-transparent text-[var(--color-text-secondary)] hover:bg-[var(--color-border)]",
        success: "border border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-emerald-100",
        warning: "border border-amber-200 bg-amber-50 text-amber-700 hover:bg-amber-100",
      },
      size: {
        default: "h-5 px-2.5 py-0.5 text-xs",
        sm: "h-4 px-2 py-0 text-[10px]",
        lg: "h-6 px-3 py-0.5 text-sm",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  }
)

export interface BadgeProps
  extends React.HTMLAttributes<HTMLDivElement>,
    VariantProps<typeof badgeVariants> {}

function Badge({ className, variant, size, ...props }: BadgeProps) {
  return <div className={cn(badgeVariants({ variant, size }), className)} {...props} />
}

export { Badge, badgeVariants }