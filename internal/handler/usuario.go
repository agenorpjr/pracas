package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"
)

type CreateUsuarioRequest struct {
	LojaID *uuid.UUID `json:"loja_id,omitempty"`
	Nome   string     `json:"nome"`
	Email  string     `json:"email"`
	Senha  string     `json:"senha"`
}

type UpdateUsuarioRequest struct {
	LojaID *uuid.UUID `json:"loja_id,omitempty"`
	Nome   string     `json:"nome"`
	Email  string     `json:"email"`
	Ativo  *bool      `json:"ativo,omitempty"`
}

func toUsuarioResponse(u querier.Usuario) UsuarioResponse {
	var lojaID *uuid.UUID
	if u.LojaID.Valid {
		var uid uuid.UUID
		copy(uid[:], u.LojaID.Bytes[:])
		lojaID = &uid
	}

	return UsuarioResponse{
		ID:           u.ID,
		EmpresaID:    u.EmpresaID,
		LojaID:       lojaID,
		Nome:         u.Nome,
		Email:        u.Email,
		Ativo:        u.Ativo,
		CriadoEm:     u.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm: u.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (h *Handler) CreateUsuario(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req CreateUsuarioRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid create usuario request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Nome == "" || req.Email == "" || req.Senha == "" {
		http.Error(w, "Nome, email and senha are required", http.StatusBadRequest)
		return
	}

	// Hash password
	senhaHash, err := bcrypt.GenerateFromPassword([]byte(req.Senha), bcrypt.DefaultCost)
	if err != nil {
		log.Error().Err(err).Msg("Failed to hash password")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	var lojaID pgtype.UUID
	if req.LojaID != nil {
		lojaID = pgtype.UUID{Bytes: *req.LojaID, Valid: true}
	}

	usuario, err := h.querier.CreateUsuario(r.Context(), querier.CreateUsuarioParams{
		EmpresaID: claims.EmpresaID,
		LojaID:    lojaID,
		Nome:      req.Nome,
		Email:     req.Email,
		SenhaHash: string(senhaHash),
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to create usuario")
		http.Error(w, "Failed to create usuario", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(toUsuarioResponse(usuario))
}

func (h *Handler) ListUsuarios(w http.ResponseWriter, r *http.Request) {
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

	usuarios, err := h.querier.ListUsuarios(r.Context(), querier.ListUsuariosParams{
		EmpresaID: claims.EmpresaID,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to list usuarios")
		http.Error(w, "Failed to list usuarios", http.StatusInternalServerError)
		return
	}

	response := make([]UsuarioResponse, len(usuarios))
	for i, u := range usuarios {
		response[i] = toUsuarioResponse(u)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}
