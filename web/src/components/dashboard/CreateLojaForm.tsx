"use client";

import { FormEvent, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ErrorAlert, SuccessAlert } from "@/components/ui/feedback";
import { Modal } from "@/components/ui/modal";
import { createLojaAction } from "@/lib/api/lojas-actions";
import type { ApiReadError } from "@/lib/api/types";

const inputClass =
  "h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]";

export function CreateLojaForm({ initialOpen = false }: { initialOpen?: boolean }) {
  const router = useRouter();
  const [open, setOpen] = useState(initialOpen);

  // O estado vazio de /dashboard aponta para /dashboard?nova=1; a página
  // remonta este formulário com initialOpen=true e limpamos a query da URL.
  useEffect(() => {
    if (initialOpen) {
      window.history.replaceState(null, "", "/dashboard");
    }
  }, [initialOpen]);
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
    <div className="flex flex-col items-end gap-2">
      <Button variant="brand" onClick={() => setOpen(true)}>
        <Plus className="mr-2 h-4 w-4" aria-hidden="true" />
        Cadastrar loja
      </Button>

      {success && <SuccessAlert className="max-w-xs text-xs">{success}</SuccessAlert>}

      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title="Cadastrar loja"
        description="A loja fica vinculada à sua empresa e pode receber praças de atendimento."
      >
        <form onSubmit={handleSubmit} className="space-y-4">
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
            Nome
            <input
              required
              maxLength={255}
              value={nome}
              onChange={(event) => setNome(event.target.value)}
              className={inputClass}
              placeholder="Nome da loja"
            />
          </label>
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
            Código
            <input
              required
              maxLength={50}
              value={codigo}
              onChange={(event) => setCodigo(event.target.value)}
              className={`${inputClass} font-mono`}
              placeholder="Ex: LOJA01"
            />
          </label>
          {error && <ErrorAlert>{error.message}</ErrorAlert>}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>
              Cancelar
            </Button>
            <Button type="submit" variant="brand" disabled={submitting}>
              {submitting ? "Salvando…" : "Criar loja"}
            </Button>
          </div>
        </form>
      </Modal>
    </div>
  );
}
