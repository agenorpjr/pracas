package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"
)

type CreateUsuarioRequest struct {
	Papel  string     `json:"papel,omitempty"` // "OPERADOR" ou "PAINEL" — se vazio, usa PAINEL como padrão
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

type CreateOperadorRequest struct {
	LojaID   uuid.UUID   `json:"loja_id"`
	PracaIDs []uuid.UUID `json:"praca_ids"`
	Nome     string      `json:"nome"`
	Email    string      `json:"email"`
	Senha    string      `json:"senha"`
}

type CreateOperadorResponse struct {
	Usuario  UsuarioResponse `json:"usuario"`
	LojaID   uuid.UUID       `json:"loja_id"`
	PracaIDs []uuid.UUID     `json:"praca_ids"`
}

type CreatePainelViewerRequest struct {
	LojaID uuid.UUID `json:"loja_id"`
	Nome   string    `json:"nome"`
	Email  string    `json:"email"`
	Senha  string    `json:"senha"`
}

type UpdateUsuarioAdminRequest struct {
	Papel    string      `json:"papel,omitempty"`     // "OPERADOR" ou "PAINEL" — redefine o papel do usuário
	LojaID   *uuid.UUID  `json:"loja_id,omitempty"`   // reatribui a loja do usuário
	PracaIDs []uuid.UUID `json:"praca_ids,omitempty"` // praças autorizadas (OPERADOR); substitui os vínculos
	Nome     string      `json:"nome"`
	Email    string      `json:"email"`
	Senha    string      `json:"senha,omitempty"`
	Ativo    *bool       `json:"ativo,omitempty"`
}

// CreateOperador provisions a least-privilege operator scoped to one store
// and explicitly linked to the selected plazas, atomically.
func (h *Handler) CreateOperador(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	var req CreateOperadorRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	req.Nome = strings.TrimSpace(req.Nome)
	req.Email = strings.TrimSpace(req.Email)
	if req.Nome == "" || req.Email == "" || req.LojaID == uuid.Nil || len(req.PracaIDs) == 0 {
		http.Error(w, "Nome, email, senha, loja_id and praca_ids are required", http.StatusBadRequest)
		return
	}
	if len(req.Nome) > 255 || len(req.Email) > 255 {
		http.Error(w, "Nome/email length is invalid", http.StatusBadRequest)
		return
	}
	if err := validateTenantPassword(req.Senha); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	parsedEmail, err := mail.ParseAddress(req.Email)
	if err != nil || parsedEmail.Address != req.Email {
		http.Error(w, "Invalid email", http.StatusBadRequest)
		return
	}
	loja, err := h.authSvc.AuthorizeLojaRead(r.Context(), claims.UsuarioID, req.LojaID, "usuario.gerenciar")
	if err != nil {
		writePracaLojaAuthorizationError(w, err)
		return
	}
	if !loja.Ativo {
		http.Error(w, "Cannot create an operator for an inactive store", http.StatusConflict)
		return
	}
	uniquePracas := make(map[uuid.UUID]struct{}, len(req.PracaIDs))
	for _, pracaID := range req.PracaIDs {
		if pracaID == uuid.Nil {
			http.Error(w, "Invalid praca_id", http.StatusBadRequest)
			return
		}
		if _, exists := uniquePracas[pracaID]; exists {
			http.Error(w, "Duplicate praca_id", http.StatusBadRequest)
			return
		}
		uniquePracas[pracaID] = struct{}{}
	}
	pracas, err := h.querier.GetPracasByIds(r.Context(), querier.GetPracasByIdsParams{Column1: req.PracaIDs, LojaID: req.LojaID})
	if err != nil {
		log.Error().Err(err).Msg("Failed to validate operator plazas")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	if len(pracas) != len(req.PracaIDs) {
		http.Error(w, "One or more plazas are inactive or outside this store", http.StatusBadRequest)
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Senha), bcrypt.DefaultCost)
	if err != nil {
		log.Error().Err(err).Msg("Failed to hash operator password")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	queries, ok := h.querier.(*querier.Queries)
	if !ok || h.db == nil {
		http.Error(w, "Operator provisioning is unavailable", http.StatusInternalServerError)
		return
	}
	tx, err := h.db.Begin(r.Context())
	if err != nil {
		log.Error().Err(err).Msg("Failed to begin operator provisioning transaction")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())
	qtx := queries.WithTx(tx)
	storeUUID := pgtype.UUID{Bytes: req.LojaID, Valid: true}
	usuario, err := qtx.CreateUsuario(r.Context(), querier.CreateUsuarioParams{
		EmpresaID: claims.EmpresaID, LojaID: storeUUID, Nome: req.Nome, Email: req.Email, SenhaHash: string(passwordHash),
	})
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			http.Error(w, "An account with this email already exists in this company", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to create operator user")
		http.Error(w, "Failed to create operator", http.StatusInternalServerError)
		return
	}
	// Usar papel fixo OPERADOR por empresa (migration 000011)
	papel, err := qtx.GetPapelByNome(r.Context(), querier.GetPapelByNomeParams{
		EmpresaID: claims.EmpresaID, Nome: "OPERADOR",
	})
	if err != nil {
		log.Error().Err(err).Msg("Fixed OPERADOR role not found")
		http.Error(w, "Failed to create operator", http.StatusInternalServerError)
		return
	}
	permissao, err := qtx.GetPermissaoByChave(r.Context(), "ticket.operar")
	if err != nil {
		log.Error().Err(err).Msg("Failed to load ticket.operar permission")
		http.Error(w, "Failed to create operator", http.StatusInternalServerError)
		return
	}
	if err := qtx.AddPermissaoToPapel(r.Context(), querier.AddPermissaoToPapelParams{PapelID: papel.ID, PermissaoID: permissao.ID}); err != nil {
		log.Error().Err(err).Msg("Failed to grant ticket.operar to operator")
		http.Error(w, "Failed to create operator", http.StatusInternalServerError)
		return
	}
	if err := qtx.AddPapelScopedToUsuario(r.Context(), querier.AddPapelScopedToUsuarioParams{UsuarioID: usuario.ID, PapelID: papel.ID, LojaID: storeUUID}); err != nil {
		log.Error().Err(err).Msg("Failed to scope operator role to store")
		http.Error(w, "Failed to create operator", http.StatusInternalServerError)
		return
	}
	for _, pracaID := range req.PracaIDs {
		if err := qtx.CreateUsuarioPraca(r.Context(), querier.CreateUsuarioPracaParams{UsuarioID: usuario.ID, PracaID: pracaID}); err != nil {
			log.Error().Err(err).Str("praca_id", pracaID.String()).Msg("Failed to link operator to plaza")
			http.Error(w, "Failed to create operator", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Error().Err(err).Msg("Failed to commit operator provisioning")
		http.Error(w, "Failed to create operator", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(CreateOperadorResponse{Usuario: toUsuarioResponse(usuario), LojaID: req.LojaID, PracaIDs: req.PracaIDs}); err != nil {
		log.Error().Err(err).Msg("Failed to encode operator response")
	}
}

// CreatePainelViewer creates a user whose only grant is store-scoped
// painel.visualizar. The store boundary is also stored in usuarios.loja_id.
func (h *Handler) CreatePainelViewer(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	var req CreatePainelViewerRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	req.Nome = strings.TrimSpace(req.Nome)
	req.Email = strings.TrimSpace(req.Email)
	if req.Nome == "" || req.Email == "" || req.LojaID == uuid.Nil {
		http.Error(w, "Nome, email, senha and loja_id are required", http.StatusBadRequest)
		return
	}
	if len(req.Nome) > 255 || len(req.Email) > 255 {
		http.Error(w, "Nome/email length is invalid", http.StatusBadRequest)
		return
	}
	if err := validateTenantPassword(req.Senha); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	parsedEmail, err := mail.ParseAddress(req.Email)
	if err != nil || parsedEmail.Address != req.Email {
		http.Error(w, "Invalid email", http.StatusBadRequest)
		return
	}
	loja, err := h.authSvc.AuthorizeLojaRead(r.Context(), claims.UsuarioID, req.LojaID, "usuario.gerenciar")
	if err != nil {
		writePracaLojaAuthorizationError(w, err)
		return
	}
	if !loja.Ativo {
		http.Error(w, "Cannot create a panel viewer for an inactive store", http.StatusConflict)
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Senha), bcrypt.DefaultCost)
	if err != nil {
		log.Error().Err(err).Msg("Failed to hash panel viewer password")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	queries, ok := h.querier.(*querier.Queries)
	if !ok || h.db == nil {
		http.Error(w, "Panel viewer provisioning is unavailable", http.StatusInternalServerError)
		return
	}
	tx, err := h.db.Begin(r.Context())
	if err != nil {
		log.Error().Err(err).Msg("Failed to begin panel viewer provisioning transaction")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())
	qtx := queries.WithTx(tx)
	storeUUID := pgtype.UUID{Bytes: req.LojaID, Valid: true}
	usuario, err := qtx.CreateUsuario(r.Context(), querier.CreateUsuarioParams{
		EmpresaID: claims.EmpresaID, LojaID: storeUUID, Nome: req.Nome, Email: req.Email, SenhaHash: string(passwordHash),
	})
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			http.Error(w, "An account with this email already exists in this company", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to create panel viewer user")
		http.Error(w, "Failed to create panel viewer", http.StatusInternalServerError)
		return
	}
	// Usar papel fixo PAINEL por empresa (migration 000011)
	papel, err := qtx.GetPapelByNome(r.Context(), querier.GetPapelByNomeParams{
		EmpresaID: claims.EmpresaID, Nome: "PAINEL",
	})
	if err != nil {
		log.Error().Err(err).Msg("Fixed PAINEL role not found")
		http.Error(w, "Failed to create panel viewer", http.StatusInternalServerError)
		return
	}
	permissao, err := qtx.GetPermissaoByChave(r.Context(), "painel.visualizar")
	if err != nil {
		log.Error().Err(err).Msg("Failed to load painel.visualizar permission")
		http.Error(w, "Failed to create panel viewer", http.StatusInternalServerError)
		return
	}
	if err := qtx.AddPermissaoToPapel(r.Context(), querier.AddPermissaoToPapelParams{PapelID: papel.ID, PermissaoID: permissao.ID}); err != nil {
		log.Error().Err(err).Msg("Failed to grant painel.visualizar to panel viewer")
		http.Error(w, "Failed to create panel viewer", http.StatusInternalServerError)
		return
	}
	if err := qtx.AddPapelScopedToUsuario(r.Context(), querier.AddPapelScopedToUsuarioParams{UsuarioID: usuario.ID, PapelID: papel.ID, LojaID: storeUUID}); err != nil {
		log.Error().Err(err).Msg("Failed to scope panel viewer role to store")
		http.Error(w, "Failed to create panel viewer", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		log.Error().Err(err).Msg("Failed to commit panel viewer provisioning")
		http.Error(w, "Failed to create panel viewer", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(toUsuarioResponse(usuario)); err != nil {
		log.Error().Err(err).Msg("Failed to encode panel viewer response")
	}
}

func (h *Handler) UpdateUsuarioAdmin(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	usuarioID, err := uuid.Parse(chi.URLParam(r, "usuario_id"))
	if err != nil {
		http.Error(w, "Invalid usuario_id", http.StatusBadRequest)
		return
	}
	var req UpdateUsuarioAdminRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	req.Nome = strings.TrimSpace(req.Nome)
	req.Email = strings.TrimSpace(req.Email)
	req.Papel = strings.TrimSpace(req.Papel)

	// Validar papel se informado
	if req.Papel != "" && req.Papel != "OPERADOR" && req.Papel != "PAINEL" {
		http.Error(w, "papel must be OPERADOR or PAINEL", http.StatusBadRequest)
		return
	}

	// LojaID é obrigatório quando papel é OPERADOR ou PAINEL
	if (req.Papel == "OPERADOR" || req.Papel == "PAINEL") && req.LojaID == nil {
		http.Error(w, "loja_id is required when changing to OPERADOR/PAINEL role", http.StatusBadRequest)
		return
	}

	hasProfile := req.Nome != "" || req.Email != "" || req.Papel != "" || req.LojaID != nil
	if hasProfile && (req.Nome == "" || req.Email == "" || len(req.Nome) > 255 || len(req.Email) > 255) {
		http.Error(w, "Nome and email are required and must be at most 255 characters", http.StatusBadRequest)
		return
	}
	if req.Senha != "" && len([]byte(req.Senha)) > maxPasswordLen {
		http.Error(w, "Senha must be at most 72 bytes", http.StatusBadRequest)
		return
	}
	if !hasProfile && req.Senha == "" && req.Ativo == nil && req.Papel == "" && req.LojaID == nil {
		http.Error(w, "Provide at least one field to update", http.StatusBadRequest)
		return
	}
	if hasProfile {
		parsedEmail, err := mail.ParseAddress(req.Email)
		if err != nil || parsedEmail.Address != req.Email {
			http.Error(w, "Invalid email", http.StatusBadRequest)
			return
		}
	}
	// Praças autorizadas só fazem sentido para OPERADOR. Quando informadas,
	// precisam pertencer à loja alvo (req.LojaID é obrigatório para OPERADOR).
	if req.Papel == "OPERADOR" && req.PracaIDs != nil {
		if len(req.PracaIDs) == 0 {
			http.Error(w, "praca_ids is required for OPERADOR", http.StatusBadRequest)
			return
		}
		pracas, err := h.querier.GetPracasByIds(r.Context(), querier.GetPracasByIdsParams{Column1: req.PracaIDs, LojaID: *req.LojaID})
		if err != nil {
			log.Error().Err(err).Msg("Failed to validate usuario plazas")
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		if len(pracas) != len(req.PracaIDs) {
			http.Error(w, "One or more plazas are inactive or outside this store", http.StatusBadRequest)
			return
		}
	}
	usuario, err := h.querier.GetUsuario(r.Context(), usuarioID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		log.Error().Err(err).Msg("Failed to load panel viewer")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	if usuario.EmpresaID != claims.EmpresaID {
		http.NotFound(w, r)
		return
	}
	if err := h.authorizeUsuarioManagement(r, claims.UsuarioID, usuario); err != nil {
		writeUsuarioManagementAuthorizationError(w, err)
		return
	}
	// A política de senha depende do alvo: o super-admin mantém 12+; usuários
	// de tenant aceitam o PIN curto (6+).
	if req.Senha != "" {
		if err := validatePasswordForUser(usuario, req.Senha); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	if req.Ativo != nil && !*req.Ativo && usuario.ID == claims.UsuarioID {
		http.Error(w, "Cannot deactivate your own account", http.StatusForbidden)
		return
	}
	if !hasProfile {
		req.Nome = usuario.Nome
		req.Email = usuario.Email
	}
	ativo := usuario.Ativo
	if req.Ativo != nil {
		ativo = *req.Ativo
	}
	var passwordHash string
	if req.Senha != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(req.Senha), bcrypt.DefaultCost)
		if err != nil {
			log.Error().Err(err).Msg("Failed to hash usuario password")
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		passwordHash = string(hash)
	}
	queries, ok := h.querier.(*querier.Queries)
	if !ok || h.db == nil {
		http.Error(w, "User management is unavailable", http.StatusInternalServerError)
		return
	}
	tx, err := h.db.Begin(r.Context())
	if err != nil {
		log.Error().Err(err).Msg("Failed to begin usuario update transaction")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())
	qtx := queries.WithTx(tx)
	// Determinar nova loja_id
	novaLojaID := usuario.LojaID
	if req.LojaID != nil {
		// Validar escopo da loja
		_, err := h.authSvc.AuthorizeLojaRead(r.Context(), claims.UsuarioID, *req.LojaID, "usuario.gerenciar")
		if err != nil {
			writeUsuarioManagementAuthorizationError(w, err)
			return
		}
		novaLojaID = pgtype.UUID{Bytes: *req.LojaID, Valid: true}
	}

	updated, err := qtx.UpdateUsuario(r.Context(), querier.UpdateUsuarioParams{
		ID: usuario.ID, EmpresaID: usuario.EmpresaID, LojaID: novaLojaID,
		Nome: req.Nome, Email: req.Email, Ativo: ativo,
	})
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			http.Error(w, "An account with this email already exists in this company", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to update usuario")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	if passwordHash != "" {
		if err := qtx.UpdateUsuarioSenha(r.Context(), querier.UpdateUsuarioSenhaParams{
			ID: usuario.ID, EmpresaID: usuario.EmpresaID, SenhaHash: passwordHash,
		}); err != nil {
			log.Error().Err(err).Msg("Failed to update usuario password")
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
	}
	// Trocar papel se solicitado
	if req.Papel != "" {
		papel, err := qtx.GetPapelByNome(r.Context(), querier.GetPapelByNomeParams{
			EmpresaID: claims.EmpresaID, Nome: req.Papel,
		})
		if err != nil {
			log.Error().Err(err).Msg("Fixed role not found")
			http.Error(w, "Role not found", http.StatusBadRequest)
			return
		}

		// Remover papéis antigos OPERADOR/PAINEL deste usuário
		_ = qtx.RemovePapelByNomeFromUsuario(r.Context(), querier.RemovePapelByNomeFromUsuarioParams{
			UsuarioID: usuario.ID, EmpresaID: claims.EmpresaID, Nome: "OPERADOR",
		})
		_ = qtx.RemovePapelByNomeFromUsuario(r.Context(), querier.RemovePapelByNomeFromUsuarioParams{
			UsuarioID: usuario.ID, EmpresaID: claims.EmpresaID, Nome: "PAINEL",
		})

		// Adicionar novo papel com escopo
		storeUUID := pgtype.UUID{Bytes: *req.LojaID, Valid: true}
		if err := qtx.AddPapelScopedToUsuario(r.Context(), querier.AddPapelScopedToUsuarioParams{
			UsuarioID: updated.ID, PapelID: papel.ID, LojaID: storeUUID,
		}); err != nil {
			log.Error().Err(err).Msg("Failed to assign new role")
			http.Error(w, "Failed to update usuario", http.StatusInternalServerError)
			return
		}
	}

	// Reatribuir praças autorizadas (operador) ou limpar vínculos (painel).
	if req.Papel == "PAINEL" {
		if err := qtx.DeleteUsuarioPracasByUsuario(r.Context(), usuario.ID); err != nil {
			log.Error().Err(err).Msg("Failed to clear usuario pracas")
			http.Error(w, "Failed to update usuario", http.StatusInternalServerError)
			return
		}
	} else if req.PracaIDs != nil {
		if err := qtx.DeleteUsuarioPracasByUsuario(r.Context(), usuario.ID); err != nil {
			log.Error().Err(err).Msg("Failed to clear usuario pracas")
			http.Error(w, "Failed to update usuario", http.StatusInternalServerError)
			return
		}
		for _, pracaID := range req.PracaIDs {
			if err := qtx.CreateUsuarioPraca(r.Context(), querier.CreateUsuarioPracaParams{UsuarioID: usuario.ID, PracaID: pracaID}); err != nil {
				log.Error().Err(err).Str("praca_id", pracaID.String()).Msg("Failed to link usuario to praca")
				http.Error(w, "Failed to update usuario", http.StatusInternalServerError)
				return
			}
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		log.Error().Err(err).Msg("Failed to commit usuario update")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	updatedID := updated.ID
	h.recordAuditFromRequest(r, "usuario.atualizar", "usuario", &updatedID, map[string]any{
		"email": updated.Email,
		"ativo": updated.Ativo,
	})

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(toUsuarioResponse(updated)); err != nil {
		log.Error().Err(err).Msg("Failed to encode updated usuario")
	}
}

func (h *Handler) authorizeUsuarioManagement(r *http.Request, managerID uuid.UUID, target querier.Usuario) error {
	if target.LojaID.Valid {
		var lojaID uuid.UUID
		copy(lojaID[:], target.LojaID.Bytes[:])
		_, err := h.authSvc.AuthorizeLojaRead(r.Context(), managerID, lojaID, "usuario.gerenciar")
		return err
	}
	return h.authSvc.AuthorizeGlobalPermission(r.Context(), managerID, "usuario.gerenciar")
}

func writeUsuarioManagementAuthorizationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrSemPermissaoLoja), errors.Is(err, auth.ErrSemPermissaoPraca):
		http.Error(w, "Forbidden: insufficient permissions", http.StatusForbidden)
	case errors.Is(err, auth.ErrLojaNaoEncontrada), errors.Is(err, auth.ErrLojaForaEscopo):
		http.Error(w, "User not found", http.StatusNotFound)
	default:
		log.Error().Err(err).Msg("Failed to authorize usuario management")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

func toUsuarioResponse(u querier.Usuario) UsuarioResponse {
	var lojaID *uuid.UUID
	if u.LojaID.Valid {
		var uid uuid.UUID
		copy(uid[:], u.LojaID.Bytes[:])
		lojaID = &uid
	}

	return UsuarioResponse{
		ID:              u.ID,
		EmpresaID:       u.EmpresaID,
		LojaID:          lojaID,
		Nome:            u.Nome,
		Email:           u.Email,
		Ativo:           u.Ativo,
		IsPlatformAdmin: u.IsPlatformAdmin,
		CriadoEm:        u.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm:    u.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (h *Handler) CreateUsuario(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req CreateUsuarioRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid create usuario request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	req.Nome = strings.TrimSpace(req.Nome)
	req.Email = strings.TrimSpace(req.Email)
	if req.Nome == "" || req.Email == "" || req.Senha == "" {
		http.Error(w, "Nome, email and senha are required", http.StatusBadRequest)
		return
	}

	// Validar papel: se não informado, usa PAINEL como padrão
	papelNome := strings.TrimSpace(req.Papel)
	if papelNome == "" {
		papelNome = "PAINEL"
	}
	if papelNome != "OPERADOR" && papelNome != "PAINEL" {
		http.Error(w, "papel must be OPERADOR or PAINEL", http.StatusBadRequest)
		return
	}

	// LojaID é obrigatório quando o papel é OPERADOR ou PAINEL
	if (papelNome == "OPERADOR" || papelNome == "PAINEL") && req.LojaID == nil {
		http.Error(w, "loja_id is required for OPERADOR/PAINEL roles", http.StatusBadRequest)
		return
	}
	if len(req.Nome) > 255 || len(req.Email) > 255 {
		http.Error(w, "Nome/email length is invalid", http.StatusBadRequest)
		return
	}
	if err := validateTenantPassword(req.Senha); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	parsedEmail, err := mail.ParseAddress(req.Email)
	if err != nil || parsedEmail.Address != req.Email {
		http.Error(w, "Invalid email", http.StatusBadRequest)
		return
	}

	// Escopo: usuário de loja só pode ser criado por quem gerencia aquela loja;
	// usuário global exige concessão global de usuario.gerenciar.
	var lojaID pgtype.UUID
	if req.LojaID != nil {
		loja, err := h.authSvc.AuthorizeLojaRead(r.Context(), claims.UsuarioID, *req.LojaID, "usuario.gerenciar")
		if err != nil {
			writeUsuarioManagementAuthorizationError(w, err)
			return
		}
		if !loja.Ativo {
			http.Error(w, "Cannot create a user for an inactive store", http.StatusConflict)
			return
		}
		lojaID = pgtype.UUID{Bytes: *req.LojaID, Valid: true}
	} else if err := h.authSvc.AuthorizeGlobalPermission(r.Context(), claims.UsuarioID, "usuario.gerenciar"); err != nil {
		writeUsuarioManagementAuthorizationError(w, err)
		return
	}

	// Hash password
	senhaHash, err := bcrypt.GenerateFromPassword([]byte(req.Senha), bcrypt.DefaultCost)
	if err != nil {
		log.Error().Err(err).Msg("Failed to hash password")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	queries, ok := h.querier.(*querier.Queries)
	if !ok || h.db == nil {
		http.Error(w, "User provisioning is unavailable", http.StatusInternalServerError)
		return
	}

	tx, err := h.db.Begin(r.Context())
	if err != nil {
		log.Error().Err(err).Msg("Failed to begin transaction")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())

	qtx := queries.WithTx(tx)

	// Criar usuário
	usuario, err := qtx.CreateUsuario(r.Context(), querier.CreateUsuarioParams{
		EmpresaID: claims.EmpresaID,
		LojaID:    lojaID,
		Nome:      req.Nome,
		Email:     req.Email,
		SenhaHash: string(senhaHash),
	})
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			http.Error(w, "An account with this email already exists in this company", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to create usuario")
		http.Error(w, "Failed to create usuario", http.StatusInternalServerError)
		return
	}

	// Buscar o papel fixo e atribuir ao usuário
	papel, err := qtx.GetPapelByNome(r.Context(), querier.GetPapelByNomeParams{
		EmpresaID: claims.EmpresaID, Nome: papelNome,
	})
	if err != nil {
		log.Error().Err(err).Msg("Fixed role not found")
		http.Error(w, "Failed to create usuario", http.StatusInternalServerError)
		return
	}

	storeUUID := pgtype.UUID{Bytes: *req.LojaID, Valid: true}
	if err := qtx.AddPapelScopedToUsuario(r.Context(), querier.AddPapelScopedToUsuarioParams{
		UsuarioID: usuario.ID, PapelID: papel.ID, LojaID: storeUUID,
	}); err != nil {
		log.Error().Err(err).Msg("Failed to assign role to usuario")
		http.Error(w, "Failed to create usuario", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		log.Error().Err(err).Msg("Failed to commit usuario creation")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	usuarioID := usuario.ID
	h.recordAuditFromRequest(r, "usuario.criar", "usuario", &usuarioID, map[string]any{
		"email": usuario.Email,
		"papel": req.Papel,
	})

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

	// Otimização 5.8: carregar permissões uma vez e filtrar em memória
	papeisPermissoes, err := h.querier.GetUsuarioPapeisWithPermissoes(r.Context(), claims.UsuarioID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get user roles and permissions")
		http.Error(w, "Failed to list usuarios", http.StatusInternalServerError)
		return
	}

	// Filtra pelo escopo real de gestão de usuários usando permissões pré-carregadas
	response := make([]UsuarioResponse, 0, len(usuarios))
	for _, u := range usuarios {
		if !h.hasUsuarioManagementScope(papeisPermissoes, claims.UsuarioID, u) {
			continue
		}
		item := toUsuarioResponse(u)
		// Papéis e praças vinculadas para pré-preencher a edição no frontend.
		if papeis, err := h.querier.ListPapeisByUsuario(r.Context(), u.ID); err == nil {
			for _, p := range papeis {
				item.Papeis = append(item.Papeis, p.Nome)
			}
		}
		if pracas, err := h.querier.ListPracasByUsuario(r.Context(), u.ID); err == nil {
			for _, p := range pracas {
				item.PracaIDs = append(item.PracaIDs, p.ID)
			}
		}
		response = append(response, item)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// hasUsuarioManagementScope verifica se o gerenciador tem escopo para gerenciar um usuário,
// usando papeisPermissoes já carregados (evita query adicional).
func (h *Handler) hasUsuarioManagementScope(papeisPermissoes []querier.GetUsuarioPapeisWithPermissoesRow, managerID uuid.UUID, target querier.Usuario) bool {
	if target.LojaID.Valid {
		var targetLojaID uuid.UUID
		copy(targetLojaID[:], target.LojaID.Bytes[:])
		return h.authSvc.HasLojaManagementScope(papeisPermissoes, managerID, targetLojaID)
	}
	// Usuário global: verificar permissão usuario.gerenciar global
	for _, pp := range papeisPermissoes {
		if pp.PapelID == uuid.Nil {
			continue
		}
		if pp.PapelNome == "ADMIN" && !pp.LojaID.Valid && pp.PermissaoChave == "usuario.gerenciar" {
			return true
		}
		if pp.PermissaoChave == "usuario.gerenciar" && !pp.LojaID.Valid {
			return true
		}
	}
	return false
}
