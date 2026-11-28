import { redirect } from "next/navigation";
import { getMeAction } from "@/lib/auth/server";

// Ponto de entrada do usuário "somente painel": encaminha para o painel
// público da loja vinculada. Sem loja vinculada, mostra uma mensagem em vez
// de redirecionar para o dashboard (que devolveria o usuário para cá).
export default async function PainelLandingPage() {
  const me = await getMeAction();
  if (!me.ok && (me.reason === "no_session" || me.reason === "invalid_session")) redirect("/");
  if (!me.ok) {
    return <main className="flex min-h-screen items-center justify-center bg-[var(--color-bg)] p-6"><div role="alert" className="max-w-lg rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-8"><h1 className="text-heading text-xl font-semibold">Painel indisponível</h1><p className="mt-3 text-sm text-[var(--color-text-secondary)]">{me.message}</p><a href="/painel" className="mt-5 inline-block text-sm underline underline-offset-4">Tentar novamente</a></div></main>;
  }

  if (!me.data.permissoes.includes("painel.visualizar")) redirect("/dashboard");

  if (!me.data.loja_id) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-[var(--color-bg)] p-6">
        <div className="max-w-lg rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-8">
          <h1 className="text-heading text-xl font-semibold text-[var(--color-text-primary)]">Painel sem loja vinculada</h1>
          <p className="mt-3 text-sm text-[var(--color-text-secondary)]">
            Sua conta tem permissão para visualizar o painel, mas não está vinculada a uma loja. Peça ao administrador
            da empresa para vincular sua conta a uma loja.
          </p>
        </div>
      </main>
    );
  }

  redirect(`/publico/painel/${encodeURIComponent(me.data.loja_id)}`);
}
