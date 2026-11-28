import type { ComponentType, ReactNode } from "react";
import { Card, CardContent } from "@/components/ui/card";
import { cn } from "@/lib/utils";

type StatTone = "default" | "success" | "muted" | "warning" | "info";

const toneStyles: Record<StatTone, string> = {
  default: "text-[var(--color-primary)]",
  success: "text-emerald-600",
  muted: "text-slate-400",
  warning: "text-amber-600",
  info: "text-blue-600",
};

interface StatCardProps {
  label: string;
  value: number | string;
  icon: ComponentType<{ className?: string }>;
  tone?: StatTone;
  hint?: string;
}

// Card de resumo usado no topo das telas administrativas (mesmo padrão da
// área /plataforma): ícone, número em destaque e rótulo curto.
export function StatCard({ label, value, icon: Icon, tone = "default", hint }: StatCardProps) {
  return (
    <Card className="border-[var(--color-border)] bg-[var(--color-surface)]">
      <CardContent className="flex items-center gap-4 p-5">
        <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-lg bg-[var(--color-bg)]">
          <Icon className={cn("h-5 w-5", toneStyles[tone])} aria-hidden="true" />
        </div>
        <div className="min-w-0">
          <p className="text-2xl font-semibold text-[var(--color-text-primary)]">{value}</p>
          <p className="text-xs text-[var(--color-text-secondary)]">{label}</p>
          {hint && <p className="mt-0.5 text-[11px] text-[var(--color-text-tertiary)]">{hint}</p>}
        </div>
      </CardContent>
    </Card>
  );
}

export function StatGrid({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={cn("grid gap-4 sm:grid-cols-2 lg:grid-cols-3", className)}>{children}</div>;
}
