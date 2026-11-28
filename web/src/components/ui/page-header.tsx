import type { ReactNode } from "react";

interface PageHeaderProps {
  eyebrow?: string;
  title: string;
  description?: string;
  actions?: ReactNode;
  meta?: ReactNode;
}

// Cabeçalho padrão das telas internas: sobrancelha (contexto), título,
// descrição curta, metadados (código/status) e ações primárias à direita.
export function PageHeader({ eyebrow, title, description, actions, meta }: PageHeaderProps) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-4">
      <div className="min-w-0">
        {eyebrow && (
          <p className="text-sm font-semibold uppercase tracking-widest text-[var(--color-primary)]">{eyebrow}</p>
        )}
        <h1 className="text-heading mt-1 text-2xl font-semibold text-[var(--color-text-primary)]">{title}</h1>
        {description && (
          <p className="text-ui mt-1 max-w-xl text-sm text-[var(--color-text-secondary)]">{description}</p>
        )}
        {meta && <div className="mt-2 flex flex-wrap items-center gap-3">{meta}</div>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  );
}
