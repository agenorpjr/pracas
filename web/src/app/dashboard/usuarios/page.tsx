import { redirect } from "next/navigation";
import { Monitor, UserCheck, Users, Wrench } from "lucide-react";
import { UsuariosAdmin } from "@/components/dashboard/UsuariosAdmin";
import { AppLayout } from "@/components/layouts/AppLayout";
import { PageHeader } from "@/components/ui/page-header";
import { StatCard, StatGrid } from "@/components/ui/stat-card";
import { ErrorAlert } from "@/components/ui/feedback";
import { listLojasGerenciaveisAction, listUsuariosAction } from "@/lib/api/usuarios-actions";
import { getMeAction } from "@/lib/auth/server";
import type { ApiReadError } from "@/lib/api/types";

export default async function UsuariosPage() {
  const me = await getMeAction();
  if (!me.ok && (me.reason === "no_session" || me.reason === "invalid_session")) redirect("/");
  if (!me.ok) return <AppLayout><PageMessage message={me.message} /></AppLayout>;
  // O super-admin de plataforma gerencia empresas (cross-tenant), não usuários
  // de um tenant: sem lojas no escopo, a tela de usuários não faz sentido.
  if (me.data.is_platform_admin) redirect("/plataforma");
  if (!me.data.permissoes.includes("usuario.gerenciar")) return <AppLayout><PageMessage message="Sua conta não tem permissão para gerenciar usuários." /></AppLayout>;

  const [usersResult, storesResult] = await Promise.all([listUsuariosAction(), listLojasGerenciaveisAction()]);
  if ((!usersResult.ok && usersResult.error === "unauthorized") || (!storesResult.ok && storesResult.error === "unauthorized")) redirect("/");
  const error: ApiReadError | undefined = !usersResult.ok ? usersResult : !storesResult.ok ? storesResult : undefined;

  const usuarios = usersResult.ok ? usersResult.data : [];
  const ativos = usuarios.filter((usuario) => usuario.ativo).length;
  const operadores = usuarios.filter((usuario) => usuario.papeis?.includes("OPERADOR")).length;
  const paineis = usuarios.filter((usuario) => usuario.papeis?.includes("PAINEL")).length;

  return <AppLayout>
    <div className="space-y-6">
      <PageHeader
        eyebrow="Equipe"
        title="Usuários"
        description="Cadastre operadores com acesso restrito às praças selecionadas e acessos somente de visualização do painel."
      />

      <StatGrid className="lg:grid-cols-4">
        <StatCard label="Usuários" value={usuarios.length} icon={Users} />
        <StatCard label="Ativos" value={ativos} icon={UserCheck} tone="success" />
        <StatCard label="Operadores" value={operadores} icon={Wrench} tone="info" />
        <StatCard label="Painéis" value={paineis} icon={Monitor} tone="muted" />
      </StatGrid>

      {error && <ErrorAlert>{error.message}</ErrorAlert>}

      <UsuariosAdmin lojas={storesResult.ok ? storesResult.data : []} usuarios={usuarios} usuarioAtualId={me.data.id} />
    </div>
  </AppLayout>;
}

function PageMessage({ message }: { message: string }) {
  return <div className="bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft p-6 lg:p-[32px]">
    <h1 className="text-heading text-xl font-semibold text-[var(--color-text-primary)]">Acesso indisponível</h1>
    <p className="mt-3 text-sm text-[var(--color-text-secondary)]">{message}</p>
  </div>;
}
