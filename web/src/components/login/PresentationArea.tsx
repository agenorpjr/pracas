"use client"

import { Building2 } from "lucide-react"

export function PresentationArea() {
  return (
    <div className="hidden lg:flex lg:w-1/2 flex-col items-center justify-center p-12 lg:p-16 relative overflow-hidden">
      {/* Abstract decorative elements - subtle, dark blue tones */}
      <div className="absolute inset-0 overflow-hidden pointer-events-none">
        <div className="absolute -top-20 -right-20 w-72 h-72 rounded-full bg-[var(--color-text-primary)]/10 blur-3xl" />
        <div className="absolute bottom-20 left-20 w-96 h-96 rounded-full bg-[var(--color-text-primary)]/5 blur-3xl" />
        <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[600px] h-[600px] rounded-full bg-[var(--color-text-primary)]/3 blur-3xl" />
      </div>

      <div className="relative z-10 max-w-md w-full text-center">
        {/* Brand */}
        <div className="mb-8">
          <span className="inline-flex items-center gap-3 px-4 py-2 rounded-full bg-white/10 text-white text-sm font-medium">
            <Building2 className="h-5 w-5" />
            Chamada de Praças
          </span>
        </div>

        <p className="text-ui text-sm text-white/60 mb-10">
          por IntelliGate
        </p>

        {/* Welcome message */}
        <h2 className="text-heading font-semibold text-3xl lg:text-4xl text-white tracking-tight leading-snug mb-4">
          Bem-vindo de volta.
        </h2>

        {/* Subtle abstract graphic - geometric shapes in dark blue tones */}
        <div className="mt-12 relative h-48 w-full max-w-md mx-auto">
          <div className="absolute inset-0 flex items-center justify-center">
            <div className="relative w-32 h-32">
              <div className="absolute inset-0 rounded-2xl border border-white/10" />
              <div className="absolute inset-4 rounded-2xl border border-white/5" />
              <div className="absolute inset-8 rounded-xl border border-white/5" />
            </div>
            <div className="absolute top-4 right-4 w-16 h-16 rounded-xl bg-white/5 border border-white/10 rotate-12" />
            <div className="absolute bottom-4 left-4 w-12 h-12 rounded-lg bg-white/5 border border-white/10 -rotate-6" />
            <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-8 h-8 rounded-full bg-white/10" />
          </div>
        </div>

        {/* Small accent dots */}
        <div className="mt-8 flex items-center justify-center gap-2">
          <div className="w-2 h-2 rounded-full bg-white/20" />
          <div className="w-2 h-2 rounded-full bg-white/30" />
          <div className="w-2 h-2 rounded-full bg-white/20" />
        </div>
      </div>
    </div>
  )
}