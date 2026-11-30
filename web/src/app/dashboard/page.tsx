import { redirect } from "next/navigation";
import { Suspense } from "react";
import { listLojasAction } from "@/lib/api/lojas-actions";
import { getMeAction } from "@/lib/auth/server";
import { LojasList } from "@/components/dashboard/LojasList";
import { CreateLojaForm } from "@/components/dashboard/CreateLojaForm";
import { AppLayout } from "@/components/layouts/AppLayout";
import { PageHeader } from "@/components/ui/page-header";
import type { LojaResponse, ListLojasParams } from "@/lib/api/types";

const DEFAULT_LIMIT = 50;

async function getInitialData() {
  const initialParams: ListLojasParams = { limit: DEFAULT_LIMIT, offset: 0 };
  const lojasResult = await listLojasAction(initialParams);

  let initialData: LojaResponse[] = [];
  let hasNextPage = false;
  let error: { error: string; message: string } | undefined;

  if (lojasResult.ok) {
    initialData = lojasResult.data;
    hasNextPage = lojasResult.data.length === DEFAULT_LIMIT;
  } else if (lojasResult.error === "unauthorized") {
    redirect("/");
  } else {
    error = { error: lojasResult.error, message: lojasResult.message };
  }

  return { initialData, hasNextPage, error, initialParams };
}

interface DashboardPageProps {
  searchParams: Promise<{ nova?: string | string[] }>;
}

export default async function DashboardPage({ searchParams }: DashboardPageProps) {
  const { nova } = await searchParams;
  const openCreate = nova === "1";
  // O dashboard é a área de gestão. Quem não gerencia lojas/praças/usuários é
  // encaminhado para a área que faz sentido: operação (ticket.operar) ou o
  // painel público da própria loja (painel.visualizar).
  const me = await getMeAction();
  if (me.ok) {
    // Super-admin de plataforma gerencia empresas, não lojas/praças.
    if (me.data.is_platform_admin) redirect("/plataforma");
    const permissoes = me.data.permissoes;
    const canManage = ["loja.gerenciar", "usuario.gerenciar", "praca.gerenciar"].some((perm) =>
      permissoes.includes(perm),
    );
    if (!canManage) {
      if (permissoes.includes("ticket.operar")) redirect("/operacao");
      if (permissoes.includes("painel.visualizar")) redirect("/painel");
    }
  }

  const { initialData, hasNextPage, error, initialParams } = await getInitialData();

  return (
    <AppLayout>
      <div className="space-y-6">
        <PageHeader
          eyebrow="Gestão"
          title="Lojas"
          description="Gerencie suas lojas e praças de atendimento."
          actions={
            <Suspense fallback={<div className="h-10 w-36 animate-pulse rounded-md bg-[var(--color-bg)]" />}>
              <CreateLojaForm key={openCreate ? "nova" : "default"} initialOpen={openCreate} />
            </Suspense>
          }
        />
        <LojasList
          key={`${initialData.length}-${initialData[0]?.id ?? "empty"}`}
          initialData={initialData}
          initialParams={initialParams}
          hasNextPage={hasNextPage}
          error={error}
        />
      </div>
    </AppLayout>
  );
}
