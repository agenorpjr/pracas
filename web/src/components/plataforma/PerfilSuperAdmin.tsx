"use client";

import { FormEvent, useState } from "react";
import { useRouter } from "next/navigation";
import { Loader2, UserCog } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { ErrorAlert, SuccessAlert } from "@/components/ui/feedback";
import { updateUsuarioAction } from "@/lib/api/usuarios-actions";
import type { ApiReadError } from "@/lib/api/types";

const fieldClass =
  "h-10 rounded-md border border-[var(--color-border)] bg-[var(--color-bg)] px-3 text-[var(--color-text-primary)]";

interface PerfilSuperAdminProps {
  usuario: { id: string; nome?: string; email?: string };
}

// Edição do próprio usuário super-admin (nome, e-mail e senha).
export function PerfilSuperAdmin({ usuario }: PerfilSuperAdminProps) {
  const router = useRouter();
  const [nome, setNome] = useState(usuario.nome ?? "");
  const [email, setEmail] = useState(usuario.email ?? "");
  const [senha, setSenha] = useState("");
  const [error, setError] = useState<ApiReadError>();
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setBusy(true);
    setError(undefined);
    setNotice("");
    try {
      const result = await updateUsuarioAction(
        usuario.id,
        {
          nome,
          email,
          ...(senha ? { senha } : {}),
        },
        // O super-admin mantém a política forte de 12 bytes.
        12,
      );
      if (!result.ok) {
        setError(result);
        return;
      }
      setSenha("");
      setNotice("Perfil atualizado.");
      router.refresh();
    } catch {
      setError({ ok: false, error: "unavailable", message: "Não foi possível atualizar o perfil." });
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card className="border-[var(--color-border)] bg-[var(--color-surface)]">
      <CardHeader className="pb-4">
        <CardTitle className="text-heading flex items-center gap-2 text-lg font-semibold text-[var(--color-text-primary)]">
          <UserCog className="h-5 w-5 text-[var(--color-primary)]" aria-hidden="true" />
          Meu perfil (super-admin)
        </CardTitle>
        <p className="text-ui text-sm text-[var(--color-text-secondary)]">
          Atualize seu nome, e-mail e senha de acesso à plataforma.
        </p>
      </CardHeader>
      <CardContent className="pt-0">
        <form onSubmit={submit} className="grid gap-3 sm:grid-cols-2">
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
            Nome
            <input required maxLength={255} value={nome} onChange={(event) => setNome(event.target.value)} className={fieldClass} />
          </label>
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)]">
            E-mail
            <input required type="email" maxLength={255} value={email} onChange={(event) => setEmail(event.target.value)} className={fieldClass} />
          </label>
          <label className="grid gap-1 text-sm text-[var(--color-text-secondary)] sm:col-span-2">
            Nova senha (opcional)
            <input
              type="password"
              minLength={12}
              maxLength={72}
              autoComplete="new-password"
              value={senha}
              onChange={(event) => setSenha(event.target.value)}
              className={fieldClass}
            />
            <span className="text-xs text-[var(--color-text-tertiary)]">Deixe em branco para manter a senha atual.</span>
          </label>
          {error && <ErrorAlert className="sm:col-span-2">{error.message}</ErrorAlert>}
          {notice && <SuccessAlert className="sm:col-span-2">{notice}</SuccessAlert>}
          <div className="sm:col-span-2">
            <Button type="submit" variant="brand" disabled={busy}>
              {busy ? <><Loader2 className="mr-2 h-4 w-4 animate-spin" aria-hidden="true" />Salvando…</> : "Salvar perfil"}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}
