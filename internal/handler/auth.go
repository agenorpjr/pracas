package handler

import (
	"encoding/json"
	"net/http"

	"chamada-pracas/internal/auth"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"
)

type LoginRequest struct {
	Email string `json:"email"`
	Senha string `json:"senha"`
}

type LoginResponse struct {
	Token   string          `json:"token"`
	Usuario UsuarioResponse `json:"usuario"`
}

func pgtypeUUIDToUUID(u pgtype.UUID) *uuid.UUID {
	if !u.Valid {
		return nil
	}
	var result uuid.UUID
	copy(result[:], u.Bytes[:])
	return &result
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid login request body")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Email == "" || req.Senha == "" {
		http.Error(w, "Email and senha are required", http.StatusBadRequest)
		return
	}

	// Get user by email (without empresa_id for login)
	usuario, err := h.querier.GetUsuarioByEmailOnly(r.Context(), req.Email)
	if err != nil {
		log.Debug().Err(err).Str("email", req.Email).Msg("User not found")
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(usuario.SenhaHash), []byte(req.Senha)); err != nil {
		log.Debug().Str("email", req.Email).Msg("Invalid password")
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	if !usuario.Ativo {
		http.Error(w, "User is inactive", http.StatusUnauthorized)
		return
	}

	// Get user's roles and permissions
	papeisPermissoes, err := h.querier.GetUsuarioPapeisWithPermissoes(r.Context(), usuario.ID)
	if err != nil {
		log.Error().Err(err).Str("usuario_id", usuario.ID.String()).Msg("Failed to get user roles/permissions")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Extract unique roles and permissions
	papeisMap := make(map[string]bool)
	permissoesMap := make(map[string]bool)
	for _, pp := range papeisPermissoes {
		papeisMap[pp.PapelNome] = true
		permissoesMap[pp.PermissaoChave] = true
	}

	papeis := make([]string, 0, len(papeisMap))
	for p := range papeisMap {
		papeis = append(papeis, p)
	}

	permissoes := make([]string, 0, len(permissoesMap))
	for p := range permissoesMap {
		permissoes = append(permissoes, p)
	}

	// Convert LojaID from pgtype.UUID to *uuid.UUID
	lojaID := pgtypeUUIDToUUID(usuario.LojaID)

	// Generate JWT
	token, err := h.jwtManager.Generate(usuario.ID, usuario.EmpresaID, lojaID, papeis, permissoes)
	if err != nil {
		log.Error().Err(err).Msg("Failed to generate token")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	response := LoginResponse{
		Token: token,
		Usuario: UsuarioResponse{
			ID:           usuario.ID,
			EmpresaID:    usuario.EmpresaID,
			LojaID:       lojaID,
			Nome:         usuario.Nome,
			Email:        usuario.Email,
			Ativo:        usuario.Ativo,
			CriadoEm:     usuario.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
			AtualizadoEm: usuario.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
			Papeis:       papeis,
			Permissoes:   permissoes,
		},
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	response := MeResponse{
		ID:         claims.UsuarioID,
		EmpresaID:  claims.EmpresaID,
		LojaID:     claims.LojaID,
		Papeis:     claims.Papeis,
		Permissoes: claims.Permissoes,
	}

	// Get user details for nome and email
	usuario, err := h.querier.GetUsuario(r.Context(), claims.UsuarioID)
	if err == nil {
		response.Nome = usuario.Nome
		response.Email = usuario.Email
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}
