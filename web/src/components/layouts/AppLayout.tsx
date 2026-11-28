import { getMeAction } from "@/lib/auth/server";
import { redirect } from "next/navigation";
import { SidebarNav } from "@/components/dashboard/SidebarNav";
import type { MeResponse } from "@/lib/auth/types";

interface AppLayoutProps {
  children: React.ReactNode;
}

export async function AppLayout({ children }: AppLayoutProps) {
  const meResult = await getMeAction();

  if (!meResult.ok) {
    if (meResult.reason === "invalid_session" || meResult.reason === "no_session") {
      redirect("/");
    }
    return (
      <main className="min-h-screen flex items-center justify-center p-6 bg-[var(--color-bg)]">
        <div className="w-full max-w-lg rounded-[var(--radius)] border border-[var(--color-border)] bg-[var(--color-surface)] p-8 shadow-soft">
          <h1 className="text-heading font-semibold text-xl text-[var(--color-text-primary)]">Serviço indisponível</h1>
          <p className="text-ui text-sm text-[var(--color-text-secondary)] mt-3">{meResult.message}</p>
        </div>
      </main>
    );
  }

  const me = meResult.data;

  return (
    <div className="min-h-screen bg-[var(--color-bg)] flex flex-col lg:flex-row">
      <SidebarNav me={me} />
      <main className="flex-1 p-4 lg:p-8">
        <div className="mx-auto max-w-[1100px]">
          {children}
        </div>
      </main>
    </div>
  );
}