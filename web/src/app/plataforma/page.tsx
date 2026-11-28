import { redirect } from "next/navigation";
import { AppLayout } from "@/components/layouts/AppLayout";
import { getMeAction } from "@/lib/auth/server";
import { listEmpresasAction } from "@/lib/api/empresas-actions";
import { EmpresasAdmin } from "@/components/plataforma/EmpresasAdmin";

// Área do super-admin de plataforma (cross-tenant): cria empresas e o
// administrador de cada empresa. O admin da empresa gerencia lojas/praças/
// usuários no /dashboard.
export default async function PlataformaPage() {
  const me = await getMeAction();
  if (!me.ok && (me.reason === "no_session" || me.reason === "invalid_session")) redirect("/");
  if (!me.ok) {
    return (
      <AppLayout>
        <div className="rounded-[var(--radius)] border border-[var(--color-border)] bg-[var(--color-surface)] p-8">
          <h1 className="text-heading text-xl font-semibold text-[var(--color-text-primary)]">Plataforma indisponível</h1>
          <p className="mt-3 text-sm text-[var(--color-text-secondary)]">{me.message}</p>
        </div>
      </AppLayout>
    );
  }
  if (!me.data.is_platform_admin) redirect("/dashboard");

  const result = await listEmpresasAction();
  return (
    <AppLayout>
      <EmpresasAdmin
        initialData={result.ok ? result.data : []}
        initialError={result.ok ? undefined : { error: result.error, message: result.message }}
      />
    </AppLayout>
  );
}
