"use client";

import { FormEvent, useState } from "react";
import { useRouter } from "next/navigation";
import { Plus, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { createLojaAction } from "@/lib/api/lojas-actions";
import type { ApiReadError } from "@/lib/api/types";

export function CreateLojaForm() {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [nome, setNome] = useState("");
  const [codigo, setCodigo] = useState("");
  const [error, setError] = useState<ApiReadError>();
  const [success, setSuccess] = useState("");
  const [submitting, setSubmitting] = useState(false);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) return;
    setSubmitting(true);
    setError(undefined);
    setSuccess("");
    try {
      const result = await createLojaAction({ nome, codigo });
      if (!result.ok) {
        setError(result);
        return;
      }
      setNome("");
      setCodigo("");
      setSuccess(`Loja ${result.data.nome} criada.`);
      setOpen(false);
      router.refresh();
    } catch {
      setError({ ok: false, error: "unavailable", message: "Não foi possível criar a loja." });
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <>
      <Button variant="brand" className="mb-4" onClick={() => setOpen(true)}>
        <Plus className="mr-2 h-4 w-4" aria-hidden="true" />
        Cadastrar loja
      </Button>

      {open && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div className="fixed inset-0 bg-black/40 z-40" onClick={() => setOpen(false)} />
          <div className="relative z-50 w-full max-w-lg bg-[var(--color-surface)] rounded-[var(--radius-lg)] shadow-xl p-6">
            <div className="flex items-center justify-between mb-4">
              <h2 className="text-heading font-semibold text-lg text-[var(--color-text-primary)]">Cadastrar loja</h2>
              <Button variant="ghost" size="icon" onClick={() => setOpen(false)} aria-label="Fechar">
                <X className="h-5 w-5" />
              </Button>
            </div>
            <form onSubmit={handleSubmit} className="space-y-4">
              <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
                Nome
                <input required maxLength={255} value={nome} onChange={(event) => setNome(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]" placeholder="Nome da loja" />
              </label>
              <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
                Código
                <input required maxLength={50} value={codigo} onChange={(event) => setCodigo(event.target.value)} className="h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 font-mono text-[var(--color-text-primary)]" placeholder="Ex: LOJA01" />
              </label>
              {error && <p role="alert" className="text-sm text-[var(--color-error-text)]">{error.message}</p>}
              <div className="flex justify-end gap-2">
                <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancelar</Button>
                <Button type="submit" variant="brand" disabled={submitting}>{submitting ? "Salvando…" : "Criar loja"}</Button>
              </div>
            </form>
          </div>
        </div>
      )}

      {success && <p role="status" className="mb-4 text-sm text-[var(--color-success-text)]">{success}</p>}
    </>
  );
}
