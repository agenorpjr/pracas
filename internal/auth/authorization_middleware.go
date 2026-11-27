package auth

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

// PracaAuthorizer define a interface para autorização de operações em praças.
// Permite implementações de teste sem dependência de banco de dados.
type PracaAuthorizer interface {
	CanOperarPraca(ctx context.Context, usuarioID, pracaID uuid.UUID) (*PracaAccessResult, error)
}

const ContextKeyPracaAccess = "praca_access"

// RequirePracaAccess cria middleware que autoriza acesso operacional a uma praça.
// Extrai usuarioID dos claims JWT e pracaID da URL, chama authorizer.CanOperarPraca.
// Se negado: 403 com reason. Se erro interno: 500. Se ok: injeta *PracaAccessResult no contexto.
func RequirePracaAccess(authorizer PracaAuthorizer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := GetClaims(r)
			if !ok {
				// AuthMiddleware já deveria ter validado, mas por segurança
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			pracaIDStr := chi.URLParam(r, "praca_id")
			if pracaIDStr == "" {
				http.Error(w, "praca_id is required", http.StatusBadRequest)
				return
			}

			pracaID, err := uuid.Parse(pracaIDStr)
			if err != nil {
				http.Error(w, "Invalid praca_id", http.StatusBadRequest)
				return
			}

			result, err := authorizer.CanOperarPraca(r.Context(), claims.UsuarioID, pracaID)
			if err != nil {
				// Erros de autorização conhecidos -> 403
				// Prefere result.Reason (mais descritivo) se disponível, senão err.Error()
				if isAuthorizationError(err) {
					reason := "acesso negado"
					if result != nil && result.Reason != "" {
						reason = result.Reason
					} else {
						reason = err.Error()
					}
					log.Debug().
						Str("usuario_id", claims.UsuarioID.String()).
						Str("praca_id", pracaIDStr).
						Str("reason", reason).
						Msg("Praca access denied")
					http.Error(w, "Forbidden: "+reason, http.StatusForbidden)
					return
				}
				// Erro interno inesperado -> 500
				log.Error().Err(err).
					Str("usuario_id", claims.UsuarioID.String()).
					Str("praca_id", pracaIDStr).
					Msg("Internal error checking praca access")
				http.Error(w, "Internal server error", http.StatusInternalServerError)
				return
			}

			if !result.Allowed {
				reason := "acesso negado"
				if result.Reason != "" {
					reason = result.Reason
				}
				log.Debug().
					Str("usuario_id", claims.UsuarioID.String()).
					Str("praca_id", pracaIDStr).
					Str("reason", reason).
					Msg("Praca access denied")
				http.Error(w, "Forbidden: "+reason, http.StatusForbidden)
				return
			}

			ctx := context.WithValue(r.Context(), ContextKeyPracaAccess, result)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// isAuthorizationError verifica se o erro é um erro de autorização conhecido.
func isAuthorizationError(err error) bool {
	return errors.Is(err, ErrUsuarioInativo) ||
		errors.Is(err, ErrPracaInativa) ||
		errors.Is(err, ErrLojaInativa) ||
		errors.Is(err, ErrEmpresaInativa) ||
		errors.Is(err, ErrSemPermissaoOperar) ||
		errors.Is(err, ErrSemVinculoPraca) ||
		errors.Is(err, ErrEmpresaDiferente) ||
		errors.Is(err, ErrLojaRestricao)
}

// GetPracaAccess recupera o resultado da autorização do contexto.
func GetPracaAccess(r *http.Request) (*PracaAccessResult, bool) {
	result, ok := r.Context().Value(ContextKeyPracaAccess).(*PracaAccessResult)
	return result, ok
}

// RequirePainelAccess checks the current database grant and store scope before
// serving either a panel snapshot or its SSE stream.
func RequirePainelAccess(service *AuthorizationService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := GetClaims(r)
			if !ok {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			lojaID, err := uuid.Parse(chi.URLParam(r, "loja_id"))
			if err != nil {
				http.Error(w, "Invalid loja_id", http.StatusBadRequest)
				return
			}
			_, err = service.AuthorizePainelRead(r.Context(), claims.UsuarioID, lojaID)
			if err != nil {
				switch {
				case errors.Is(err, ErrSemPermissaoPainel):
					http.Error(w, "Forbidden", http.StatusForbidden)
				case errors.Is(err, ErrLojaNaoEncontrada), errors.Is(err, ErrLojaForaEscopo), errors.Is(err, ErrLojaInativa):
					http.Error(w, "Loja not found", http.StatusNotFound)
				case errors.Is(err, ErrUsuarioInativo), errors.Is(err, ErrEmpresaInativa):
					http.Error(w, "Forbidden", http.StatusForbidden)
				default:
					log.Error().Err(err).Msg("Failed to authorize panel access")
					http.Error(w, "Internal server error", http.StatusInternalServerError)
				}
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
