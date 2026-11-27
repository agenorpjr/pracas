"use client";

import { FormEvent, useState } from "react";
import { useRouter } from "next/navigation";
import { AlertCircle, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { createPainelViewerAction } from "@/lib/api/usuarios-actions";
import type { ApiReadError, LojaResponse } from "@/lib/api/types";

export function PainelViewerAdmin({ lojas }: { lojas: LojaResponse[] }) {
  const router = useRouter();
  const [lojaId, setLojaId] = useState(lojas[0]?.id ?? "");
  const [nome, setNome] = useState("");
  const [email, setEmail] = useState("");
  const [senha, setSenha] = useState("");
  const [error, setError] = useState<ApiReadError>();
  const [notice, setNotice] = useState("");
  const [submitting, setSubmitting] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) return;
    setSubmitting(true);
    setError(undefined);
    setNotice("");
    try {
      const result = await createPainelViewerAction({ lojaId, nome, email, senha });
      if (!result.ok) {
        setError(result);
        if (result.error === "unauthorized") router.replace("/");
        return;
      }
      setNome("");
      setEmail("");
      setSenha("");
      setNotice(`Acesso de visualização criado para ${result.data.nome}.`);
      router.refresh();
    } catch {
      setError({ ok: false, error: "unavailable", message: "Não foi possível criar o acesso de visualização." });
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <section className="rounded-xl border border-[var(--color-border)] p-5">
      <h2 className="text-heading text-lg font-semibold text-[var(--color-text-primary)]">Acesso somente para visualizar o painel</h2>
      <p className="mt-1 text-sm text-[var(--color-text-secondary)]">A conta fica vinculada à loja selecionada e não recebe permissões de operação ou administração.</p>
      {lojas.length === 0 ? (
        <p className="mt-4 text-sm text-[var(--color-text-secondary)]">Você não tem lojas no seu escopo de gestão de usuários.</p>
      ) : (
        <form onSubmit={submit} className="mt-4 space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Nome<input required maxLength={255} value={nome} onChange={(event) => setNome(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" /></label>
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Email<input required type="email" maxLength={255} value={email} onChange={(event) => setEmail(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" /></label>
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Senha inicial<input required type="password" minLength={12} maxLength={72} autoComplete="new-password" value={senha} onChange={(event) => setSenha(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" /></label>
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">Loja<select required value={lojaId} onChange={(event) => setLojaId(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]">{lojas.map((loja) => <option key={loja.id} value={loja.id}>{loja.nome} ({loja.codigo})</option>)}</select></label>
          </div>
          <Button type="submit" disabled={submitting || !lojaId}>{submitting ? <><Loader2 className="mr-2 h-4 w-4 animate-spin" aria-hidden="true" />Criando…</> : "Criar acesso de visualização"}</Button>
        </form>
      )}
      {error && <p role="alert" className="mt-3 flex items-center gap-2 text-sm text-[var(--color-error-text)]"><AlertCircle className="h-4 w-4" aria-hidden="true" />{error.message}</p>}
      {notice && <p role="status" className="mt-3 text-sm text-[var(--color-success-text)]">{notice}</p>}
    </section>
  );
}
