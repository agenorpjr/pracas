package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rs/zerolog/log"
)

type CreateLojaRequest struct {
	Nome   string `json:"nome"`
	Codigo string `json:"codigo"`
	// Ativo só é considerado no PATCH; na criação a loja sempre nasce ativa.
	Ativo *bool `json:"ativo,omitempty"`
}

// Limites alinhados ao schema (lojas.nome VARCHAR(255), lojas.codigo VARCHAR(50)).
// Validar aqui devolve 400 com mensagem clara em vez de 500 do Postgres.
const (
	maxLojaNomeLen   = 255
	maxLojaCodigoLen = 50
)

// validateLojaInput valida nome/codigo de loja. Retorna mensagem de erro
// pronta para o cliente ou string vazia quando a entrada é válida.
func validateLojaInput(nome, codigo string) string {
	if nome == "" || codigo == "" {
		return "Nome and codigo are required"
	}
	if len(nome) > maxLojaNomeLen {
		return "Nome must be at most 255 characters"
	}
	if len(codigo) > maxLojaCodigoLen {
		return "Codigo must be at most 50 characters"
	}
	return ""
}

func toLojaResponse(l querier.Loja) LojaResponse {
	return LojaResponse{
		ID:           l.ID,
		EmpresaID:    l.EmpresaID,
		Nome:         l.Nome,
		Codigo:       l.Codigo,
		Ativo:        l.Ativo,
		CriadoEm:     l.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm: l.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func writePracaLojaAuthorizationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrSemPermissaoPraca):
		http.Error(w, "Forbidden: insufficient permissions", http.StatusForbidden)
	case errors.Is(err, auth.ErrSemPermissaoTicket):
		http.Error(w, "Forbidden: insufficient permissions", http.StatusForbidden)
	case errors.Is(err, auth.ErrLojaNaoEncontrada), errors.Is(err, auth.ErrLojaForaEscopo):
		http.Error(w, "Loja not found", http.StatusNotFound)
	case errors.Is(err, auth.ErrLojaInativa):
		http.Error(w, "Store is inactive", http.StatusForbidden)
	default:
		log.Error().Err(err).Msg("Failed to authorize loja access for praça management")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

func (h *Handler) GetLoja(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	lojaID, err := uuid.Parse(chi.URLParam(r, "loja_id"))
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}

	loja, err := h.authSvc.AuthorizeLojaRead(r.Context(), claims.UsuarioID, lojaID, "praca.gerenciar", "ticket.gerenciar")
	if err != nil {
		writePracaLojaAuthorizationError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(toLojaResponse(loja)); err != nil {
		log.Error().Err(err).Msg("Failed to encode loja response")
	}
}

func (h *Handler) CreateLoja(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if err := h.authSvc.AuthorizeGlobalPermission(r.Context(), claims.UsuarioID, "loja.gerenciar"); err != nil {
		if errors.Is(err, auth.ErrSemPermissaoLoja) || errors.Is(err, auth.ErrUsuarioInativo) || errors.Is(err, auth.ErrEmpresaInativa) {
			http.Error(w, "Forbidden: global store management permission required", http.StatusForbidden)
		} else {
			log.Error().Err(err).Msg("Failed to authorize global store creation")
			http.Error(w, "Internal server error", http.StatusInternalServerError)
		}
		return
	}

	var req CreateLojaRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid create loja request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if msg := validateLojaInput(req.Nome, req.Codigo); msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	loja, err := h.querier.CreateLoja(r.Context(), querier.CreateLojaParams{
		EmpresaID: claims.EmpresaID,
		Nome:      req.Nome,
		Codigo:    req.Codigo,
	})
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			http.Error(w, "Store code already exists in this company", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to create loja")
		http.Error(w, "Failed to create loja", http.StatusInternalServerError)
		return
	}

	lojaID := loja.ID
	h.recordAuditFromRequest(r, "loja.criar", "loja", &lojaID, map[string]any{
		"nome":   loja.Nome,
		"codigo": loja.Codigo,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(toLojaResponse(loja))
}

func (h *Handler) ListLojas(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	limitStr := r.URL.Query().Get("limit")
	offsetStr := r.URL.Query().Get("offset")

	limit := int32(50)
	offset := int32(0)

	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 100 {
			limit = int32(l)
		}
	}
	if offsetStr != "" {
		if o, err := strconv.Atoi(offsetStr); err == nil && o >= 0 {
			offset = int32(o)
		}
	}

	lojas, err := h.querier.ListLojas(r.Context(), querier.ListLojasParams{
		EmpresaID: claims.EmpresaID,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to list lojas")
		http.Error(w, "Failed to list lojas", http.StatusInternalServerError)
		return
	}

	// Otimização 5.8: carregar permissões uma vez e filtrar em memória
	papeisPermissoes, err := h.querier.GetUsuarioPapeisWithPermissoes(r.Context(), claims.UsuarioID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get user roles and permissions")
		http.Error(w, "Failed to list lojas", http.StatusInternalServerError)
		return
	}

	// Filtra pelo escopo real de loja usando permissões pré-carregadas
	response := make([]LojaResponse, 0, len(lojas))
	for _, l := range lojas {
		if !h.authSvc.HasLojaManagementScope(papeisPermissoes, claims.UsuarioID, l.ID) {
			continue
		}
		response = append(response, toLojaResponse(l))
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// ListLojasParaGerenciarUsuarios returns only stores in the caller's current
// usuario.gerenciar scope, preserving both company and optional user loja limits.
func (h *Handler) ListLojasParaGerenciarUsuarios(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	lojas, err := h.querier.ListLojas(r.Context(), querier.ListLojasParams{EmpresaID: claims.EmpresaID, Limit: 100, Offset: 0})
	if err != nil {
		log.Error().Err(err).Msg("Failed to list stores for user administration")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	response := make([]LojaResponse, 0, len(lojas))
	for _, loja := range lojas {
		if _, err := h.authSvc.AuthorizeLojaRead(r.Context(), claims.UsuarioID, loja.ID, "usuario.gerenciar"); err == nil {
			response = append(response, toLojaResponse(loja))
			continue
		} else if errors.Is(err, auth.ErrLojaForaEscopo) || errors.Is(err, auth.ErrLojaNaoEncontrada) {
			continue
		} else if errors.Is(err, auth.ErrSemPermissaoPraca) || errors.Is(err, auth.ErrSemPermissaoTicket) {
			http.Error(w, "Forbidden: insufficient permissions", http.StatusForbidden)
			return
		} else {
			log.Error().Err(err).Str("loja_id", loja.ID.String()).Msg("Failed to authorize store for user administration")
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Error().Err(err).Msg("Failed to encode stores for user administration")
	}
}

func (h *Handler) UpdateLoja(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	lojaID, err := uuid.Parse(chi.URLParam(r, "loja_id"))
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}

	if err := h.authSvc.AuthorizeGlobalPermission(r.Context(), claims.UsuarioID, "loja.gerenciar"); err != nil {
		if errors.Is(err, auth.ErrSemPermissaoLoja) || errors.Is(err, auth.ErrUsuarioInativo) || errors.Is(err, auth.ErrEmpresaInativa) {
			http.Error(w, "Forbidden: global store management permission required", http.StatusForbidden)
		} else {
			log.Error().Err(err).Msg("Failed to authorize global store update")
			http.Error(w, "Internal server error", http.StatusInternalServerError)
		}
		return
	}

	var req CreateLojaRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if msg := validateLojaInput(req.Nome, req.Codigo); msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	// Verifica se o código já existe em outra loja da mesma empresa
	existing, err := h.querier.GetLojaByCodigoAndEmpresaExclude(r.Context(), querier.GetLojaByCodigoAndEmpresaExcludeParams{
		EmpresaID: claims.EmpresaID,
		Codigo:    req.Codigo,
		ID:        lojaID,
	})
	if err == nil && existing.ID != uuid.Nil {
		http.Error(w, "Store code already exists in this company", http.StatusConflict)
		return
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, sql.ErrNoRows) {
		log.Error().Err(err).Msg("Failed to check store code uniqueness")
		http.Error(w, "Failed to update loja", http.StatusInternalServerError)
		return
	}

	ativo := true
	if req.Ativo != nil {
		ativo = *req.Ativo
	}

	loja, err := h.querier.UpdateLoja(r.Context(), querier.UpdateLojaParams{
		ID:        lojaID,
		EmpresaID: claims.EmpresaID,
		Nome:      req.Nome,
		Codigo:    req.Codigo,
		Ativo:     ativo,
	})
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			http.Error(w, "Store code already exists in this company", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to update loja")
		http.Error(w, "Failed to update loja", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(toLojaResponse(loja))
}

func (h *Handler) DeleteLoja(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	lojaID, err := uuid.Parse(chi.URLParam(r, "loja_id"))
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}

	if err := h.authSvc.AuthorizeGlobalPermission(r.Context(), claims.UsuarioID, "loja.gerenciar"); err != nil {
		if errors.Is(err, auth.ErrSemPermissaoLoja) || errors.Is(err, auth.ErrUsuarioInativo) || errors.Is(err, auth.ErrEmpresaInativa) {
			http.Error(w, "Forbidden: global store management permission required", http.StatusForbidden)
		} else {
			log.Error().Err(err).Msg("Failed to authorize global store deletion")
			http.Error(w, "Internal server error", http.StatusInternalServerError)
		}
		return
	}

	// Soft-delete: desativa a loja em vez de removê-la. O hard delete viola
	// FKs de praças/tickets e devolvia 500 em vez de um erro de negócio.
	loja, err := h.querier.GetLoja(r.Context(), lojaID)
	if err != nil {
		http.Error(w, "Loja not found", http.StatusNotFound)
		return
	}
	if loja.EmpresaID != claims.EmpresaID {
		http.Error(w, "Loja not found", http.StatusNotFound)
		return
	}

	// Verifica se há praças ativas nesta loja
	activePracasCount, err := h.querier.CountActivePracasByLoja(r.Context(), lojaID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to check active pracas")
		http.Error(w, "Failed to delete loja", http.StatusInternalServerError)
		return
	}
	if activePracasCount > 0 {
		http.Error(w, "Cannot delete loja: there are active pracas in this store", http.StatusConflict)
		return
	}

	// Verifica se há tickets abertos nesta loja
	activeTicketsCount, err := h.querier.CountActiveTicketsByLoja(r.Context(), lojaID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to check active tickets")
		http.Error(w, "Failed to delete loja", http.StatusInternalServerError)
		return
	}
	if activeTicketsCount > 0 {
		http.Error(w, "Cannot delete loja: there are open tickets in this store", http.StatusConflict)
		return
	}

	if _, err := h.querier.UpdateLoja(r.Context(), querier.UpdateLojaParams{
		ID:        loja.ID,
		EmpresaID: loja.EmpresaID,
		Nome:      loja.Nome,
		Codigo:    loja.Codigo,
		Ativo:     false,
	}); err != nil {
		log.Error().Err(err).Msg("Failed to deactivate loja")
		http.Error(w, "Failed to delete loja", http.StatusInternalServerError)
		return
	}

	auditLojaID := loja.ID
	h.recordAuditFromRequest(r, "loja.desativar", "loja", &auditLojaID, map[string]any{
		"nome":   loja.Nome,
		"codigo": loja.Codigo,
	})

	w.WriteHeader(http.StatusNoContent)
}
