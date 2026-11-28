package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/rs/zerolog/log"
)

type CreatePracaRequest struct {
	Nome          string  `json:"nome"`
	Descricao     *string `json:"descricao,omitempty"`
	Cor           *string `json:"cor,omitempty"`
	OrdemExibicao int     `json:"ordem_exibicao,omitempty"`
	Ativa         *bool   `json:"ativa,omitempty"`
}

type UpdatePracaRequest struct {
	Nome          *string `json:"nome,omitempty"`
	Descricao     *string `json:"descricao,omitempty"`
	Cor           *string `json:"cor,omitempty"`
	OrdemExibicao *int    `json:"ordem_exibicao,omitempty"`
	Ativa         *bool   `json:"ativa,omitempty"`
}

type PracaOperacaoContextResponse struct {
	Loja struct {
		ID     uuid.UUID `json:"id"`
		Nome   string    `json:"nome"`
		Codigo string    `json:"codigo"`
	} `json:"loja"`
	Praca struct {
		ID            uuid.UUID `json:"id"`
		Nome          string    `json:"nome"`
		Cor           string    `json:"cor"`
		OrdemExibicao int32     `json:"ordem_exibicao"`
	} `json:"praca"`
}

type PracaOperacionalDisponivelResponse struct {
	Loja struct {
		ID     uuid.UUID `json:"id"`
		Nome   string    `json:"nome"`
		Codigo string    `json:"codigo"`
	} `json:"loja"`
	Praca struct {
		ID            uuid.UUID `json:"id"`
		Nome          string    `json:"nome"`
		Cor           string    `json:"cor"`
		OrdemExibicao int32     `json:"ordem_exibicao"`
	} `json:"praca"`
}

// ListMinhasPracasOperacionais returns explicitly linked plazas that still
// pass the current database-backed operation policy.
func (h *Handler) ListMinhasPracasOperacionais(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	pracas, err := h.querier.ListPracasByUsuario(r.Context(), claims.UsuarioID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to list plazas linked to operator")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// 5.8: carrega usuário e permissões uma única vez e avalia cada praça em
	// memória. Antes, CanOperarPraca fazia ~5 queries por praça (N+1).
	batch, err := h.authSvc.LoadPracaAccessBatch(r.Context(), claims.UsuarioID)
	if err != nil {
		if errors.Is(err, auth.ErrUsuarioInativo) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		log.Error().Err(err).Msg("Failed to load operator access context")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	// As praças vieram de usuario_pracas, então o vínculo explícito é verdadeiro.
	linked := func(context.Context) (bool, error) { return true, nil }

	response := make([]PracaOperacionalDisponivelResponse, 0, len(pracas))
	for _, praca := range pracas {
		access, err := batch.Evaluate(r.Context(), praca, linked)
		if err != nil {
			if errors.Is(err, auth.ErrUsuarioInativo) || errors.Is(err, auth.ErrPracaInativa) ||
				errors.Is(err, auth.ErrLojaInativa) || errors.Is(err, auth.ErrEmpresaInativa) ||
				errors.Is(err, auth.ErrSemPermissaoOperar) || errors.Is(err, auth.ErrSemVinculoPraca) ||
				errors.Is(err, auth.ErrEmpresaDiferente) || errors.Is(err, auth.ErrLojaRestricao) {
				continue
			}
			log.Error().Err(err).Str("praca_id", praca.ID.String()).Msg("Failed to verify operator plaza access")
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		if !access.Allowed || access.Praca == nil || access.Loja == nil {
			continue
		}
		item := PracaOperacionalDisponivelResponse{}
		item.Loja.ID = access.Loja.ID
		item.Loja.Nome = access.Loja.Nome
		item.Loja.Codigo = access.Loja.Codigo
		item.Praca.ID = access.Praca.ID
		item.Praca.Nome = access.Praca.Nome
		item.Praca.Cor = access.Praca.Cor.String
		item.Praca.OrdemExibicao = access.Praca.OrdemExibicao
		response = append(response, item)
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Error().Err(err).Msg("Failed to encode operator plazas")
	}
}

// GetPracaOperacaoContext returns the already-authorized plaza/store context
// injected by RequirePracaAccess. It does not perform another authorization check.
func (h *Handler) GetPracaOperacaoContext(w http.ResponseWriter, r *http.Request) {
	access, ok := auth.GetPracaAccess(r)
	if !ok || access == nil || !access.Allowed || access.Praca == nil || access.Loja == nil {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	lojaID, err := uuid.Parse(chi.URLParam(r, "loja_id"))
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}
	if access.Loja.ID != lojaID || access.Praca.LojaID != lojaID {
		http.Error(w, "Plaza not found", http.StatusNotFound)
		return
	}
	response := PracaOperacaoContextResponse{}
	response.Loja.ID = access.Loja.ID
	response.Loja.Nome = access.Loja.Nome
	response.Loja.Codigo = access.Loja.Codigo
	response.Praca.ID = access.Praca.ID
	response.Praca.Nome = access.Praca.Nome
	response.Praca.Cor = access.Praca.Cor.String
	response.Praca.OrdemExibicao = access.Praca.OrdemExibicao
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Error().Err(err).Msg("Failed to encode plaza operation context")
	}
}

type PracaResponse struct {
	ID            uuid.UUID `json:"id"`
	LojaID        uuid.UUID `json:"loja_id"`
	Nome          string    `json:"nome"`
	Descricao     *string   `json:"descricao,omitempty"`
	Cor           *string   `json:"cor,omitempty"`
	OrdemExibicao int       `json:"ordem_exibicao"`
	Ativa         bool      `json:"ativa"`
	CriadoEm      string    `json:"criado_em"`
	AtualizadoEm  string    `json:"atualizado_em"`
}

var hexColorRegex = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func toPracaResponse(p querier.Praca) PracaResponse {
	var descricao, cor *string
	if p.Descricao.Valid {
		descricao = &p.Descricao.String
	}
	if p.Cor.Valid {
		cor = &p.Cor.String
	}
	return PracaResponse{
		ID:            p.ID,
		LojaID:        p.LojaID,
		Nome:          p.Nome,
		Descricao:     descricao,
		Cor:           cor,
		OrdemExibicao: int(p.OrdemExibicao),
		Ativa:         p.Ativa,
		CriadoEm:      p.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm:  p.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (h *Handler) CreatePraca(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	lojaIDStr := chi.URLParam(r, "loja_id")
	lojaID, err := uuid.Parse(lojaIDStr)
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}

	// Autoriza criação de praça apenas dentro do escopo de loja do usuário.
	loja, err := h.authSvc.AuthorizePracaManagementLoja(r.Context(), claims.UsuarioID, lojaID)
	if err != nil {
		writePracaLojaAuthorizationError(w, err)
		return
	}
	if !loja.Ativo {
		http.Error(w, "Cannot create plazas for an inactive store", http.StatusConflict)
		return
	}

	var req CreatePracaRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid create praca request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validations
	if req.Nome == "" {
		http.Error(w, "Nome is required", http.StatusBadRequest)
		return
	}
	if len(req.Nome) > 100 {
		http.Error(w, "Nome must be at most 100 characters", http.StatusBadRequest)
		return
	}
	if req.OrdemExibicao < 0 {
		http.Error(w, "Ordem_exibicao must be >= 0", http.StatusBadRequest)
		return
	}
	if req.Cor != nil && *req.Cor != "" && !hexColorRegex.MatchString(*req.Cor) {
		http.Error(w, "Cor must be a valid hex color (e.g., #FF5733)", http.StatusBadRequest)
		return
	}

	ativa := true
	if req.Ativa != nil {
		ativa = *req.Ativa
	}

	// Check for duplicate nome in same loja
	existing, err := h.querier.GetPracaByLojaAndNome(r.Context(), querier.GetPracaByLojaAndNomeParams{
		LojaID: lojaID,
		Nome:   req.Nome,
	})
	if err == nil && existing.ID != uuid.Nil {
		http.Error(w, "Praca with this nome already exists in this loja", http.StatusConflict)
		return
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, sql.ErrNoRows) {
		log.Error().Err(err).Msg("Failed to check praca name uniqueness")
		http.Error(w, "Failed to create praca", http.StatusInternalServerError)
		return
	}

	var descricao, cor pgtype.Text
	if req.Descricao != nil {
		descricao = pgtype.Text{String: *req.Descricao, Valid: true}
	}
	if req.Cor != nil {
		cor = pgtype.Text{String: *req.Cor, Valid: true}
	}

	praca, err := h.querier.CreatePraca(r.Context(), querier.CreatePracaParams{
		LojaID:        lojaID,
		Nome:          req.Nome,
		Descricao:     descricao,
		Cor:           cor,
		OrdemExibicao: int32(req.OrdemExibicao),
		Ativa:         ativa,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to create praca")
		http.Error(w, "Failed to create praca", http.StatusInternalServerError)
		return
	}

	pracaID := praca.ID
	h.recordAuditFromRequest(r, "praca.criar", "praca", &pracaID, map[string]any{
		"nome":    praca.Nome,
		"loja_id": praca.LojaID.String(),
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(toPracaResponse(praca))
}

func (h *Handler) ListPracas(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	lojaIDStr := chi.URLParam(r, "loja_id")
	lojaID, err := uuid.Parse(lojaIDStr)
	if err != nil {
		http.Error(w, "Invalid loja_id", http.StatusBadRequest)
		return
	}

	if _, err := h.authSvc.AuthorizePracaManagementLoja(r.Context(), claims.UsuarioID, lojaID); err != nil {
		writePracaLojaAuthorizationError(w, err)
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

	pracas, err := h.querier.ListPracasByLoja(r.Context(), querier.ListPracasByLojaParams{
		LojaID: lojaID,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to list pracas")
		http.Error(w, "Failed to list pracas", http.StatusInternalServerError)
		return
	}

	response := make([]PracaResponse, len(pracas))
	for i, p := range pracas {
		response[i] = toPracaResponse(p)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// ListPracasParaOperador returns active plazas within the caller's current
// usuario.gerenciar scope for operator provisioning.
func (h *Handler) ListPracasParaOperador(w http.ResponseWriter, r *http.Request) {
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
	loja, err := h.authSvc.AuthorizeLojaRead(r.Context(), claims.UsuarioID, lojaID, "usuario.gerenciar")
	if err != nil {
		writePracaLojaAuthorizationError(w, err)
		return
	}
	if !loja.Ativo {
		http.Error(w, "Store is inactive", http.StatusConflict)
		return
	}
	pracas, err := h.querier.ListPracasAtivasByLoja(r.Context(), lojaID)
	if err != nil {
		log.Error().Err(err).Str("loja_id", lojaID.String()).Msg("Failed to list active plazas for operator provisioning")
		http.Error(w, "Failed to list plazas", http.StatusInternalServerError)
		return
	}
	response := make([]PracaResponse, len(pracas))
	for i, praca := range pracas {
		response[i] = toPracaResponse(praca)
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Error().Err(err).Msg("Failed to encode active plazas")
	}
}

func (h *Handler) GetPraca(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	pracaIDStr := chi.URLParam(r, "praca_id")
	pracaID, err := uuid.Parse(pracaIDStr)
	if err != nil {
		http.Error(w, "Invalid praca_id", http.StatusBadRequest)
		return
	}

	praca, err := h.querier.GetPraca(r.Context(), pracaID)
	if err != nil {
		log.Debug().Err(err).Str("praca_id", pracaIDStr).Msg("Praca not found")
		http.Error(w, "Praca not found", http.StatusNotFound)
		return
	}

	// Autoriza leitura apenas dentro do escopo de loja do usuário.
	if _, err := h.authSvc.AuthorizePracaManagementLoja(r.Context(), claims.UsuarioID, praca.LojaID); err != nil {
		writePracaLojaAuthorizationError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(toPracaResponse(praca))
}

func (h *Handler) UpdatePraca(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	pracaIDStr := chi.URLParam(r, "praca_id")
	pracaID, err := uuid.Parse(pracaIDStr)
	if err != nil {
		http.Error(w, "Invalid praca_id", http.StatusBadRequest)
		return
	}

	// Get existing praca
	praca, err := h.querier.GetPraca(r.Context(), pracaID)
	if err != nil {
		log.Debug().Err(err).Str("praca_id", pracaIDStr).Msg("Praca not found")
		http.Error(w, "Praca not found", http.StatusNotFound)
		return
	}

	// Autoriza alteração apenas dentro do escopo de loja do usuário.
	if _, err := h.authSvc.AuthorizePracaManagementLoja(r.Context(), claims.UsuarioID, praca.LojaID); err != nil {
		writePracaLojaAuthorizationError(w, err)
		return
	}

	var req UpdatePracaRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid update praca request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validations
	if req.Nome != nil {
		if *req.Nome == "" {
			http.Error(w, "Nome cannot be empty", http.StatusBadRequest)
			return
		}
		if len(*req.Nome) > 100 {
			http.Error(w, "Nome must be at most 100 characters", http.StatusBadRequest)
			return
		}
	}
	if req.OrdemExibicao != nil && *req.OrdemExibicao < 0 {
		http.Error(w, "Ordem_exibicao must be >= 0", http.StatusBadRequest)
		return
	}
	if req.Cor != nil && *req.Cor != "" && !hexColorRegex.MatchString(*req.Cor) {
		http.Error(w, "Cor must be a valid hex color (e.g., #FF5733)", http.StatusBadRequest)
		return
	}

	// Check for duplicate nome in same loja (if nome is being changed)
	if req.Nome != nil && *req.Nome != praca.Nome {
		existing, err := h.querier.GetPracaByLojaAndNome(r.Context(), querier.GetPracaByLojaAndNomeParams{
			LojaID: praca.LojaID,
			Nome:   *req.Nome,
		})
		if err == nil && existing.ID != uuid.Nil {
			http.Error(w, "Praca with this nome already exists in this loja", http.StatusConflict)
			return
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, sql.ErrNoRows) {
			log.Error().Err(err).Msg("Failed to check praca name uniqueness")
			http.Error(w, "Failed to update praca", http.StatusInternalServerError)
			return
		}
	}

	// Build update params
	nome := praca.Nome
	if req.Nome != nil {
		nome = *req.Nome
	}

	var descricao pgtype.Text
	if req.Descricao != nil {
		descricao = pgtype.Text{String: *req.Descricao, Valid: true}
	} else if praca.Descricao.Valid {
		descricao = praca.Descricao
	}

	var cor pgtype.Text
	if req.Cor != nil {
		cor = pgtype.Text{String: *req.Cor, Valid: true}
	} else if praca.Cor.Valid {
		cor = praca.Cor
	}

	ordemExibicao := praca.OrdemExibicao
	if req.OrdemExibicao != nil {
		ordemExibicao = int32(*req.OrdemExibicao)
	}

	ativa := praca.Ativa
	if req.Ativa != nil {
		ativa = *req.Ativa
	}

	updatedPraca, err := h.querier.UpdatePraca(r.Context(), querier.UpdatePracaParams{
		ID:            pracaID,
		LojaID:        praca.LojaID,
		Nome:          nome,
		Descricao:     descricao,
		Cor:           cor,
		OrdemExibicao: ordemExibicao,
		Ativa:         ativa,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to update praca")
		http.Error(w, "Failed to update praca", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(toPracaResponse(updatedPraca))
}

func (h *Handler) DeletePraca(w http.ResponseWriter, r *http.Request) {
	// Soft-delete: marca como inativa em vez de remover (FK constraint)
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	pracaIDStr := chi.URLParam(r, "praca_id")
	pracaID, err := uuid.Parse(pracaIDStr)
	if err != nil {
		http.Error(w, "Invalid praca_id", http.StatusBadRequest)
		return
	}

	// Get existing praca
	praca, err := h.querier.GetPraca(r.Context(), pracaID)
	if err != nil {
		log.Debug().Err(err).Str("praca_id", pracaIDStr).Msg("Praca not found")
		http.Error(w, "Praca not found", http.StatusNotFound)
		return
	}

	// Autoriza desativação apenas dentro do escopo de loja do usuário.
	if _, err := h.authSvc.AuthorizePracaManagementLoja(r.Context(), claims.UsuarioID, praca.LojaID); err != nil {
		writePracaLojaAuthorizationError(w, err)
		return
	}

	// Verifica se há tickets ativos vinculados a esta praça
	activeCount, err := h.querier.CountActiveTicketPracasByPraca(r.Context(), pracaID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to check active ticket pracas")
		http.Error(w, "Failed to delete praca", http.StatusInternalServerError)
		return
	}
	if activeCount > 0 {
		http.Error(w, "Cannot delete praca: there are active tickets linked to this praca", http.StatusConflict)
		return
	}

	// Soft-delete: marca como inativa (evita FK constraint com ticket_pracas)
	_, err = h.querier.UpdatePraca(r.Context(), querier.UpdatePracaParams{
		ID:            pracaID,
		LojaID:        praca.LojaID,
		Nome:          praca.Nome,
		Descricao:     praca.Descricao,
		Cor:           praca.Cor,
		OrdemExibicao: praca.OrdemExibicao,
		Ativa:         false,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to soft-delete praca")
		http.Error(w, "Failed to delete praca", http.StatusInternalServerError)
		return
	}

	h.recordAuditFromRequest(r, "praca.desativar", "praca", &pracaID, map[string]any{
		"nome":    praca.Nome,
		"loja_id": praca.LojaID.String(),
	})

	w.WriteHeader(http.StatusNoContent)
}
