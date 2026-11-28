"use client";

import { useCallback, useRef, useState } from "react";
import { ChevronLeft, ChevronRight, Loader2, RefreshCw, MapPin, Edit2, Trash2, Power, PowerOff } from "lucide-react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { SkeletonTable, SkeletonCards } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { StatusBadge } from "@/components/ui/status-badge";
import { StatCard, StatGrid } from "@/components/ui/stat-card";
import { ErrorAlert } from "@/components/ui/feedback";
import { Modal } from "@/components/ui/modal";
import { listPracasAction, deletePracaAction, updatePracaAction } from "@/lib/api/lojas-actions";
import type { ApiReadError, ListPracasParams, PracaResponse } from "@/lib/api/types";

const DEFAULT_LIMIT = 50;

const inputClass =
  "h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]";

interface PracasListProps {
  lojaId: string;
  initialData: PracaResponse[];
  initialParams: ListPracasParams;
  initialError?: ApiReadError;
}

function canRetry(error?: ApiReadError): boolean {
  return Boolean(
    error &&
      (error.error === "unavailable" ||
        error.error === "server_error" ||
        error.error === "timeout" ||
        error.error === "invalid_response"),
  );
}

function errorMessage(error: ApiReadError): string {
  switch (error.error) {
    case "forbidden":
      return "Você não tem permissão para consultar as praças desta loja.";
    case "not_found":
      return "Loja não encontrada ou sem acesso para consultar as praças.";
    case "bad_request":
      return "O identificador da loja é inválido.";
    case "conflict":
      return "Os dados mudaram. Atualize a página e tente novamente.";
    case "invalid_response":
      return "O servidor retornou uma resposta inválida.";
    case "timeout":
    case "server_error":
    case "unavailable":
      return error.message;
    case "unauthorized":
      return "Sua sessão expirou. Faça login novamente.";
  }
}

export function PracasList({ lojaId, initialData, initialParams, initialError }: PracasListProps) {
  const router = useRouter();
  const [pracas, setPracas] = useState(initialData);
  const [params, setParams] = useState(initialParams);
  const [canGoNext, setCanGoNext] = useState(initialData.length === (initialParams.limit ?? DEFAULT_LIMIT));
  const [currentError, setCurrentError] = useState<ApiReadError | undefined>(initialError);
  const [isLoading, setIsLoading] = useState(false);
  const [editingPraca, setEditingPraca] = useState<PracaResponse | null>(null);
  const [editNome, setEditNome] = useState("");
  const [editDescricao, setEditDescricao] = useState("");
  const [editCor, setEditCor] = useState("");
  const [editOrdem, setEditOrdem] = useState("");
  const [actionBusy, setActionBusy] = useState(false);
  const [showInactive, setShowInactive] = useState(false);
  const loadingRef = useRef(false);
  const failedParamsRef = useRef<ListPracasParams | null>(canRetry(initialError) ? initialParams : null);

  const limit = params.limit ?? DEFAULT_LIMIT;
  const offset = params.offset ?? 0;
  const showEmptyState = pracas.length === 0 && !currentError && !isLoading;

  const executePagination = useCallback(
    async (attemptedParams: ListPracasParams, isRetry = false) => {
      if (loadingRef.current) return;
      loadingRef.current = true;
      setIsLoading(true);
      if (!isRetry) {
        setCurrentError(undefined);
        failedParamsRef.current = null;
      }

      try {
        const result = await listPracasAction(lojaId, attemptedParams);
        if (!result.ok) {
          setCurrentError(result);
          if (result.error === "unauthorized") {
            setPracas([]);
            setCanGoNext(false);
            failedParamsRef.current = null;
            router.replace("/");
            return;
          }
          if (result.error === "forbidden" || result.error === "not_found" || result.error === "bad_request") {
            setPracas([]);
            setCanGoNext(false);
            failedParamsRef.current = null;
            return;
          }
          failedParamsRef.current = attemptedParams;
          return;
        }

        setPracas(result.data);
        setParams(attemptedParams);
        setCanGoNext(result.data.length === (attemptedParams.limit ?? DEFAULT_LIMIT));
        setCurrentError(undefined);
        failedParamsRef.current = null;
      } catch {
        setCurrentError({ ok: false, error: "unavailable", message: "Erro inesperado. Tente novamente." });
        failedParamsRef.current = attemptedParams;
      } finally {
        setIsLoading(false);
        loadingRef.current = false;
      }
    },
    [lojaId, router],
  );

  const handlePrevious = useCallback(() => {
    if (offset === 0) return;
    executePagination({ limit, offset: Math.max(0, offset - limit) });
  }, [executePagination, limit, offset]);

  const handleNext = useCallback(() => {
    executePagination({ limit, offset: offset + limit });
  }, [executePagination, limit, offset]);

  const handleRetry = useCallback(() => {
    executePagination(failedParamsRef.current ?? params, true);
  }, [executePagination, params]);

  const handleEdit = (praca: PracaResponse) => {
    setEditingPraca(praca);
    setEditNome(praca.nome);
    setEditDescricao(praca.descricao || "");
    setEditCor(praca.cor || "#4a90d9");
    setEditOrdem(String(praca.ordem_exibicao));
  };

  const handleSaveEdit = async () => {
    if (!editingPraca || actionBusy) return;
    setActionBusy(true);
    try {
      const result = await updatePracaAction(editingPraca.id, {
        nome: editNome,
        descricao: editDescricao,
        cor: editCor,
        ordem_exibicao: Number(editOrdem),
      });
      if (result.ok) {
        setEditingPraca(null);
        window.location.reload();
      } else {
        setCurrentError(result);
      }
    } finally {
      setActionBusy(false);
    }
  };

  const handleDelete = async (praca: PracaResponse) => {
    if (actionBusy || !window.confirm(`Excluir a praça "${praca.nome}"? Esta ação não pode ser desfeita.`)) return;
    setActionBusy(true);
    try {
      const result = await deletePracaAction(praca.id);
      if (result.ok) {
        window.location.reload();
      } else {
        setCurrentError(result);
      }
    } finally {
      setActionBusy(false);
    }
  };

  const filteredPracas = showInactive ? pracas : pracas.filter((p) => p.ativa);
  const hasPracasToShow = filteredPracas.length > 0;
  const ativas = pracas.filter((praca) => praca.ativa).length;

  return (
    <div className="space-y-6">
      <StatGrid>
        <StatCard label="Praças" value={pracas.length} icon={MapPin} hint="nesta página" />
        <StatCard label="Ativas" value={ativas} icon={Power} tone="success" hint="nesta página" />
        <StatCard label="Inativas" value={pracas.length - ativas} icon={PowerOff} tone="muted" hint="nesta página" />
      </StatGrid>

      <Card className="w-full bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft">
        <CardHeader className="p-6 pb-4 flex flex-wrap items-center justify-between gap-2">
          <CardTitle className="text-heading font-semibold text-xl text-[var(--color-text-primary)]">
            Praças de atendimento
          </CardTitle>
          <label className="flex items-center gap-2 text-sm text-[var(--color-text-secondary)] cursor-pointer">
            <input
              type="checkbox"
              checked={showInactive}
              onChange={(e) => setShowInactive(e.target.checked)}
              className="h-4 w-4 rounded border-[var(--color-border)] text-[var(--color-btn-primary)] focus:ring-[var(--color-focus-ring)]"
            />
            Mostrar inativas
          </label>
        </CardHeader>
        <CardContent className="p-6 pt-0">
          {currentError && (
            <ErrorAlert className="mb-4">
              <p className="font-medium">{errorMessage(currentError)}</p>
              {canRetry(currentError) && (
                <Button
                  variant="outline"
                  size="sm"
                  className="mt-2 h-8 text-ui"
                  onClick={handleRetry}
                  disabled={isLoading}
                >
                  {isLoading ? (
                    <>
                      <Loader2 className="mr-2 h-4 w-4 animate-spin" aria-hidden="true" />
                      Carregando...
                    </>
                  ) : (
                    <>
                      <RefreshCw className="mr-2 h-4 w-4" aria-hidden="true" />
                      Tentar novamente
                    </>
                  )}
                </Button>
              )}
            </ErrorAlert>
          )}

          {isLoading && pracas.length === 0 && (
            <div className="hidden md:block"><SkeletonTable rows={5} cols={5} /></div>
          )}
          {isLoading && pracas.length === 0 && (
            <div className="md:hidden"><SkeletonCards count={3} /></div>
          )}

          {showEmptyState && (
            <EmptyState
              icon={MapPin}
              title="Nenhuma praça cadastrada"
              description={offset > 0 ? "Nenhuma praça nesta página." : "Nenhuma praça cadastrada para esta loja."}
            />
          )}

          {hasPracasToShow && (
            <>
              {/* Desktop table */}
              <div className="hidden md:block overflow-x-auto">
                <table className="w-full text-ui text-sm">
                  <thead>
                    <tr className="border-b border-[var(--color-border)]">
                      <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Nome</th>
                      <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Descrição</th>
                      <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Ordem</th>
                      <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Status</th>
                      <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Ações</th>
                    </tr>
                  </thead>
                  <tbody>
                    {filteredPracas.map((praca) => (
                      <tr key={praca.id} className="border-b border-[var(--color-border)] hover:bg-[var(--color-bg)]">
                        <td className="py-3 px-4 text-[var(--color-text-primary)] font-medium">
                          <span className="inline-flex items-center gap-2">
                            <span
                              className="h-2.5 w-2.5 rounded-full"
                              style={{ backgroundColor: praca.cor || "var(--color-border)" }}
                              aria-hidden="true"
                            />
                            {praca.nome}
                          </span>
                        </td>
                        <td className="py-3 px-4 text-[var(--color-text-secondary)]">{praca.descricao || "—"}</td>
                        <td className="py-3 px-4 text-[var(--color-text-secondary)]">{praca.ordem_exibicao}</td>
                        <td className="py-3 px-4">
                          <StatusBadge variant={praca.ativa ? "success" : "error"} dot>
                            {praca.ativa ? "Ativa" : "Inativa"}
                          </StatusBadge>
                        </td>
                        <td className="py-3 px-4">
                          <div className="flex flex-wrap gap-2">
                            {praca.ativa && (
                              <Button asChild variant="outline" size="sm" className="h-8 text-ui">
                                <Link href={`/operacao/lojas/${encodeURIComponent(lojaId)}/pracas/${encodeURIComponent(praca.id)}`}>
                                  Operar praça
                                </Link>
                              </Button>
                            )}
                            <Button variant="outline" size="sm" className="h-8 text-ui gap-1" onClick={() => handleEdit(praca)} disabled={actionBusy} aria-label={`Editar ${praca.nome}`}>
                              <Edit2 className="h-3.5 w-3.5" />
                            </Button>
                            <Button variant="outline" size="sm" className="h-8 text-ui gap-1 text-red-600 hover:text-red-700" onClick={() => handleDelete(praca)} disabled={actionBusy} aria-label={`Excluir ${praca.nome}`}>
                              <Trash2 className="h-3.5 w-3.5" />
                            </Button>
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              {/* Mobile cards */}
              <div className="md:hidden space-y-3">
                {filteredPracas.map((praca) => (
                  <div key={praca.id} className="border border-[var(--color-border)] rounded-[var(--radius)] p-4 space-y-3">
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <p className="font-medium text-[var(--color-text-primary)]">{praca.nome}</p>
                        {praca.descricao && <p className="text-xs text-[var(--color-text-secondary)] mt-0.5">{praca.descricao}</p>}
                      </div>
                      <StatusBadge variant={praca.ativa ? "success" : "error"} dot>
                        {praca.ativa ? "Ativa" : "Inativa"}
                      </StatusBadge>
                    </div>
                    <div className="flex flex-wrap gap-2">
                      {praca.ativa && (
                        <Button asChild variant="outline" size="sm" className="h-10 flex-1 text-ui">
                          <Link href={`/operacao/lojas/${encodeURIComponent(lojaId)}/pracas/${encodeURIComponent(praca.id)}`}>
                            Operar praça
                          </Link>
                        </Button>
                      )}
                      <Button variant="outline" size="sm" className="h-10 text-ui" onClick={() => handleEdit(praca)} disabled={actionBusy} aria-label={`Editar ${praca.nome}`}>
                        <Edit2 className="h-4 w-4" />
                      </Button>
                      <Button variant="outline" size="sm" className="h-10 text-ui text-red-600" onClick={() => handleDelete(praca)} disabled={actionBusy} aria-label={`Excluir ${praca.nome}`}>
                        <Trash2 className="h-4 w-4" />
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            </>
          )}

          {(pracas.length > 0 || (!currentError && offset > 0)) && (
            <div className="mt-6 flex items-center justify-between">
              <div className="text-ui text-sm text-[var(--color-text-secondary)]">
                Exibindo {filteredPracas.length} praça{filteredPracas.length !== 1 ? "s" : ""}
                {offset > 0 ? ` (a partir de ${offset + 1})` : ""}
              </div>
              <div className="flex items-center gap-2">
                <Button
                  variant="outline"
                  size="sm"
                  className="h-8 text-ui"
                  onClick={handlePrevious}
                  disabled={offset === 0 || isLoading}
                  aria-label="Página anterior"
                >
                  <ChevronLeft className="h-4 w-4" aria-hidden="true" />
                  <span className="hidden sm:inline">Anterior</span>
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  className="h-8 text-ui"
                  onClick={handleNext}
                  disabled={!canGoNext || isLoading || Boolean(currentError)}
                  aria-label="Próxima página"
                >
                  <span className="hidden sm:inline">Próxima</span>
                  <ChevronRight className="h-4 w-4" aria-hidden="true" />
                </Button>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      <Modal
        open={Boolean(editingPraca)}
        onClose={() => setEditingPraca(null)}
        title="Editar praça"
        description="Ajuste o nome, a descrição, a cor e a ordem de exibição."
      >
        <div className="space-y-4">
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
            Nome
            <input value={editNome} onChange={(e) => setEditNome(e.target.value)} className={inputClass} />
          </label>
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
            Descrição
            <input value={editDescricao} onChange={(e) => setEditDescricao(e.target.value)} className={inputClass} />
          </label>
          <div className="grid grid-cols-2 gap-3">
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
              Cor
              <input type="color" value={editCor} onChange={(e) => setEditCor(e.target.value)} className="h-10 w-full rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] p-1" />
            </label>
            <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
              Ordem
              <input type="number" min={0} step={1} value={editOrdem} onChange={(e) => setEditOrdem(e.target.value)} className={inputClass} />
            </label>
          </div>
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={() => setEditingPraca(null)}>Cancelar</Button>
            <Button variant="brand" onClick={handleSaveEdit} disabled={actionBusy}>{actionBusy ? "Salvando…" : "Salvar"}</Button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
