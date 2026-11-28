"use client";

import { FormEvent, useState } from "react";
import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ErrorAlert, SuccessAlert } from "@/components/ui/feedback";
import { Modal } from "@/components/ui/modal";
import { createPracaAction } from "@/lib/api/lojas-actions";
import type { ApiReadError } from "@/lib/api/types";

const inputClass =
  "h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]";

export function CreatePracaForm({ lojaId }: { lojaId: string }) {
  const [open, setOpen] = useState(false);
  const [nome, setNome] = useState("");
  const [descricao, setDescricao] = useState("");
  const [cor, setCor] = useState("#4a90d9");
  const [ordem, setOrdem] = useState("0");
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
    <div className="flex flex-col items-end gap-2">
      <Button variant="brand" onClick={() => setOpen(true)}>
        <Plus className="mr-2 h-4 w-4" aria-hidden="true" />
        Cadastrar praça
      </Button>

      {success && <SuccessAlert className="max-w-xs text-xs">{success}</SuccessAlert>}

      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title="Cadastrar praça"
        description="A praça aparece no painel público e na operação da loja."
      >
        <form onSubmit={handleSubmit} className="space-y-4">
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
            Nome
            <input
              required
              maxLength={100}
              value={nome}
              onChange={(event) => setNome(event.target.value)}
              className={inputClass}
              placeholder="Nome da praça"
            />
          </label>
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
            Descrição
            <input
              maxLength={500}
              value={descricao}
              onChange={(event) => setDescricao(event.target.value)}
              className={inputClass}
              placeholder="Descrição opcional"
            />
          </label>
          <div className="grid grid-cols-2 gap-3">
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
              Cor
              <input
                type="color"
                value={cor}
                onChange={(event) => setCor(event.target.value)}
                className="h-10 w-full rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] p-1"
              />
            </label>
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
              Ordem
              <input
                type="number"
                min={0}
                step={1}
                value={ordem}
                onChange={(event) => setOrdem(event.target.value)}
                className={inputClass}
              />
            </label>
          </div>
          {error && <ErrorAlert>{error.message}</ErrorAlert>}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>
              Cancelar
            </Button>
            <Button type="submit" variant="brand" disabled={submitting}>
              {submitting ? "Salvando…" : "Criar praça"}
            </Button>
          </div>
        </form>
      </Modal>
    </div>
  );
}
