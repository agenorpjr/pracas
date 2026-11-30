import Link from "next/link";
import { redirect } from "next/navigation";
import { LogOut } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ProductionDesk } from "@/components/dashboard/ProductionDesk";
import { getMeAction } from "@/lib/auth/server";
import { logout } from "@/lib/auth/actions";
import { getPracaOperacaoContext } from "@/lib/api/operacao";
import { getPublicPanel } from "@/lib/api/public-panel";
import { isUuid } from "@/lib/api/types";

interface ProductionPageProps {
  params: Promise<{ lojaId: string; pracaId: string }>;
}

export default async function ProductionPage({ params }: ProductionPageProps) {
  const { lojaId, pracaId } = await params;
  const me = await getMeAction();
  if (!me.ok && (me.reason === "no_session" || me.reason === "invalid_session")) redirect("/");
  if (!me.ok) return <PageError message={`Não foi possível validar a sessão: ${me.message}`} />;
  if (!isUuid(lojaId) || !isUuid(pracaId)) return <PageError message="Identificador da loja ou praça inválido." />;

  const context = await getPracaOperacaoContext(lojaId, pracaId);
  if (!context.ok) {
    if (context.error === "unauthorized") redirect("/");
    const message = context.error === "forbidden"
      ? "Sua conta não está autorizada a operar esta praça."
      : context.error === "not_found"
        ? "Praça não encontrada nesta loja."
        : context.message;
    return <PageError message={message} />;
  }

  const panel = await getPublicPanel(lojaId);
  if (!panel.ok) return <PageError message={panel.error === "not_found" ? "Loja não encontrada." : panel.message} />;

  return <main className="min-h-screen bg-[var(--color-bg)] p-4 sm:p-8">
    <div className="mx-auto w-full max-w-5xl">
      <header className="mb-7 flex flex-wrap items-start justify-between gap-4 rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-6">
        <div>
          <p className="text-xs font-semibold uppercase tracking-widest text-[var(--color-primary)]">Produção</p>
          <h1 className="text-heading mt-1 text-4xl font-semibold leading-tight text-[var(--color-text-primary)]">
            {context.data.praca.nome}
          </h1>
          <p className="mt-1 text-sm text-[var(--color-text-secondary)]">{context.data.loja.nome}</p>
        </div>
        <form action={logout}><Button type="submit" variant="outline"><LogOut className="mr-2 h-4 w-4" aria-hidden="true" />Sair</Button></form>
      </header>
      <ProductionDesk lojaId={lojaId} pracaId={pracaId} pracaNome={context.data.praca.nome} initialSnapshot={panel.data} />
    </div>
  </main>;
}

function PageError({ message }: { message: string }) {
  return <main className="flex min-h-screen items-center justify-center bg-[var(--color-bg)] p-6"><div className="w-full max-w-lg rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-8"><h1 className="text-heading text-xl font-semibold text-[var(--color-text-primary)]">Área de produção indisponível</h1><p className="mt-3 text-sm text-[var(--color-text-secondary)]">{message}</p><div className="mt-6 flex items-center justify-between"><Link href="/dashboard" className="text-sm underline underline-offset-4">Voltar às lojas</Link><form action={logout}><Button type="submit" variant="outline"><LogOut className="mr-2 h-4 w-4" aria-hidden="true" />Sair</Button></form></div></div></main>;
}
