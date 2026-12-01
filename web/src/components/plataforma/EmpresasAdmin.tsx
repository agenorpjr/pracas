"use client";

import { FormEvent, useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { Building2, Eye, EyeOff, Pencil, Plus, Power, PowerOff, ShieldCheck, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { StatusBadge } from "@/components/ui/status-badge";
import { StatCard, StatGrid } from "@/components/ui/stat-card";
import { ErrorAlert, SuccessAlert } from "@/components/ui/feedback";
import { Modal } from "@/components/ui/modal";
import {
  createEmpresaComAdminAction,
  deleteEmpresaAction,
  getEmpresaAdminAction,
  updateEmpresaAction,
  updateEmpresaAdminAction,
  updateEmpresaAtivoAction,
} from "@/lib/api/empresas-actions";
import type { EmpresaAdminDetail, EmpresaResponse } from "@/lib/api/empresas";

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
  // Inativas ficam ocultas por padrão: a lista é de tenants gerenciados, e
  // empresas desativadas (inclusive resíduo de testes) só poluem a visão.
  const [mostrarInativas, setMostrarInativas] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [editingEmpresa, setEditingEmpresa] = useState<EmpresaResponse | null>(null);
  const [editNome, setEditNome] = useState("");
  const [editCnpj, setEditCnpj] = useState("");
  const [editBusy, setEditBusy] = useState(false);
  const [editError, setEditError] = useState("");
  const [editAdmin, setEditAdmin] = useState<EmpresaAdminDetail | null>(null);
  const [editAdminLoading, setEditAdminLoading] = useState(false);
  const [editAdminError, setEditAdminError] = useState("");
  const [editAdminNome, setEditAdminNome] = useState("");
  const [editAdminEmail, setEditAdminEmail] = useState("");
  const [editAdminSenha, setEditAdminSenha] = useState("");
  // Hard delete: exige digitar o nome exato da empresa para confirmar.
  const [deletingEmpresa, setDeletingEmpresa] = useState<EmpresaResponse | null>(null);
  const [deleteConfirm, setDeleteConfirm] = useState("");
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteError, setDeleteError] = useState("");

  const [nome, setNome] = useState("");
  const [cnpj, setCnpj] = useState("");
  const [adminNome, setAdminNome] = useState("");
  const [adminEmail, setAdminEmail] = useState("");
  const [adminSenha, setAdminSenha] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState("");

  const ativas = empresas.filter((e) => e.ativo).length;
  const inativas = empresas.length - ativas;
  const visiveis = mostrarInativas ? empresas : empresas.filter((e) => e.ativo);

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

  function startEdit(empresa: EmpresaResponse) {
    setEditingEmpresa(empresa);
    setEditNome(empresa.nome);
    setEditCnpj(empresa.cnpj);
    setEditError("");
    setEditAdmin(null);
    setEditAdminError("");
    setEditAdminNome("");
    setEditAdminEmail("");
    setEditAdminSenha("");
    setEditAdminLoading(true);
    void getEmpresaAdminAction(empresa.id)
      .then((result) => {
        if (!result.ok) {
          setEditAdminError(result.message);
          return;
        }
        setEditAdmin(result.data);
        setEditAdminNome(result.data.nome);
        setEditAdminEmail(result.data.email);
      })
      .catch(() => setEditAdminError("Não foi possível carregar o administrador."))
      .finally(() => setEditAdminLoading(false));
  }

  async function handleSaveEdit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!editingEmpresa || editBusy) return;
    setEditBusy(true);
    setEditError("");
    try {
      const result = await updateEmpresaAction(editingEmpresa.id, { nome: editNome, cnpj: editCnpj });
      if (!result.ok) {
        setEditError(result.message);
        return;
      }
      setEmpresas((current) =>
        current
          .map((e) => (e.id === result.data.id ? result.data : e))
          .sort((a, b) => a.nome.localeCompare(b.nome)),
      );

      // Administrador da empresa (quando carregado): envia só o que mudou.
      if (editAdmin) {
        const adminInput: { nome?: string; email?: string; senha?: string } = {};
        if (editAdminNome.trim() && editAdminNome.trim() !== editAdmin.nome) adminInput.nome = editAdminNome.trim();
        if (editAdminEmail.trim() && editAdminEmail.trim() !== editAdmin.email) adminInput.email = editAdminEmail.trim();
        if (editAdminSenha) adminInput.senha = editAdminSenha;
        if (Object.keys(adminInput).length > 0) {
          const adminResult = await updateEmpresaAdminAction(editingEmpresa.id, adminInput);
          if (!adminResult.ok) {
            setEditError(adminResult.message);
            return;
          }
        }
      }

      setSuccess(`Empresa "${result.data.nome}" atualizada.`);
      setEditingEmpresa(null);
      router.refresh();
    } catch {
      setEditError("Não foi possível atualizar a empresa.");
    } finally {
      setEditBusy(false);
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
      setSuccess(
        result.data.ativo
          ? `Empresa "${result.data.nome}" ativada.`
          : `Empresa "${result.data.nome}" desativada. Ative "Mostrar inativas" para vê-la na lista.`,
      );
    } catch {
      setError({ error: "unavailable", message: "Não foi possível atualizar a empresa." });
    } finally {
      setBusyId(null);
    }
  }

  function startDelete(empresa: EmpresaResponse) {
    setDeletingEmpresa(empresa);
    setDeleteConfirm("");
    setDeleteError("");
  }

  async function handleDelete(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!deletingEmpresa || deleteBusy) return;
    if (deleteConfirm.trim() !== deletingEmpresa.nome) {
      setDeleteError("Digite o nome exato da empresa para confirmar.");
      return;
    }
    setDeleteBusy(true);
    setDeleteError("");
    try {
      const result = await deleteEmpresaAction(deletingEmpresa.id);
      if (!result.ok) {
        setDeleteError(result.message);
        return;
      }
      setEmpresas((current) => current.filter((e) => e.id !== deletingEmpresa.id));
      setSuccess(`Empresa "${deletingEmpresa.nome}" excluída definitivamente.`);
      setDeletingEmpresa(null);
      router.refresh();
    } catch {
      setDeleteError("Não foi possível excluir a empresa.");
    } finally {
      setDeleteBusy(false);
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

      <StatGrid>
        <StatCard label="Empresas" value={empresas.length} icon={Building2} />
        <StatCard label="Ativas" value={ativas} icon={ShieldCheck} tone="success" />
        <StatCard label="Inativas" value={inativas} icon={PowerOff} tone="muted" />
      </StatGrid>

      {success && <SuccessAlert>{success}</SuccessAlert>}
      {error && <ErrorAlert>{error.message}</ErrorAlert>}

      <Card className="border-[var(--color-border)] bg-[var(--color-surface)]">
        <CardHeader className="pb-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <CardTitle className="text-heading text-lg font-semibold text-[var(--color-text-primary)]">
              Empresas cadastradas
            </CardTitle>
            <Button
              type="button"
              variant={mostrarInativas ? "brand" : "outline"}
              size="sm"
              className="h-8 gap-1"
              aria-pressed={mostrarInativas}
              onClick={() => setMostrarInativas((current) => !current)}
            >
              {mostrarInativas ? (
                <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
              ) : (
                <Eye className="h-3.5 w-3.5" aria-hidden="true" />
              )}
              {mostrarInativas ? "Ocultar inativas" : `Mostrar inativas (${inativas})`}
            </Button>
          </div>
        </CardHeader>
        <CardContent className="pt-0">
          {empresas.length === 0 ? (
            <div className="py-12 text-center">
              <Building2 className="mx-auto mb-3 h-12 w-12 text-[var(--color-text-tertiary)]" aria-hidden="true" />
              <p className="text-[var(--color-text-secondary)]">Nenhuma empresa cadastrada ainda.</p>
              <p className="mt-1 text-xs text-[var(--color-text-tertiary)]">Clique em “Nova empresa” para começar.</p>
            </div>
          ) : visiveis.length === 0 ? (
            <div className="py-12 text-center">
              <PowerOff className="mx-auto mb-3 h-12 w-12 text-[var(--color-text-tertiary)]" aria-hidden="true" />
              <p className="text-[var(--color-text-secondary)]">Nenhuma empresa ativa.</p>
              <p className="mt-1 text-xs text-[var(--color-text-tertiary)]">
                Use “Mostrar inativas” para ver as empresas desativadas.
              </p>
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
                  {visiveis.map((empresa) => (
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
                        <div className="flex justify-end gap-2">
                          <Button
                            variant="outline"
                            size="sm"
                            className="h-8 gap-1"
                            onClick={() => startEdit(empresa)}
                            disabled={busyId === empresa.id}
                          >
                            <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                            Editar
                          </Button>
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
                          <Button
                            variant="dangerGhost"
                            size="sm"
                            className="h-8 gap-1"
                            onClick={() => startDelete(empresa)}
                            disabled={busyId === empresa.id}
                          >
                            <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                            Excluir
                          </Button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </CardContent>
      </Card>

      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title="Nova empresa"
        description="A empresa e o administrador são criados juntos."
        size="lg"
      >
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
            <Field label="Senha inicial" hint="Mínimo de 6 caracteres (ex.: PIN de 6 dígitos).">
              <input
                required
                type="password"
                minLength={6}
                maxLength={72}
                value={adminSenha}
                onChange={(e) => setAdminSenha(e.target.value)}
                className={inputClass}
                placeholder="••••••••••••"
              />
            </Field>
          </fieldset>

          {formError && <ErrorAlert>{formError}</ErrorAlert>}

          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>
              Cancelar
            </Button>
            <Button type="submit" variant="brand" disabled={submitting}>
              {submitting ? "Criando…" : "Criar empresa e admin"}
            </Button>
          </div>
        </form>
      </Modal>

      <Modal
        open={Boolean(editingEmpresa)}
        onClose={() => setEditingEmpresa(null)}
        title="Editar empresa"
        description="Atualize o nome e o CNPJ da empresa."
      >
        <form onSubmit={handleSaveEdit} className="space-y-4">
          <Field label="Nome da empresa">
            <input
              required
              maxLength={255}
              value={editNome}
              onChange={(e) => setEditNome(e.target.value)}
              className={inputClass}
            />
          </Field>
          <Field label="CNPJ">
            <input
              required
              value={editCnpj}
              onChange={(e) => setEditCnpj(e.target.value)}
              className={`${inputClass} font-mono`}
              placeholder="00.000.000/0000-00"
            />
          </Field>

          <fieldset className="space-y-3 border-t border-[var(--color-border)] pt-4">
            <legend className="mb-1 flex items-center gap-2 text-sm font-semibold text-[var(--color-text-primary)]">
              <ShieldCheck className="h-4 w-4" aria-hidden="true" /> Administrador da empresa
            </legend>
            {editAdminLoading ? (
              <p className="text-sm text-[var(--color-text-secondary)]">Carregando administrador…</p>
            ) : editAdminError ? (
              <p className="text-sm text-[var(--color-text-tertiary)]">{editAdminError}</p>
            ) : editAdmin ? (
              <>
                <Field label="Nome">
                  <input
                    required
                    maxLength={255}
                    value={editAdminNome}
                    onChange={(e) => setEditAdminNome(e.target.value)}
                    className={inputClass}
                  />
                </Field>
                <Field label="E-mail">
                  <input
                    required
                    type="email"
                    maxLength={255}
                    value={editAdminEmail}
                    onChange={(e) => setEditAdminEmail(e.target.value)}
                    className={inputClass}
                  />
                </Field>
                <Field label="Nova senha (opcional)" hint="Mínimo de 6 caracteres. Deixe em branco para manter.">
                  <input
                    type="password"
                    minLength={6}
                    maxLength={72}
                    autoComplete="new-password"
                    value={editAdminSenha}
                    onChange={(e) => setEditAdminSenha(e.target.value)}
                    className={inputClass}
                    placeholder="••••••••••••"
                  />
                </Field>
              </>
            ) : (
              <p className="text-sm text-[var(--color-text-secondary)]">Nenhum administrador encontrado para esta empresa.</p>
            )}
          </fieldset>

          {editError && <ErrorAlert>{editError}</ErrorAlert>}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => setEditingEmpresa(null)}>
              Cancelar
            </Button>
            <Button type="submit" variant="brand" disabled={editBusy}>
              {editBusy ? "Salvando…" : "Salvar"}
            </Button>
          </div>
        </form>
      </Modal>

      <Modal
        open={Boolean(deletingEmpresa)}
        onClose={() => setDeletingEmpresa(null)}
        title="Excluir empresa"
        description="Ação permanente: remove lojas, praças, comandas, usuários e sessões da empresa."
      >
        <form onSubmit={handleDelete} className="space-y-4">
          <p className="text-sm text-[var(--color-text-secondary)]">
            Para confirmar, digite o nome{" "}
            <strong className="text-[var(--color-text-primary)]">{deletingEmpresa?.nome}</strong>.
          </p>
          <Field label="Nome da empresa">
            <input
              required
              value={deleteConfirm}
              onChange={(e) => setDeleteConfirm(e.target.value)}
              className={inputClass}
              autoComplete="off"
            />
          </Field>
          {deleteError && <ErrorAlert>{deleteError}</ErrorAlert>}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => setDeletingEmpresa(null)} disabled={deleteBusy}>
              Cancelar
            </Button>
            <Button
              type="submit"
              variant="destructive"
              disabled={deleteBusy || deleteConfirm.trim() !== (deletingEmpresa?.nome ?? "")}
            >
              {deleteBusy ? "Excluindo…" : "Excluir definitivamente"}
            </Button>
          </div>
        </form>
      </Modal>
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
