import { LucideIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
import Link from "next/link";

interface EmptyStateProps {
  icon: LucideIcon;
  title: string;
  description: string;
  actionLabel?: string;
  actionHref?: string;
}

export function EmptyState({ icon: Icon, title, description, actionLabel, actionHref }: EmptyStateProps) {
  return (
    <div className="flex flex-col items-center justify-center py-12 px-4 text-center">
      <div className="w-14 h-14 rounded-full bg-[var(--color-bg)] flex items-center justify-center mb-4">
        <Icon className="h-6 w-6 text-[var(--color-text-secondary)]" aria-hidden="true" />
      </div>
      <h3 className="text-heading font-semibold text-lg text-[var(--color-text-primary)] mb-1">
        {title}
      </h3>
      <p className="text-ui text-sm text-[var(--color-text-secondary)] max-w-sm mb-5">
        {description}
      </p>
      {actionLabel && actionHref && (
        <Button asChild variant="brand" size="lg">
          <Link href={actionHref}>{actionLabel}</Link>
        </Button>
      )}
    </div>
  );
}