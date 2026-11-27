import { PublicPanelClient } from "@/components/public/PublicPanelClient";
import { getPublicPanel } from "@/lib/api/public-panel";
import { isUuid } from "@/lib/api/types";
import { getMeAction } from "@/lib/auth/server";
import { redirect } from "next/navigation";

interface PublicPanelPageProps {
  params: Promise<{ lojaId: string }>;
}

export default async function PublicPanelPage({ params }: PublicPanelPageProps) {
  const { lojaId } = await params;
  const me = await getMeAction();
  if (!me.ok && (me.reason === "no_session" || me.reason === "invalid_session")) redirect("/");
  if (!me.ok) return <PanelError message={me.message} retryHref={`/publico/painel/${encodeURIComponent(lojaId)}`} />;
  if (!isUuid(lojaId)) return <PanelError message="Identificador da loja inválido." retryHref={null} />;
  const result = await getPublicPanel(lojaId);
  if (!result.ok) {
    const message = result.error === "not_found"
      ? "Loja não encontrada."
      : result.error === "bad_request"
        ? "Identificador da loja inválido."
        : result.message;
    return <PanelError message={message} retryHref={result.error === "server_error" || result.error === "timeout" || result.error === "unavailable" ? `/publico/painel/${encodeURIComponent(lojaId)}` : null} />;
  }
  return <PublicPanelClient lojaId={lojaId} initialSnapshot={result.data} />;
}

function PanelError({ message, retryHref }: { message: string; retryHref: string | null }) {
  return <main className="flex min-h-screen items-center justify-center bg-[#0a0a0a] p-6 text-white"><div className="max-w-lg rounded-xl border border-white/10 bg-[#171717] p-8 text-center"><h1 className="text-xl font-semibold">Painel indisponível</h1><p className="mt-3 text-white/70">{message}</p>{retryHref && <a href={retryHref} className="mt-5 inline-block font-medium text-emerald-300 underline underline-offset-4">Tentar novamente</a>}</div></main>;
}
