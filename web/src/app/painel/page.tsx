import { redirect } from "next/navigation";
import { getMeAction } from "@/lib/auth/server";

export default async function PainelLandingPage() {
  const me = await getMeAction();
  if (!me.ok && (me.reason === "no_session" || me.reason === "invalid_session")) redirect("/");
  if (!me.ok) {
    return <main className="flex min-h-screen items-center justify-center bg-[var(--color-bg)] p-6"><div role="alert" className="max-w-lg rounded-xl border border-[var(--color-border)] bg-[var(--color-surface)] p-8"><h1 className="text-heading text-xl font-semibold">Painel indisponível</h1><p className="mt-3 text-sm text-[var(--color-text-secondary)]">{me.message}</p><a href="/painel" className="mt-5 inline-block text-sm underline underline-offset-4">Tentar novamente</a></div></main>;
  }

  if (!me.data.permissoes.includes("painel.visualizar") || !me.data.loja_id) redirect("/dashboard");
  redirect(`/publico/painel/${encodeURIComponent(me.data.loja_id)}`);
}
