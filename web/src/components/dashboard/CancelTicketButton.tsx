"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { AlertCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cancelTicketAction } from "@/lib/api/tickets-actions";
import type { ApiReadError } from "@/lib/api/types";

export function CancelTicketButton({ ticketId }: { ticketId: string }) {
  const router = useRouter();
  const [error, setError] = useState<ApiReadError>();
  const [busy, setBusy] = useState(false);

  async function cancel() {
    if (busy || !window.confirm("Cancelar este ticket? Esta ação não pode ser desfeita.")) return;
    setBusy(true);
    setError(undefined);
    try {
      const result = await cancelTicketAction(ticketId);
      if (!result.ok) {
        setError(result);
        if (result.error === "unauthorized") router.replace("/");
        return;
      }
      router.refresh();
    } catch {
      setError({ ok: false, error: "unavailable", message: "Não foi possível cancelar o ticket." });
    } finally {
      setBusy(false);
    }
  }

  return <div className="space-y-2"><Button type="button" variant="outline" onClick={cancel} disabled={busy}>{busy ? "Cancelando…" : "Cancelar ticket"}</Button>{error && <p role="alert" className="flex items-center gap-2 text-sm text-[var(--color-error-text)]"><AlertCircle className="h-4 w-4" aria-hidden="true" />{error.message}</p>}</div>;
}
