"use client";

import { FormEvent, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { AlertCircle, Loader2, Users } from "lucide-react";
import { Button } from "@/components/ui/button";
import { StatusBadge } from "@/components/ui/status-badge";
import { EmptyState } from "@/components/ui/empty-state";
import { createOperadorAction, listPracasGerenciaveisAction, setUsuarioAtivoAction, updateUsuarioAction } from "@/lib/api/usuarios-actions";
import type { ApiReadError, LojaResponse, PracaResponse, UsuarioResponse } from "@/lib/api/types";

export function OperadoresAdmin({ lojas, usuarios, usuarioAtualId }: { lojas: LojaResponse[]; usuarios: UsuarioResponse[]; usuarioAtualId: string }) {
  const router = useRouter();
  const [lojaId, setLojaId] = useState(lojas[0]?.id ?? "");
  const [pracaIds, setPracaIds] = useState<string[]>([]);
  const [pracaReload, setPracaReload] = useState(0);
  const [plazaLoad, setPlazaLoad] = useState<{ lojaId: string; status: "loading" | "success" | "error"; data?: PracaResponse[]; error?: ApiReadError }>();
  const [nome, setNome] = useState("");
  const [email, setEmail] = useState("");
  const [senha, setSenha] = useState("");
  const [error, setError] = useState<ApiReadError>();
  const [notice, setNotice] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [editingUser, setEditingUser] = useState<{ id: string; nome: string; email: string }>();
  const [editPassword, setEditPassword] = useState("");
  const [userActionId, setUserActionId] = useState<string>();
  const [userActionError, setUserActionError] = useState<ApiReadError>();
  const [userActionNotice, setUserActionNotice] = useState("");

  useEffect(() => {
    let active = true;
    if (!lojaId) return () => { active = false; };
    void listPracasGerenciaveisAction(lojaId).then((result) => {
      if (!active) return;
      setPracaIds([]);
      if (result.ok) setPlazaLoad({ lojaId, status: "success", data: result.data });
      else setPlazaLoad({ lojaId, status: "error", error: result });
    }).catch(() => {
      if (active) setPlazaLoad({ lojaId, status: "error", error: { ok: false, error: "unavailable", message: "Não foi possível carregar as praças." } });
    });
    return () => { active = false; };
  }, [lojaId, pracaReload]);

  const pracas = plazaLoad?.lojaId === lojaId && plazaLoad.status === "success" ? plazaLoad.data ?? [] : [];
  const plazaError = plazaLoad?.lojaId === lojaId && plazaLoad.status === "error" ? plazaLoad.error : undefined;
  const loadingPracas = Boolean(lojaId) && (plazaLoad?.lojaId !== lojaId || plazaLoad.status === "loading");

  function selectLoja(nextLojaId: string) {
    setLojaId(nextLojaId);
    setPracaIds([]);
    setPlazaLoad({ lojaId: nextLojaId, status: "loading" });
  }

  function retryPracas() {
    setPlazaLoad({ lojaId, status: "loading" });
    setPracaReload((current) => current + 1);
  }

  function togglePraca(id: string) {
    setPracaIds((current) => current.includes(id) ? current.filter((item) => item !== id) : [...current, id]);
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) return;
    setSubmitting(true);
    setError(undefined);
    setNotice("");
    try {
      const result = await createOperadorAction({ lojaId, pracaIds, nome, email, senha });
      if (!result.ok) {
        setError(result);
        if (result.error === "unauthorized") router.replace("/");
        return;
      }
      setNome("");
      setEmail("");
      setSenha("");
      setPracaIds([]);
      setNotice(`Operador ${result.data.usuario.nome} criado com acesso às praças selecionadas.`);
      router.refresh();
    } catch {
      setError({ ok: false, error: "unavailable", message: "Não foi possível cadastrar o operador." });
    } finally {
      setSubmitting(false);
    }
  }

  async function updateUser(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!editingUser || userActionId) return;
    setUserActionId(editingUser.id);
    setUserActionError(undefined);
    setUserActionNotice("");
    try {
      const result = await updateUsuarioAction(editingUser.id, {
        nome: editingUser.nome,
        email: editingUser.email,
        ...(editPassword ? { senha: editPassword } : {}),
      });
      if (!result.ok) {
        setUserActionError(result);
        if (result.error === "unauthorized") router.replace("/");
        return;
      }
      setEditingUser(undefined);
      setEditPassword("");
      setUserActionNotice(`Usuário ${result.data.nome} atualizado.`);
      router.refresh();
    } catch {
      setUserActionError({ ok: false, error: "unavailable", message: "Não foi possível atualizar o usuário." });
    } finally {
      setUserActionId(undefined);
    }
  }

  async function changeUserStatus(usuarioId: string, ativo: boolean) {
    if (userActionId || (!ativo && !window.confirm("Desativar este usuário? A conta será preservada e poderá ser reativada depois."))) return;
    setUserActionId(usuarioId);
    setUserActionError(undefined);
    setUserActionNotice("");
    try {
      const result = await setUsuarioAtivoAction(usuarioId, ativo);
      if (!result.ok) {
        setUserActionError(result);
        if (result.error === "unauthorized") router.replace("/");
        return;
      }
      setUserActionNotice(`Usuário ${result.data.nome} ${ativo ? "reativado" : "desativado"}.`);
      router.refresh();
    } catch {
      setUserActionError({ ok: false, error: "unavailable", message: `Não foi possível ${ativo ? "reativar" : "desativar"} o usuário.` });
    } finally {
      setUserActionId(undefined);
    }
  }

  return <div className="space-y-6">
    <section className="rounded-xl border border-[var(--color-border)] p-5">
      <h2 className="text-heading text-lg font-semibold text-[var(--color-text-primary)]">Cadastrar operador</h2>
      <p className="mt-1 text-sm text-[var(--color-text-secondary)]">O acesso será limitado à loja e às praças escolhidas, com a permissão de operação.</p>
      {lojas.length === 0 ? <p className="mt-4 text-sm text-[var(--color-text-secondary)]">Você não tem lojas no seu escopo de gestão de usuários.</p> : <form onSubmit={submit} className="mt-4 space-y-4">
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Nome<input required maxLength={255} value={nome} onChange={(event) => setNome(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" /></label>
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Email<input required type="email" maxLength={255} value={email} onChange={(event) => setEmail(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" /></label>
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Senha inicial<input required type="password" minLength={12} maxLength={72} autoComplete="new-password" value={senha} onChange={(event) => setSenha(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" /></label>
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Loja<select value={lojaId} onChange={(event) => selectLoja(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]">{lojas.map((loja) => <option key={loja.id} value={loja.id}>{loja.nome} ({loja.codigo})</option>)}</select></label>
        </div>
        <fieldset>
          <legend className="text-sm font-medium text-[var(--color-text-primary)]">Praças autorizadas</legend>
          {loadingPracas ? <p className="mt-2 text-sm text-[var(--color-text-secondary)]">Carregando praças…</p> : plazaError ? <div className="mt-2 flex flex-wrap items-center gap-3"><p role="alert" className="text-sm text-[var(--color-error-text)]">{plazaError.message}</p><Button type="button" size="sm" variant="outline" onClick={retryPracas}>Tentar novamente</Button></div> : pracas.length === 0 ? <p className="mt-2 text-sm text-[var(--color-text-secondary)]">Cadastre uma praça ativa nesta loja antes de criar o operador.</p> : <div className="mt-2 grid gap-2 sm:grid-cols-2">{pracas.map((praca) => <label key={praca.id} className="flex items-center gap-2 rounded-md border border-[var(--color-border)] p-3 text-sm text-[var(--color-text-primary)]"><input type="checkbox" checked={pracaIds.includes(praca.id)} onChange={() => togglePraca(praca.id)} />{praca.nome}</label>)}</div>}
        </fieldset>
        <Button type="submit" disabled={submitting || loadingPracas || pracas.length === 0 || pracaIds.length === 0}>{submitting ? <><Loader2 className="mr-2 h-4 w-4 animate-spin" aria-hidden="true" />Criando…</> : "Criar operador"}</Button>
      </form>}
      {error && <p role="alert" className="mt-3 flex items-center gap-2 text-sm text-[var(--color-error-text)]"><AlertCircle className="h-4 w-4" aria-hidden="true" />{error.message}</p>}
      {notice && <p role="status" className="mt-3 text-sm text-[var(--color-success-text)]">{notice}</p>}
    </section>

    <section className="rounded-xl border border-[var(--color-border)] p-5">
      <h2 className="text-heading text-lg font-semibold text-[var(--color-text-primary)]">Usuários da empresa</h2>
      {userActionError && <p role="alert" className="mt-3 text-sm text-[var(--color-error-text)]">{userActionError.message}</p>}
      {userActionNotice && <p role="status" className="mt-3 text-sm text-[var(--color-success-text)]">{userActionNotice}</p>}
      {usuarios.length === 0 ? <EmptyState icon={Users} title="Nenhum usuário" description="Nenhum usuário encontrado." /> : <>
        {/* Desktop list */}
        <ul className="hidden md:block mt-3 divide-y divide-[var(--color-border)]">{usuarios.map((usuario) => <li key={usuario.id} className="py-3">
          {editingUser?.id === usuario.id ? <form onSubmit={updateUser} className="grid gap-3 sm:grid-cols-2">
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Nome<input required maxLength={255} value={editingUser.nome} onChange={(event) => setEditingUser({ ...editingUser, nome: event.target.value })} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" /></label>
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Email<input required type="email" maxLength={255} value={editingUser.email} onChange={(event) => setEditingUser({ ...editingUser, email: event.target.value })} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" /></label>
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Nova senha (opcional)<input type="password" minLength={12} maxLength={72} autoComplete="new-password" value={editPassword} onChange={(event) => setEditPassword(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" /><span className="text-xs">Deixe em branco para manter a senha atual.</span></label>
            <div className="flex items-end gap-2"><Button type="submit" size="sm" disabled={Boolean(userActionId)}>{userActionId === usuario.id ? <><Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />Salvando…</> : "Salvar"}</Button><Button type="button" size="sm" variant="outline" disabled={Boolean(userActionId)} onClick={() => { setEditingUser(undefined); setEditPassword(""); }}>Cancelar</Button></div>
          </form> : <div className="flex flex-wrap items-center justify-between gap-3"><div><p className="font-medium text-[var(--color-text-primary)]">{usuario.nome}</p><p className="text-sm text-[var(--color-text-secondary)]">{usuario.email}</p></div><div className="flex items-center gap-2"><StatusBadge variant={usuario.ativo ? "success" : "error"} dot>{usuario.ativo ? "Ativo" : "Inativo"}</StatusBadge><Button type="button" size="sm" variant="outline" disabled={Boolean(userActionId)} onClick={() => { setUserActionError(undefined); setEditingUser({ id: usuario.id, nome: usuario.nome, email: usuario.email }); setEditPassword(""); }}>Editar</Button>{usuario.id !== usuarioAtualId && <Button type="button" size="sm" variant="outline" disabled={Boolean(userActionId)} onClick={() => void changeUserStatus(usuario.id, !usuario.ativo)}>{userActionId === usuario.id ? <><Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />{usuario.ativo ? "Desativando…" : "Reativando…"}</> : usuario.ativo ? "Desativar" : "Reativar"}</Button>}</div></div>}
        </li>)}</ul>

        {/* Mobile cards */}
        <div className="md:hidden mt-3 space-y-3">{usuarios.map((usuario) => <div key={usuario.id} className="border border-[var(--color-border)] rounded-[var(--radius)] p-4 space-y-3">
          {editingUser?.id === usuario.id ? <form onSubmit={updateUser} className="space-y-3">
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Nome<input required maxLength={255} value={editingUser.nome} onChange={(event) => setEditingUser({ ...editingUser, nome: event.target.value })} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" /></label>
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Email<input required type="email" maxLength={255} value={editingUser.email} onChange={(event) => setEditingUser({ ...editingUser, email: event.target.value })} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" /></label>
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Nova senha (opcional)<input type="password" minLength={12} maxLength={72} autoComplete="new-password" value={editPassword} onChange={(event) => setEditPassword(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" /></label>
            <div className="flex gap-2"><Button type="submit" size="sm" className="flex-1" disabled={Boolean(userActionId)}>{userActionId === usuario.id ? "Salvando…" : "Salvar"}</Button><Button type="button" size="sm" variant="outline" disabled={Boolean(userActionId)} onClick={() => { setEditingUser(undefined); setEditPassword(""); }}>Cancelar</Button></div>
          </form> : <>
            <div className="flex items-start justify-between gap-2">
              <div><p className="font-medium text-[var(--color-text-primary)]">{usuario.nome}</p><p className="text-sm text-[var(--color-text-secondary)]">{usuario.email}</p></div>
              <StatusBadge variant={usuario.ativo ? "success" : "error"} dot>{usuario.ativo ? "Ativo" : "Inativo"}</StatusBadge>
            </div>
            <div className="flex gap-2">
              <Button type="button" size="sm" variant="outline" className="flex-1" disabled={Boolean(userActionId)} onClick={() => { setUserActionError(undefined); setEditingUser({ id: usuario.id, nome: usuario.nome, email: usuario.email }); setEditPassword(""); }}>Editar</Button>
              {usuario.id !== usuarioAtualId && <Button type="button" size="sm" variant="outline" className="flex-1" disabled={Boolean(userActionId)} onClick={() => void changeUserStatus(usuario.id, !usuario.ativo)}>{usuario.ativo ? "Desativar" : "Reativar"}</Button>}
            </div>
          </>}
        </div>)}</div>
      </>}
    </section>
  </div>;
}
