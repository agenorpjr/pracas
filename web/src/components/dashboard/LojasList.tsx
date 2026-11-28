"use client";

import { useState, useCallback, useRef } from "react";
import { ChevronLeft, ChevronRight, RefreshCw, Store, Edit2, Trash2, Power, PowerOff } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { SkeletonTable, SkeletonCards } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { StatusBadge } from "@/components/ui/status-badge";
import { StatCard, StatGrid } from "@/components/ui/stat-card";
import { ErrorAlert } from "@/components/ui/feedback";
import { Modal } from "@/components/ui/modal";
import type { LojaResponse, ListLojasParams } from "@/lib/api/types";
import { listLojasForPagination, deleteLojaAction, updateLojaAction } from "@/lib/api/lojas-actions";

const DEFAULT_LIMIT = 50;

const inputClass =
  "h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]";

interface LojasListProps {
  initialData: LojaResponse[];
  initialParams: ListLojasParams;
  hasNextPage: boolean;
  error?: { error: string; message: string };
}

export function LojasList({
  initialData,
  initialParams,
  hasNextPage,
  error,
}: LojasListProps) {
  const router = useRouter();
  const [lojas, setLojas] = useState<LojaResponse[]>(initialData);
  const [params, setParams] = useState<ListLojasParams>(initialParams);
  const [canGoNext, setCanGoNext] = useState(hasNextPage);
  const [isLoading, setIsLoading] = useState(false);
  const [currentError, setCurrentError] = useState<{ error: string; message: string } | undefined>(error);
  const [editingLoja, setEditingLoja] = useState<LojaResponse | null>(null);
  const [editNome, setEditNome] = useState("");
  const [editCodigo, setEditCodigo] = useState("");
  const [actionBusy, setActionBusy] = useState(false);

  const loadingRef = useRef(false);
  const failedParamsRef = useRef<ListLojasParams | null>(null);
  const limit = params.limit ?? DEFAULT_LIMIT;
  const offset = params.offset ?? 0;

  const executePagination = useCallback(
    async (newParams: ListLojasParams, isRetry = false) => {
      if (loadingRef.current) return;
      loadingRef.current = true;
      setIsLoading(true);
      if (!isRetry) {
        setCurrentError(undefined);
        failedParamsRef.current = null;
      }

      try {
        const result = await listLojasForPagination(newParams);
        if (result.error) {
          setCurrentError({ error: result.error.error, message: result.error.message });
          failedParamsRef.current = newParams;
          if (result.error.error === "unauthorized") {
            setLojas([]);
            setCanGoNext(false);
            router.replace("/");
            return;
          }
        } else {
          setLojas(result.data);
          setParams(newParams);
          setCanGoNext(result.hasNextPage);
          setCurrentError(undefined);
          failedParamsRef.current = null;
        }
      } catch {
        setCurrentError({ error: "unavailable", message: "Erro inesperado. Tente novamente." });
        failedParamsRef.current = newParams;
      } finally {
        setIsLoading(false);
        loadingRef.current = false;
      }
    },
    [router]
  );

  const handlePrevious = useCallback(() => {
    if (offset === 0) return;
    const newOffset = Math.max(0, offset - limit);
    executePagination({ limit, offset: newOffset });
  }, [limit, offset, executePagination]);

  const handleNext = useCallback(() => {
    const newOffset = offset + limit;
    executePagination({ limit, offset: newOffset });
  }, [limit, offset, executePagination]);

  const handleRetry = useCallback(() => {
    const retryParams = failedParamsRef.current ?? params;
    executePagination(retryParams, true);
  }, [params, executePagination]);

  const handleEdit = (loja: LojaResponse) => {
    setEditingLoja(loja);
    setEditNome(loja.nome);
    setEditCodigo(loja.codigo);
  };

  const handleSaveEdit = async () => {
    if (!editingLoja || actionBusy) return;
    setActionBusy(true);
    try {
      const result = await updateLojaAction(editingLoja.id, { nome: editNome, codigo: editCodigo });
      if (result.ok) {
        setEditingLoja(null);
        window.location.reload();
      } else {
        setCurrentError({ error: result.error, message: result.message });
      }
    } finally {
      setActionBusy(false);
    }
  };

  const handleDelete = async (loja: LojaResponse) => {
    if (actionBusy || !window.confirm(`Excluir a loja "${loja.nome}"? Esta ação não pode ser desfeita.`)) return;
    setActionBusy(true);
    try {
      const result = await deleteLojaAction(loja.id);
      if (result.ok) {
        window.location.reload();
      } else {
        setCurrentError({ error: result.error, message: result.message });
      }
    } finally {
      setActionBusy(false);
    }
  };

  const isEmptyPage = lojas.length === 0;
  const showEmptyMessage = isEmptyPage && !currentError && !isLoading;
  const ativas = lojas.filter((loja) => loja.ativo).length;

  return (
    <div className="space-y-6">
      <StatGrid>
        <StatCard label="Lojas" value={lojas.length} icon={Store} hint="nesta página" />
        <StatCard label="Ativas" value={ativas} icon={Power} tone="success" hint="nesta página" />
        <StatCard label="Inativas" value={lojas.length - ativas} icon={PowerOff} tone="muted" hint="nesta página" />
      </StatGrid>

      <Card className="w-full bg-[var(--color-surface)] border-[var(--color-border)] rounded-[var(--radius)] shadow-soft">
        <CardHeader className="p-6 pb-4">
          <CardTitle className="text-heading font-semibold text-xl text-[var(--color-text-primary)]">
            Lojas cadastradas
          </CardTitle>
        </CardHeader>
        <CardContent className="p-6 pt-0">
          {currentError && (
            <ErrorAlert className="mb-4">
              <p className="font-medium">{currentError.message}</p>
              {currentError.error !== "forbidden" && currentError.error !== "unauthorized" && (
                <Button
                  variant="outline"
                  size="sm"
                  className="mt-2 h-8 text-ui"
                  onClick={handleRetry}
                  disabled={isLoading}
                >
                  <RefreshCw className="mr-2 h-4 w-4" aria-hidden="true" />
                  Tentar novamente
                </Button>
              )}
            </ErrorAlert>
          )}

          {isLoading && lojas.length === 0 && (
            <div className="hidden md:block"><SkeletonTable rows={5} cols={4} /></div>
          )}
          {isLoading && lojas.length === 0 && (
            <div className="md:hidden"><SkeletonCards count={3} /></div>
          )}

          {showEmptyMessage && (
            <EmptyState
              icon={Store}
              title="Nenhuma loja encontrada"
              description={offset > 0 ? "Nenhuma loja nesta página." : "Nenhuma loja disponível para este usuário."}
              actionLabel="Criar primeira loja"
              actionHref="/dashboard?nova=1"
            />
          )}

          {!isEmptyPage && (
            <>
              {/* Desktop table */}
              <div className="hidden md:block overflow-x-auto">
                <table className="w-full text-ui text-sm">
                  <thead>
                    <tr className="border-b border-[var(--color-border)]">
                      <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Nome</th>
                      <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Código</th>
                      <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Status</th>
                      <th className="text-left py-3 px-4 font-medium text-[var(--color-text-secondary)]">Ações</th>
                    </tr>
                  </thead>
                  <tbody>
                    {lojas.map((loja) => (
                      <tr key={loja.id} className="border-b border-[var(--color-border)] transition-colors hover:bg-[var(--color-bg)]">
                        <td className="py-3 px-4 text-[var(--color-text-primary)] font-medium">{loja.nome}</td>
                        <td className="py-3 px-4 text-[var(--color-text-secondary)] font-mono text-xs">{loja.codigo}</td>
                        <td className="py-3 px-4">
                          <StatusBadge variant={loja.ativo ? "success" : "error"} dot>
                            {loja.ativo ? "Ativa" : "Inativa"}
                          </StatusBadge>
                        </td>
                        <td className="py-3 px-4">
                          <div className="flex flex-wrap gap-2">
                            <Button asChild variant="outline" size="sm" className="h-8 text-ui gap-1">
                              <Link href={`/dashboard/lojas/${encodeURIComponent(loja.id)}/pracas`}>Abrir loja</Link>
                            </Button>
                            <Button asChild variant="outline" size="sm" className="h-8 text-ui gap-1">
                              <Link href={`/dashboard/lojas/${encodeURIComponent(loja.id)}/tickets`}>Tickets</Link>
                            </Button>
                            <Button asChild variant="outline" size="sm" className="h-8 text-ui gap-1">
                              <Link href={`/publico/painel/${encodeURIComponent(loja.id)}`}>Painel</Link>
                            </Button>
                            <Button variant="outline" size="sm" className="h-8 text-ui gap-1" onClick={() => handleEdit(loja)} disabled={actionBusy} aria-label={`Editar ${loja.nome}`}>
                              <Edit2 className="h-3.5 w-3.5" />
                            </Button>
                            <Button variant="outline" size="sm" className="h-8 text-ui gap-1 text-red-600 hover:text-red-700" onClick={() => handleDelete(loja)} disabled={actionBusy} aria-label={`Excluir ${loja.nome}`}>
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
                {lojas.map((loja) => (
                  <div key={loja.id} className="border border-[var(--color-border)] rounded-[var(--radius)] p-4 space-y-3">
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <p className="font-medium text-[var(--color-text-primary)]">{loja.nome}</p>
                        <p className="text-xs font-mono text-[var(--color-text-secondary)] mt-0.5">{loja.codigo}</p>
                      </div>
                      <StatusBadge variant={loja.ativo ? "success" : "error"} dot>
                        {loja.ativo ? "Ativa" : "Inativa"}
                      </StatusBadge>
                    </div>
                    <div className="flex flex-wrap gap-2">
                      <Button asChild variant="outline" size="sm" className="h-9 flex-1 text-ui">
                        <Link href={`/dashboard/lojas/${encodeURIComponent(loja.id)}/pracas`}>Abrir loja</Link>
                      </Button>
                      <Button asChild variant="outline" size="sm" className="h-9 flex-1 text-ui">
                        <Link href={`/dashboard/lojas/${encodeURIComponent(loja.id)}/tickets`}>Tickets</Link>
                      </Button>
                      <Button variant="outline" size="sm" className="h-9 text-ui" onClick={() => handleEdit(loja)} disabled={actionBusy} aria-label={`Editar ${loja.nome}`}>
                        <Edit2 className="h-4 w-4" />
                      </Button>
                      <Button variant="outline" size="sm" className="h-9 text-ui text-red-600" onClick={() => handleDelete(loja)} disabled={actionBusy} aria-label={`Excluir ${loja.nome}`}>
                        <Trash2 className="h-4 w-4" />
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            </>
          )}

          {(lojas.length > 0 || (!currentError && offset > 0)) && (
            <div className="mt-6 flex items-center justify-between">
              <div className="text-ui text-sm text-[var(--color-text-secondary)]">
                Exibindo {lojas.length} loja{lojas.length !== 1 ? "s" : ""}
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
        open={Boolean(editingLoja)}
        onClose={() => setEditingLoja(null)}
        title="Editar loja"
        description="Atualize o nome e o código usados na operação."
      >
        <div className="space-y-4">
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
            Nome
            <input value={editNome} onChange={(e) => setEditNome(e.target.value)} className={inputClass} />
          </label>
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
            Código
            <input value={editCodigo} onChange={(e) => setEditCodigo(e.target.value)} className={`${inputClass} font-mono`} />
          </label>
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={() => setEditingLoja(null)}>Cancelar</Button>
            <Button variant="brand" onClick={handleSaveEdit} disabled={actionBusy}>{actionBusy ? "Salvando…" : "Salvar"}</Button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
