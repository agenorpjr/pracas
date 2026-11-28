import Link from "next/link";
import { redirect } from "next/navigation";
import { MapPin, Store } from "lucide-react";
import { AppLayout } from "@/components/layouts/AppLayout";
import { PageHeader } from "@/components/ui/page-header";
import { StatCard, StatGrid } from "@/components/ui/stat-card";
import { Card, CardContent } from "@/components/ui/card";
import { EmptyState } from "@/components/ui/empty-state";
import { Button } from "@/components/ui/button";
import { getMeAction } from "@/lib/auth/server";
import { listMinhasPracasOperacionais } from "@/lib/api/operacao";

export default async function OperacaoPage() {
  const me = await getMeAction();
  if (!me.ok && (me.reason === "no_session" || me.reason === "invalid_session")) redirect("/");
  if (!me.ok) return <AppLayout><Message message={me.message} /></AppLayout>;

  const result = await listMinhasPracasOperacionais();
  if (!result.ok && result.error === "unauthorized") redirect("/");
  if (!result.ok) return <AppLayout><Message message={result.message} /></AppLayout>;

  const pracas = result.data;
  const lojas = new Set(pracas.map(({ loja }) => loja.id)).size;
  const isAdmin = me.data.papeis.includes("ADMIN");

  return <AppLayout>
    <div className="space-y-6">
      <PageHeader
        eyebrow="Operação"
        title="Minhas praças de operação"
        description={`Olá, ${me.data.nome || me.data.email}. Escolha uma praça para chamar as comandas prontas.`}
      />

      <StatGrid>
        <StatCard label="Praças disponíveis" value={pracas.length} icon={MapPin} />
        <StatCard label="Lojas" value={lojas} icon={Store} tone="info" />
      </StatGrid>

      {pracas.length === 0 ? (
        <Card className="border-[var(--color-border)] bg-[var(--color-surface)]">
          <CardContent className="pt-6">
            <EmptyState
              icon={MapPin}
              title="Nenhuma praça vinculada"
              description={
                isAdmin
                  ? "Como administrador, escolha uma loja no painel administrativo e use o link Operar praça."
                  : "Nenhuma praça ativa está vinculada à sua conta para operação. Peça ao administrador da loja para conferir sua permissão e seus vínculos."
              }
              actionLabel={isAdmin ? "Ir para lojas" : undefined}
              actionHref={isAdmin ? "/dashboard" : undefined}
            />
          </CardContent>
        </Card>
      ) : (
        <ul className="grid gap-4 sm:grid-cols-2">
          {pracas.map(({ loja, praca }) => (
            <li key={praca.id}>
              <Card className="h-full border-[var(--color-border)] bg-[var(--color-surface)] transition-colors hover:border-[var(--color-primary)]/60">
                <CardContent className="flex h-full flex-col p-5">
                  <p className="text-ui text-sm text-[var(--color-text-secondary)]">
                    {loja.nome} · <span className="font-mono">{loja.codigo}</span>
                  </p>
                  <h2 className="text-heading mt-1 flex items-center gap-2 text-lg font-semibold text-[var(--color-text-primary)]">
                    <span
                      className="h-2.5 w-2.5 rounded-full"
                      style={{ backgroundColor: praca.cor || "var(--color-border)" }}
                      aria-hidden="true"
                    />
                    {praca.nome}
                  </h2>
                  <div className="mt-4">
                    <Button asChild variant="brand" className="w-full">
                      <Link href={`/operacao/lojas/${encodeURIComponent(loja.id)}/pracas/${encodeURIComponent(praca.id)}`}>
                        Abrir operação
                      </Link>
                    </Button>
                  </div>
                </CardContent>
              </Card>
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
