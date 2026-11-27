import Link from "next/link";
import { redirect } from "next/navigation";
import { AppLayout } from "@/components/layouts/AppLayout";
import { getMeAction } from "@/lib/auth/server";
import { listMinhasPracasOperacionais } from "@/lib/api/operacao";

export default async function OperacaoPage() {
  const me = await getMeAction();
  if (!me.ok && (me.reason === "no_session" || me.reason === "invalid_session")) redirect("/");
  if (!me.ok) return <AppLayout><Message message={me.message} /></AppLayout>;

  const result = await listMinhasPracasOperacionais();
  if (!result.ok && result.error === "unauthorized") redirect("/");
  if (!result.ok) return <AppLayout><Message message={result.message} /></AppLayout>;

  return <AppLayout>
    <div className="bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft p-6 lg:p-[32px]">
      <header className="mb-6">
        <p className="text-ui text-sm text-[var(--color-text-secondary)]">{me.data.nome || me.data.email}</p>
        <h1 className="text-heading font-semibold text-2xl text-[var(--color-text-primary)] tracking-tight leading-snug mt-1">
          Minhas praças de operação
        </h1>
      </header>
      {result.data.length === 0 ? (
        <p className="rounded-lg border border-[var(--color-border)] p-6 text-sm text-[var(--color-text-secondary)]">
          {me.data.papeis.includes("ADMIN")
            ? "Como administrador, escolha uma loja no painel administrativo e use o link Operar praça."
            : "Nenhuma praça ativa está vinculada à sua conta para operação. Peça ao administrador da loja para conferir sua permissão e seus vínculos."}
        </p>
      ) : (
        <ul className="grid gap-4 sm:grid-cols-2">
          {result.data.map(({ loja, praca }) => (
            <li key={praca.id} className="rounded-lg border border-[var(--color-border)] p-5">
              <p className="text-sm text-[var(--color-text-secondary)]">{loja.nome} · {loja.codigo}</p>
              <h2 className="text-heading mt-1 text-lg font-semibold text-[var(--color-text-primary)]">{praca.nome}</h2>
              <Link
                href={`/operacao/lojas/${encodeURIComponent(loja.id)}/pracas/${encodeURIComponent(praca.id)}`}
                className="mt-4 inline-block text-sm font-medium underline underline-offset-4"
              >
                Abrir operação
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  </AppLayout>;
}

function Message({ message }: { message: string }) {
  return <div className="bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft p-6 lg:p-[32px]">
    <h1 className="text-heading text-xl font-semibold text-[var(--color-text-primary)]">Operação indisponível</h1>
    <p className="mt-3 text-sm text-[var(--color-text-secondary)]">{message}</p>
    <Link href="/" className="mt-5 inline-block text-sm underline underline-offset-4">Ir para o login</Link>
  </div>;
}
