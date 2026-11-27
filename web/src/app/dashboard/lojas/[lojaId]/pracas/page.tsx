import Link from "next/link";
import { redirect } from "next/navigation";
import { AlertCircle, Monitor } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Breadcrumbs } from "@/components/ui/breadcrumbs";
import { PracasList } from "@/components/dashboard/PracasList";
import { CreatePracaForm } from "@/components/dashboard/CreatePracaForm";
import { AppLayout } from "@/components/layouts/AppLayout";
import { getLojaAction, listPracasAction } from "@/lib/api/lojas-actions";
import { isUuid, type ApiReadError, type ListPracasParams } from "@/lib/api/types";

const DEFAULT_LIMIT = 50;

interface PracasPageProps {
  params: Promise<{ lojaId: string }>;
}

function detailErrorMessage(error: ApiReadError): string {
  switch (error.error) {
    case "forbidden":
      return "Você não tem permissão para consultar esta loja.";
    case "not_found":
      return "Loja não encontrada ou sem acesso.";
    case "bad_request":
      return "O identificador da loja é inválido.";
    case "conflict":
      return "Os dados mudaram. Atualize a página e tente novamente.";
    case "invalid_response":
      return "O servidor retornou uma resposta inválida.";
    case "timeout":
    case "server_error":
    case "unavailable":
      return error.message;
    case "unauthorized":
      return "Sua sessão expirou. Faça login novamente.";
  }
}

function canRetry(error: ApiReadError): boolean {
  return error.error === "unavailable" || error.error === "server_error" ||
    error.error === "timeout" || error.error === "invalid_response";
}

export default async function PracasPage({ params }: PracasPageProps) {
  const { lojaId } = await params;
  const initialParams: ListPracasParams = { limit: DEFAULT_LIMIT, offset: 0 };

  const lojaResult = isUuid(lojaId)
    ? await getLojaAction(lojaId)
    : { ok: false as const, error: "bad_request" as const, message: "Identificador da loja inválido", status: 400 };

  if (!lojaResult.ok && lojaResult.error === "unauthorized") {
    redirect("/");
  }

  const listaResult = lojaResult.ok ? await listPracasAction(lojaId, initialParams) : undefined;
  if (listaResult && !listaResult.ok && listaResult.error === "unauthorized") {
    redirect("/");
  }

  const listError = listaResult && !listaResult.ok ? listaResult : undefined;

  return (
    <AppLayout>
      <div className="bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft p-6 lg:p-[32px]">
        <Breadcrumbs items={[
          { label: "Lojas", href: "/dashboard" },
          { label: lojaResult.ok ? lojaResult.data.nome : "Praças" },
        ]} />

        <header className="mb-6">
          <h1 className="text-heading font-semibold text-2xl text-[var(--color-text-primary)] tracking-tight leading-snug">
            {lojaResult.ok ? lojaResult.data.nome : "Praças"}
          </h1>
          {lojaResult.ok && (
            <div className="mt-2 flex flex-wrap items-center gap-3">
              <p className="text-ui text-sm text-[var(--color-text-secondary)]">
                Código: <span className="font-mono">{lojaResult.data.codigo}</span>
              </p>
              <span className={`inline-flex items-center px-2 py-1 rounded-full text-xs font-medium ${
                lojaResult.data.ativo
                  ? "bg-[var(--color-success-bg)] text-[var(--color-success-text)]"
                  : "bg-[var(--color-error-bg)] text-[var(--color-error-text)]"
              }`}>
                {lojaResult.data.ativo ? "Ativa" : "Inativa"}
              </span>
            </div>
          )}
        </header>

        {!lojaResult.ok && (
          <div className="mb-6 p-4 rounded-[var(--radius)] bg-[var(--color-error-bg)] border border-[var(--color-error)] text-[var(--color-error-text)] text-ui text-sm flex items-center gap-3" role="alert">
            <AlertCircle className="h-5 w-5 flex-shrink-0" aria-hidden="true" />
            <div className="flex-1">
              <p className="font-medium">{detailErrorMessage(lojaResult)}</p>
              {canRetry(lojaResult) && (
                <Button variant="outline" size="sm" className="mt-2 h-8 text-ui" asChild>
                  <a href={`/dashboard/lojas/${encodeURIComponent(lojaId)}/pracas`}>Tentar novamente</a>
                </Button>
              )}
            </div>
          </div>
        )}

        {lojaResult.ok && (
          <div className="mb-6 flex flex-wrap items-center justify-between gap-3">
            <CreatePracaForm lojaId={lojaId} />
            <Button asChild variant="outline" className="h-10 text-ui gap-2">
              <Link href={`/publico/painel/${encodeURIComponent(lojaId)}`}>
                <Monitor className="h-4 w-4" />
                Abrir painel público
              </Link>
            </Button>
          </div>
        )}
        {lojaResult.ok && (
          <PracasList
            key={`${lojaId}-${listError?.error ?? "ok"}`}
            lojaId={lojaId}
            initialData={listaResult?.ok ? listaResult.data : []}
            initialParams={initialParams}
            initialError={listError}
          />
        )}
      </div>
    </AppLayout>
  );
}
