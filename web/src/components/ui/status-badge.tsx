import { cn } from "@/lib/utils";

type BadgeVariant = "success" | "error" | "warning" | "info" | "neutral";

interface StatusBadgeProps {
  variant?: BadgeVariant;
  children: React.ReactNode;
  className?: string;
  dot?: boolean;
}

const variantStyles: Record<BadgeVariant, string> = {
  success: "bg-[var(--color-success-bg)] text-[var(--color-success-text)]",
  error: "bg-[var(--color-error-bg)] text-[var(--color-error-text)]",
  warning: "bg-amber-50 text-amber-700",
  info: "bg-blue-50 text-blue-700",
  neutral: "bg-[var(--color-bg)] text-[var(--color-text-secondary)]",
};

const dotStyles: Record<BadgeVariant, string> = {
  success: "bg-[var(--color-success)]",
  error: "bg-[var(--color-error)]",
  warning: "bg-amber-500",
  info: "bg-blue-500",
  neutral: "bg-gray-400",
};

export function StatusBadge({ variant = "neutral", children, className, dot = false }: StatusBadgeProps) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-xs font-medium",
        variantStyles[variant],
        className
      )}
    >
      {dot && <span className={cn("h-1.5 w-1.5 rounded-full", dotStyles[variant])} />}
      {children}
    </span>
  );
}