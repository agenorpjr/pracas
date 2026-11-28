"use client";

import { FormEvent, useState, type ComponentType, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import {
  AlertCircle,
  Building2,
  CheckCircle2,
  Plus,
  Power,
  PowerOff,
  ShieldCheck,
  X,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { StatusBadge } from "@/components/ui/status-badge";
import { createEmpresaComAdminAction, updateEmpresaAtivoAction } from "@/lib/api/empresas-actions";
import type { EmpresaResponse } from "@/lib/api/empresas";

interface EmpresasAdminProps {
  initialData: EmpresaResponse[];
  initialError?: { error: string; message: string };
}

const inputClass =
  "h-10 w-full rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]";

export function EmpresasAdmin({ initialData, initialError }: EmpresasAdminProps) {
  const router = useRouter();
  const [empresas, setEmpresas] = useState(initialData);
  const [error, setError] = useState(initialError);
  const [success, setSuccess] = useState("");
  const [open, setOpen] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);

  const [nome, setNome] = useState("");
  const [cnpj, setCnpj] = useState("");
  const [adminNome, setAdminNome] = useState("");
  const [adminEmail, setAdminEmail] = useState("");
  const [adminSenha, setAdminSenha] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState("");

  const ativas = empresas.filter((e) => e.ativo).length;

  async function handleCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) return;
    setSubmitting(true);
    setFormError("");
    try {
      const result = await createEmpresaComAdminAction({
        nome,
        cnpj,
        admin_nome: adminNome,
        admin_email: adminEmail,
        admin_senha: adminSenha,
      });
      if (!result.ok) {
        setFormError(result.message);
        return;
      }
      setSuccess(`Empresa "${result.data.empresa.nome}" criada. Administrador: ${result.data.admin.email}`);
      // Atualização otimista: o useState não reinicializa com router.refresh().
      setEmpresas((current) =>
        [...current, result.data.empresa].sort((a, b) => a.nome.localeCompare(b.nome)),
      );
      setNome("");
      setCnpj("");
      setAdminNome("");
      setAdminEmail("");
      setAdminSenha("");
      setOpen(false);
      router.refresh();
    } catch {
      setFormError("Não foi possível criar a empresa.");
    } finally {
      setSubmitting(false);
    }
  }

  async function toggleAtivo(empresa: EmpresaResponse) {
    if (busyId) return;
    setBusyId(empresa.id);
    setError(undefined);
    try {
      const result = await updateEmpresaAtivoAction(empresa.id, !empresa.ativo);
      if (!result.ok) {
        setError({ error: result.error, message: result.message });
        return;
      }
      setEmpresas((current) => current.map((e) => (e.id === empresa.id ? result.data : e)));
    } catch {
      setError({ error: "unavailable", message: "Não foi possível atualizar a empresa." });
    } finally {
      setBusyId(null);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="text-sm font-semibold uppercase tracking-widest text-[var(--color-primary)]">Plataforma</p>
          <h1 className="text-heading mt-1 text-2xl font-semibold text-[var(--color-text-primary)]">Empresas</h1>
          <p className="text-ui mt-1 max-w-xl text-sm text-[var(--color-text-secondary)]">
            Crie empresas e o administrador de cada uma. O admin da empresa gerencia lojas, praças e usuários.
          </p>
        </div>
        <Button variant="brand" onClick={() => setOpen(true)}>
          <Plus className="mr-2 h-4 w-4" aria-hidden="true" />
          Nova empresa
        </Button>
      </div>

      <div className="grid gap-4 sm:grid-cols-3">
        <StatCard label="Empresas" value={empresas.length} icon={Building2} />
        <StatCard label="Ativas" value={ativas} icon={ShieldCheck} tone="success" />
        <StatCard label="Inativas" value={empresas.length - ativas} icon={PowerOff} tone="muted" />
      </div>

      {success && (
        <div
          role="status"
          className="flex items-center gap-2 rounded-lg border border-[var(--color-success)] bg-[var(--color-success-bg)] px-4 py-3 text-sm text-[var(--color-success-text)]"
        >
          <CheckCircle2 className="h-4 w-4 shrink-0" aria-hidden="true" />
          {success}
        </div>
      )}
      {error && (
        <div
          role="alert"
          className="flex items-center gap-2 rounded-lg border border-[var(--color-error)] bg-[var(--color-error-bg)] px-4 py-3 text-sm text-[var(--color-error-text)]"
        >
          <AlertCircle className="h-4 w-4 shrink-0" aria-hidden="true" />
          {error.message}
        </div>
      )}

      <Card className="border-[var(--color-border)] bg-[var(--color-surface)]">
        <CardHeader className="pb-4">
          <CardTitle className="text-heading text-lg font-semibold text-[var(--color-text-primary)]">
            Empresas cadastradas
          </CardTitle>
        </CardHeader>
        <CardContent className="pt-0">
          {empresas.length === 0 ? (
            <div className="py-12 text-center">
              <Building2 className="mx-auto mb-3 h-12 w-12 text-[var(--color-text-tertiary)]" aria-hidden="true" />
              <p className="text-[var(--color-text-secondary)]">Nenhuma empresa cadastrada ainda.</p>
              <p className="mt-1 text-xs text-[var(--color-text-tertiary)]">Clique em “Nova empresa” para começar.</p>
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-[var(--color-border)] text-left text-[var(--color-text-secondary)]">
                    <th className="px-3 py-3 font-medium">Empresa</th>
                    <th className="px-3 py-3 font-medium">CNPJ</th>
                    <th className="px-3 py-3 font-medium">Status</th>
                    <th className="px-3 py-3 font-medium">Criada em</th>
                    <th className="px-3 py-3 text-right font-medium">Ações</th>
                  </tr>
                </thead>
                <tbody>
                  {empresas.map((empresa) => (
                    <tr key={empresa.id} className="border-b border-[var(--color-border)] last:border-0">
                      <td className="px-3 py-3 font-medium text-[var(--color-text-primary)]">{empresa.nome}</td>
                      <td className="px-3 py-3 font-mono text-xs text-[var(--color-text-secondary)]">{empresa.cnpj}</td>
                      <td className="px-3 py-3">
                        <StatusBadge variant={empresa.ativo ? "success" : "error"} dot>
                          {empresa.ativo ? "Ativa" : "Inativa"}
                        </StatusBadge>
                      </td>
                      <td className="px-3 py-3 text-[var(--color-text-secondary)]">
                        {new Date(empresa.criado_em).toLocaleDateString("pt-BR")}
                      </td>
                      <td className="px-3 py-3 text-right">
                        <Button
                          variant="outline"
                          size="sm"
                          className="h-8 gap-1"
                          onClick={() => toggleAtivo(empresa)}
                          disabled={busyId === empresa.id}
                        >
                          {empresa.ativo ? (
                            <PowerOff className="h-3.5 w-3.5" aria-hidden="true" />
                          ) : (
                            <Power className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          {empresa.ativo ? "Desativar" : "Ativar"}
                        </Button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </CardContent>
      </Card>

      {open && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div className="fixed inset-0 z-40 bg-black/40" onClick={() => setOpen(false)} />
          <div className="relative z-50 max-h-[90vh] w-full max-w-xl overflow-y-auto rounded-[var(--radius-lg)] bg-[var(--color-surface)] p-6 shadow-xl">
            <div className="mb-5 flex items-start justify-between">
              <div>
                <h2 className="text-heading text-lg font-semibold text-[var(--color-text-primary)]">Nova empresa</h2>
                <p className="text-ui mt-1 text-sm text-[var(--color-text-secondary)]">
                  A empresa e o administrador são criados juntos.
                </p>
              </div>
              <Button variant="ghost" size="icon" onClick={() => setOpen(false)} aria-label="Fechar">
                <X className="h-5 w-5" />
              </Button>
            </div>

            <form onSubmit={handleCreate} className="space-y-5">
              <fieldset className="space-y-3">
                <legend className="mb-1 flex items-center gap-2 text-sm font-semibold text-[var(--color-text-primary)]">
                  <Building2 className="h-4 w-4" aria-hidden="true" /> Empresa
                </legend>
                <Field label="Nome da empresa">
                  <input
                    required
                    maxLength={255}
                    value={nome}
                    onChange={(e) => setNome(e.target.value)}
                    className={inputClass}
                    placeholder="Ex: Restaurante Sabor"
                  />
                </Field>
                <Field label="CNPJ">
                  <input
                    required
                    value={cnpj}
                    onChange={(e) => setCnpj(e.target.value)}
                    className={`${inputClass} font-mono`}
                    placeholder="00.000.000/0000-00"
                  />
                </Field>
              </fieldset>

              <fieldset className="space-y-3 border-t border-[var(--color-border)] pt-4">
                <legend className="mb-1 flex items-center gap-2 text-sm font-semibold text-[var(--color-text-primary)]">
                  <ShieldCheck className="h-4 w-4" aria-hidden="true" /> Administrador da empresa
                </legend>
                <Field label="Nome">
                  <input
                    required
                    maxLength={255}
                    value={adminNome}
                    onChange={(e) => setAdminNome(e.target.value)}
                    className={inputClass}
                    placeholder="Nome do administrador"
                  />
                </Field>
                <Field label="E-mail">
                  <input
                    required
                    type="email"
                    value={adminEmail}
                    onChange={(e) => setAdminEmail(e.target.value)}
                    className={inputClass}
                    placeholder="admin@empresa.com"
                  />
                </Field>
                <Field label="Senha inicial" hint="Mínimo de 12 caracteres.">
                  <input
                    required
                    type="password"
                    minLength={12}
                    maxLength={72}
                    value={adminSenha}
                    onChange={(e) => setAdminSenha(e.target.value)}
                    className={inputClass}
                    placeholder="••••••••••••"
                  />
                </Field>
              </fieldset>

              {formError && (
                <p role="alert" className="flex items-center gap-2 text-sm text-[var(--color-error-text)]">
                  <AlertCircle className="h-4 w-4 shrink-0" aria-hidden="true" /> {formError}
                </p>
              )}

              <div className="flex justify-end gap-2">
                <Button type="button" variant="outline" onClick={() => setOpen(false)}>
                  Cancelar
                </Button>
                <Button type="submit" variant="brand" disabled={submitting}>
                  {submitting ? "Criando…" : "Criar empresa e admin"}
                </Button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}

function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
      <span className="font-medium text-[var(--color-text-primary)]">{label}</span>
      {children}
      {hint && <span className="text-xs text-[var(--color-text-tertiary)]">{hint}</span>}
    </label>
  );
}

function StatCard({
  label,
  value,
  icon: Icon,
  tone,
}: {
  label: string;
  value: number;
  icon: ComponentType<{ className?: string }>;
  tone?: "success" | "muted";
}) {
  const toneClass =
    tone === "success" ? "text-emerald-600" : tone === "muted" ? "text-slate-400" : "text-[var(--color-primary)]";
  return (
    <Card className="border-[var(--color-border)] bg-[var(--color-surface)]">
      <CardContent className="flex items-center gap-4 p-5">
        <div className="flex h-11 w-11 items-center justify-center rounded-lg bg-[var(--color-bg)]">
          <Icon className={`h-5 w-5 ${toneClass}`} />
        </div>
        <div>
          <p className="text-2xl font-semibold text-[var(--color-text-primary)]">{value}</p>
          <p className="text-xs text-[var(--color-text-secondary)]">{label}</p>
        </div>
      </CardContent>
    </Card>
  );
}
