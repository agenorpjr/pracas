"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { LayoutGrid, Users, LogOut, Menu, X, ChevronRight, Building2, Monitor, MonitorPlay } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { logout } from "@/lib/auth/actions";
import type { MeResponse } from "@/lib/auth/types";

interface SidebarNavProps {
  me: MeResponse;
}

const navItems = [
  { href: "/dashboard", label: "Lojas", icon: LayoutGrid, perm: "loja.gerenciar" },
  { href: "/dashboard/usuarios", label: "Usuários", icon: Users, perm: "usuario.gerenciar" },
  { href: "/operacao", label: "Operação", icon: MonitorPlay, perm: "ticket.operar" },
];

// Item exclusivo do super-admin de plataforma (cross-tenant).
const platformItem = { href: "/plataforma", label: "Plataforma", icon: Building2, perm: "" };

// Usuário "somente painel": atalho para o painel público da loja vinculada.
const painelItem = { href: "/painel", label: "Painel", icon: Monitor, perm: "painel.visualizar" };

export function SidebarNav({ me }: SidebarNavProps) {
  const pathname = usePathname();
  const [mobileOpen, setMobileOpen] = useState(false);

  // O super-admin de plataforma gerencia empresas (cross-tenant) e não tem
  // lojas/praças próprias: o menu mostra apenas "Plataforma".
  const filtered = me.is_platform_admin
    ? [platformItem]
    : [
        ...navItems.filter((item) => me.permissoes.includes(item.perm)),
        ...(me.loja_id && me.permissoes.includes(painelItem.perm) ? [painelItem] : []),
      ];

  const isActive = (href: string) => {
    if (href === "/dashboard") return pathname === "/dashboard" || pathname.startsWith("/dashboard/lojas");
    return pathname.startsWith(href);
  };

  return (
    <>
      {/* Mobile top bar */}
      <div className="lg:hidden flex items-center justify-between mb-4 p-4 bg-[var(--color-surface)] border border-[var(--color-border)] rounded-[var(--radius)] shadow-soft">
        <span className="text-heading font-semibold text-lg text-[var(--color-text-primary)]">Menu</span>
        <Button variant="ghost" size="icon" onClick={() => setMobileOpen(true)} aria-label="Abrir menu">
          <Menu className="h-5 w-5" />
        </Button>
      </div>

      {/* Mobile overlay */}
      {mobileOpen && (
        <div className="lg:hidden fixed inset-0 z-50 flex">
          <div className="fixed inset-0 bg-black/40" onClick={() => setMobileOpen(false)} />
          <div className="relative w-64 bg-[var(--color-surface)] h-full shadow-xl flex flex-col">
            <div className="flex items-center justify-between p-4 border-b border-[var(--color-border)]">
              <span className="text-heading font-semibold text-lg">Menu</span>
              <Button variant="ghost" size="icon" onClick={() => setMobileOpen(false)} aria-label="Fechar menu">
                <X className="h-5 w-5" />
              </Button>
            </div>
            <nav className="flex-1 p-3 space-y-1">
              {filtered.map((item) => (
                <Link
                  key={item.href}
                  href={item.href}
                  onClick={() => setMobileOpen(false)}
                  className={`flex items-center gap-3 px-3 py-2.5 rounded-[var(--radius-sm)] text-sm font-medium transition-colors ${
                    isActive(item.href)
                      ? "bg-[var(--color-btn-primary)] text-[var(--color-btn-primary-text)]"
                      : "text-[var(--color-text-secondary)] hover:bg-[var(--color-bg)]"
                  }`}
                >
                  <item.icon className="h-4 w-4 shrink-0" />
                  {item.label}
                </Link>
              ))}
            </nav>
            <div className="mt-auto p-3 border-t border-[var(--color-border)]">
              <form action={logout}>
                <Button type="submit" variant="dangerGhost" className="w-full justify-start gap-3">
                  <LogOut className="h-4 w-4" aria-hidden="true" />
                  Sair
                </Button>
              </form>
            </div>
          </div>
        </div>
      )}

      {/* Desktop sidebar: altura da viewport + sticky, para o "Sair" ficar
          sempre visível no rodapé mesmo quando o conteúdo principal rola. */}
      <aside className="hidden lg:flex lg:flex-col w-56 shrink-0 bg-[var(--color-surface)] border-r border-[var(--color-border)] h-screen sticky top-0">
        <div className="p-5 border-b border-[var(--color-border)]">
          <p className="text-heading font-semibold text-lg text-[var(--color-text-primary)]">Chamada Praças</p>
          <p className="text-ui text-xs text-[var(--color-text-secondary)] mt-0.5 truncate">{me.nome || me.email}</p>
        </div>
        <nav className="flex-1 overflow-y-auto p-3 space-y-1">
          {filtered.map((item) => (
            <Link
              key={item.href}
              href={item.href}
              className={`flex items-center gap-3 px-3 py-2.5 rounded-[var(--radius-sm)] text-sm font-medium transition-colors ${
                isActive(item.href)
                  ? "bg-[var(--color-btn-primary)] text-[var(--color-btn-primary-text)]"
                  : "text-[var(--color-text-secondary)] hover:bg-[var(--color-bg)]"
              }`}
            >
              <item.icon className="h-4 w-4 shrink-0" />
              {item.label}
              {isActive(item.href) && <ChevronRight className="h-4 w-4 ml-auto" />}
            </Link>
          ))}
        </nav>
        <div className="mt-auto p-3 border-t border-[var(--color-border)]">
          <form action={logout}>
            <Button type="submit" variant="dangerGhost" className="w-full justify-start gap-3">
              <LogOut className="h-4 w-4" aria-hidden="true" />
              Sair
            </Button>
          </form>
        </div>
      </aside>
    </>
  );
}