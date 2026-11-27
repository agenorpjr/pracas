import { redirect } from "next/navigation";
import { OperadoresAdmin } from "@/components/dashboard/OperadoresAdmin";
import { PainelViewerAdmin } from "@/components/dashboard/PainelViewerAdmin";
import { AppLayout } from "@/components/layouts/AppLayout";
import { listLojasGerenciaveisAction, listUsuariosAction } from "@/lib/api/usuarios-actions";
import { getMeAction } from "@/lib/auth/server";
import type { ApiReadError } from "@/lib/api/types";

export default async function UsuariosPage() {
  const me = await getMeAction();
  if (!me.ok && (me.reason === "no_session" || me.reason === "invalid_session")) redirect("/");
  if (!me.ok) return <AppLayout><PageMessage message={me.message} /></AppLayout>;
  if (!me.data.permissoes.includes("usuario.gerenciar")) return <AppLayout><PageMessage message="Sua conta não tem permissão para gerenciar usuários." /></AppLayout>;

  const [usersResult, storesResult] = await Promise.all([listUsuariosAction(), listLojasGerenciaveisAction()]);
  if ((!usersResult.ok && usersResult.error === "unauthorized") || (!storesResult.ok && storesResult.error === "unauthorized")) redirect("/");
  const error: ApiReadError | undefined = !usersResult.ok ? usersResult : !storesResult.ok ? storesResult : undefined;

  return <AppLayout>
    <div className="bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft p-6 lg:p-[32px]">
      <header className="mb-6">
        <h1 className="text-heading font-semibold text-2xl text-[var(--color-text-primary)] tracking-tight leading-snug">
          Usuários e operação
        </h1>
        <p className="text-ui text-sm text-[var(--color-text-secondary)] mt-1">
          Cadastre operadores com acesso restrito às praças selecionadas.
        </p>
      </header>
      {error && <p role="alert" className="mb-5 rounded-md border border-[var(--color-error)] bg-[var(--color-error-bg)] p-3 text-sm text-[var(--color-error-text)]">{error.message}</p>}
      <OperadoresAdmin lojas={storesResult.ok ? storesResult.data : []} usuarios={usersResult.ok ? usersResult.data : []} usuarioAtualId={me.data.id} />
      <div className="mt-6"><PainelViewerAdmin lojas={storesResult.ok ? storesResult.data : []} /></div>
    </div>
  </AppLayout>;
}

function PageMessage({ message }: { message: string }) {
  return <div className="bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft p-6 lg:p-[32px]">
    <h1 className="text-heading text-xl font-semibold text-[var(--color-text-primary)]">Acesso indisponível</h1>
    <p className="mt-3 text-sm text-[var(--color-text-secondary)]">{message}</p>
  </div>;
}
