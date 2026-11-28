import { redirect } from "next/navigation";
import { Suspense } from "react";
import { listLojasAction } from "@/lib/api/lojas-actions";
import { getMeAction } from "@/lib/auth/server";
import { LojasList } from "@/components/dashboard/LojasList";
import { CreateLojaForm } from "@/components/dashboard/CreateLojaForm";
import { AppLayout } from "@/components/layouts/AppLayout";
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

export default async function DashboardPage() {
  // Operadores não gerenciam lojas: o dashboard não lista nada para eles.
  // Encaminha para a operação das praças vinculadas.
  const me = await getMeAction();
  if (me.ok && !me.data.permissoes.includes("loja.gerenciar") && me.data.permissoes.includes("ticket.operar")) {
    redirect("/operacao");
  }

  const { initialData, hasNextPage, error, initialParams } = await getInitialData();

  return (
    <AppLayout>
      <div className="bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft p-6 lg:p-[32px]">
        <div className="mb-6">
          <h1 className="text-heading font-semibold text-2xl text-[var(--color-text-primary)] tracking-tight leading-snug">
            Lojas
          </h1>
          <p className="text-ui text-sm text-[var(--color-text-secondary)] mt-1 leading-normal">
            Gerencie suas lojas e praças de atendimento.
          </p>
        </div>

        <Suspense fallback={<div className="mb-4">Carregando formulário...</div>}>
          <CreateLojaForm />
        </Suspense>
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
