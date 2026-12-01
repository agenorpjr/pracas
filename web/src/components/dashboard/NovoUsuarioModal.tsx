"use client";

import { FormEvent, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Loader2, Monitor, Wrench, type LucideIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ErrorAlert } from "@/components/ui/feedback";
import { Modal } from "@/components/ui/modal";
import {
  createOperadorAction,
  createPainelViewerAction,
  listPracasGerenciaveisAction,
} from "@/lib/api/usuarios-actions";
import type { ApiReadError, LojaResponse, PracaResponse } from "@/lib/api/types";

const fieldClass =
  "h-10 w-full rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]";

type Papel = "OPERADOR" | "PAINEL";

const papeis: Array<{ value: Papel; label: string; description: string; icon: LucideIcon }> = [
  {
    value: "OPERADOR",
    label: "Operador",
    description: "Chama comandas nas praças autorizadas.",
    icon: Wrench,
  },
  {
    value: "PAINEL",
    label: "Painel",
    description: "Somente visualiza o painel da loja.",
    icon: Monitor,
  },
];

interface NovoUsuarioModalProps {
  onClose: () => void;
  lojas: LojaResponse[];
  onCreated: (message: string) => void;
}

// Criação de usuário em modal: o papel define os campos (operador escolhe
// praças; painel só a loja). O componente é montado apenas quando o modal abre,
// então cada abertura começa com o formulário limpo.
export function NovoUsuarioModal({ onClose, lojas, onCreated }: NovoUsuarioModalProps) {
  const router = useRouter();
  const [papel, setPapel] = useState<Papel>("OPERADOR");
  const [lojaId, setLojaId] = useState(lojas[0]?.id ?? "");
  const [pracaIds, setPracaIds] = useState<string[]>([]);
  const [pracasLoad, setPracasLoad] = useState<
    { lojaId: string; status: "success" | "error"; data?: PracaResponse[]; error?: ApiReadError }
  >();
  const [nome, setNome] = useState("");
  const [email, setEmail] = useState("");
  const [senha, setSenha] = useState("");
  const [error, setError] = useState<ApiReadError>();
  const [submitting, setSubmitting] = useState(false);

  // Praças só fazem sentido para operador; recarrega ao trocar de loja.
  useEffect(() => {
    let active = true;
    if (papel !== "OPERADOR" || !lojaId) return () => { active = false; };
    void listPracasGerenciaveisAction(lojaId)
      .then((result) => {
        if (!active) return;
        if (result.ok) setPracasLoad({ lojaId, status: "success", data: result.data });
        else setPracasLoad({ lojaId, status: "error", error: result });
      })
      .catch(() => {
        if (active) {
          setPracasLoad({
            lojaId,
            status: "error",
            error: { ok: false, error: "unavailable", message: "Não foi possível carregar as praças." },
          });
        }
      });
    return () => { active = false; };
  }, [papel, lojaId]);

  const pracas = pracasLoad?.lojaId === lojaId && pracasLoad.status === "success" ? pracasLoad.data ?? [] : [];
  const plazaError = pracasLoad?.lojaId === lojaId && pracasLoad.status === "error" ? pracasLoad.error : undefined;
  // Loading derivado: ainda não há resultado para a loja atual.
  const loadingPracas = papel === "OPERADOR" && Boolean(lojaId) && pracasLoad?.lojaId !== lojaId;

  function selectLoja(nextLojaId: string) {
    setLojaId(nextLojaId);
    setPracaIds([]);
  }

  function togglePraca(id: string) {
    setPracaIds((current) => (current.includes(id) ? current.filter((item) => item !== id) : [...current, id]));
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) return;
    setSubmitting(true);
    setError(undefined);
    try {
      const result =
        papel === "OPERADOR"
          ? await createOperadorAction({ lojaId, pracaIds, nome, email, senha })
          : await createPainelViewerAction({ lojaId, nome, email, senha });
      if (!result.ok) {
        setError(result);
        if (result.error === "unauthorized") router.replace("/");
        return;
      }
      const criado = "usuario" in result.data ? result.data.usuario : result.data;
      onCreated(
        papel === "OPERADOR"
          ? `Operador ${criado.nome} criado com acesso às praças selecionadas.`
          : `Acesso de visualização criado para ${criado.nome}.`,
      );
      router.refresh();
    } catch {
      setError({ ok: false, error: "unavailable", message: "Não foi possível cadastrar o usuário." });
    } finally {
      setSubmitting(false);
    }
  }

  const semLojas = lojas.length === 0;
  const bloqueado =
    submitting ||
    semLojas ||
    !lojaId ||
    (papel === "OPERADOR" && (loadingPracas || pracas.length === 0 || pracaIds.length === 0));

  return (
    <Modal
      open
      onClose={onClose}
      title="Novo usuário"
      description="Escolha o tipo de acesso; o escopo fica limitado à loja selecionada."
      size="lg"
    >
      {semLojas ? (
        <div className="space-y-3">
          <p className="text-sm text-[var(--color-text-secondary)]">
            Nenhuma loja no seu escopo de gestão de usuários. Cadastre uma loja antes de criar usuários.
          </p>
          <Link
            href="/dashboard"
            className="inline-flex h-9 items-center rounded-md border border-[var(--color-border)] px-3 text-sm font-medium text-[var(--color-text-primary)] hover:bg-[var(--color-bg)]"
          >
            Ir para Lojas
          </Link>
        </div>
      ) : (
        <form onSubmit={submit} className="space-y-5">
          <fieldset>
            <legend className="mb-2 text-sm font-medium text-[var(--color-text-primary)]">Tipo de acesso</legend>
            <div className="grid gap-2 sm:grid-cols-2">
              {papeis.map((item) => {
                const ativo = papel === item.value;
                return (
                  <button
                    key={item.value}
                    type="button"
                    aria-pressed={ativo}
                    onClick={() => setPapel(item.value)}
                    className={`flex items-start gap-3 rounded-md border p-3 text-left transition-colors ${
                      ativo
                        ? "border-[var(--color-btn-primary)] bg-[var(--color-btn-primary)]/10"
                        : "border-[var(--color-border)] hover:bg-[var(--color-bg)]"
                    }`}
                  >
                    <item.icon className="mt-0.5 h-4 w-4 shrink-0 text-[var(--color-text-secondary)]" aria-hidden="true" />
                    <span>
                      <span className="block text-sm font-medium text-[var(--color-text-primary)]">{item.label}</span>
                      <span className="block text-xs text-[var(--color-text-secondary)]">{item.description}</span>
                    </span>
                  </button>
                );
              })}
            </div>
          </fieldset>

          <div className="grid gap-3 sm:grid-cols-2">
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
              Nome
              <input required maxLength={255} value={nome} onChange={(event) => setNome(event.target.value)} className={fieldClass} />
            </label>
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
              E-mail
              <input required type="email" maxLength={255} value={email} onChange={(event) => setEmail(event.target.value)} className={fieldClass} />
            </label>
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
              Senha inicial
              <input
                required
                type="password"
                minLength={6}
                maxLength={72}
                autoComplete="new-password"
                value={senha}
                onChange={(event) => setSenha(event.target.value)}
                className={fieldClass}
              />
              <span className="text-xs text-[var(--color-text-tertiary)]">Mínimo de 6 caracteres (ex.: PIN de 6 dígitos).</span>
            </label>
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
              Loja
              <select required value={lojaId} onChange={(event) => selectLoja(event.target.value)} className={fieldClass}>
                {lojas.map((loja) => (
                  <option key={loja.id} value={loja.id}>
                    {loja.nome} ({loja.codigo})
                  </option>
                ))}
              </select>
            </label>
          </div>

          {papel === "OPERADOR" && (
            <fieldset>
              <legend className="text-sm font-medium text-[var(--color-text-primary)]">Praças autorizadas</legend>
              {loadingPracas ? (
                <p className="mt-2 text-sm text-[var(--color-text-secondary)]">Carregando praças…</p>
              ) : plazaError ? (
                <p role="alert" className="mt-2 text-sm text-[var(--color-error-text)]">{plazaError.message}</p>
              ) : pracas.length === 0 ? (
                <p className="mt-2 text-sm text-[var(--color-text-secondary)]">
                  Nenhuma praça ativa nesta loja. Escolha outra loja ou cadastre uma praça antes de criar o operador.
                </p>
              ) : (
                <div className="mt-2 grid gap-2 sm:grid-cols-2">
                  {pracas.map((praca) => (
                    <label
                      key={praca.id}
                      className="flex items-center gap-2 rounded-md border border-[var(--color-border)] p-3 text-sm text-[var(--color-text-primary)]"
                    >
                      <input type="checkbox" checked={pracaIds.includes(praca.id)} onChange={() => togglePraca(praca.id)} />
                      {praca.nome}
                    </label>
                  ))}
                </div>
              )}
            </fieldset>
          )}

          {error && <ErrorAlert>{error.message}</ErrorAlert>}

          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={onClose} disabled={submitting}>
              Cancelar
            </Button>
            <Button type="submit" variant="brand" disabled={bloqueado}>
              {submitting ? (
                <>
                  <Loader2 className="mr-2 h-4 w-4 animate-spin" aria-hidden="true" />
                  Criando…
                </>
              ) : (
                "Criar usuário"
              )}
            </Button>
          </div>
        </form>
      )}
    </Modal>
  );
}
