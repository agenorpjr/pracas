"use client";

import { FormEvent, useState } from "react";
import { useRouter } from "next/navigation";
import { Plus, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { createPracaAction } from "@/lib/api/lojas-actions";
import type { ApiReadError } from "@/lib/api/types";

export function CreatePracaForm({ lojaId }: { lojaId: string }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [nome, setNome] = useState("");
  const [descricao, setDescricao] = useState("");
  const [cor, setCor] = useState("#4a90d9");
  const [ordem, setOrdem] = useState("0");
  const [error, setError] = useState<ApiReadError>();
  const [success, setSuccess] = useState("");
  const [submitting, setSubmitting] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) return;
    setSubmitting(true);
    setError(undefined);
    setSuccess("");
    try {
      const result = await createPracaAction(lojaId, { nome, descricao, cor, ordem_exibicao: Number(ordem) });
      if (!result.ok) {
        setError(result);
        return;
      }
      setNome("");
      setDescricao("");
      setSuccess(`Praça ${result.data.nome} criada.`);
      setOpen(false);
      window.location.reload();
    } catch {
      setError({ ok: false, error: "unavailable", message: "Não foi possível criar a praça." });
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <>
      <Button variant="brand" className="mb-4" onClick={() => setOpen(true)}>
        <Plus className="mr-2 h-4 w-4" aria-hidden="true" />
        Cadastrar praça
      </Button>

      {open && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div className="fixed inset-0 bg-black/40" onClick={() => setOpen(false)} />
          <div className="relative w-full max-w-lg bg-[var(--color-surface)] rounded-[var(--radius-lg)] shadow-xl p-6">
            <div className="flex items-center justify-between mb-4">
              <h2 className="text-heading font-semibold text-lg text-[var(--color-text-primary)]">Cadastrar praça</h2>
              <Button variant="ghost" size="icon" onClick={() => setOpen(false)} aria-label="Fechar">
                <X className="h-5 w-5" />
              </Button>
            </div>
            <form onSubmit={submit} className="space-y-4">
              <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
                Nome
                <input required maxLength={100} value={nome} onChange={(event) => setNome(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" placeholder="Nome da praça" />
              </label>
              <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
                Descrição
                <input maxLength={500} value={descricao} onChange={(event) => setDescricao(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" placeholder="Descrição opcional" />
              </label>
              <div className="grid grid-cols-2 gap-3">
                <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
                  Cor
                  <input type="color" value={cor} onChange={(event) => setCor(event.target.value)} className="h-10 w-full rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] p-1" />
                </label>
                <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
                  Ordem
                  <input type="number" min={0} step={1} value={ordem} onChange={(event) => setOrdem(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" />
                </label>
              </div>
              {error && <p role="alert" className="text-sm text-[var(--color-error-text)]">{error.message}</p>}
              <div className="flex justify-end gap-2">
                <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancelar</Button>
                <Button type="submit" variant="brand" disabled={submitting}>{submitting ? "Salvando…" : "Criar praça"}</Button>
              </div>
            </form>
          </div>
        </div>
      )}

      {success && <p role="status" className="mb-4 text-sm text-[var(--color-success-text)]">{success}</p>}
    </>
  );
}
