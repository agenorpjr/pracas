package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"
)

type CreateEmpresaRequest struct {
	Nome string `json:"nome"`
	Cnpj string `json:"cnpj"`
}

// CreateEmpresaComAdminRequest cria a empresa e o seu primeiro administrador
// em uma única transação (fluxo do super-admin de plataforma).
type CreateEmpresaComAdminRequest struct {
	Nome       string `json:"nome"`
	Cnpj       string `json:"cnpj"`
	AdminNome  string `json:"admin_nome"`
	AdminEmail string `json:"admin_email"`
	AdminSenha string `json:"admin_senha"`
}

type UpdateEmpresaAtivoRequest struct {
	Ativo bool `json:"ativo"`
}

func isValidCNPJ(cnpj string) bool {
	// Remove formatação
	clean := regexp.MustCompile(`\D`).ReplaceAllString(cnpj, "")
	if len(clean) != 14 {
		return false
	}
	// Verifica se todos os dígitos são iguais (inválido). RE2 não suporta
	// backreferences, então a checagem é feita por comparação direta.
	allSame := true
	for i := 1; i < len(clean); i++ {
		if clean[i] != clean[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return false
	}
	// Calcula primeiro dígito verificador
	weights1 := []int{5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	sum := 0
	for i, w := range weights1 {
		sum += int(clean[i]-'0') * w
	}
	dv1 := 11 - (sum % 11)
	if dv1 >= 10 {
		dv1 = 0
	}
	if int(clean[12]-'0') != dv1 {
		return false
	}
	// Calcula segundo dígito verificador
	weights2 := []int{6, 5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	sum = 0
	for i, w := range weights2 {
		sum += int(clean[i]-'0') * w
	}
	dv2 := 11 - (sum % 11)
	if dv2 >= 10 {
		dv2 = 0
	}
	if int(clean[13]-'0') != dv2 {
		return false
	}
	return true
}

func toEmpresaResponse(e querier.Empresa) EmpresaResponse {
	return EmpresaResponse{
		ID:           e.ID,
		Nome:         e.Nome,
		Cnpj:         e.Cnpj,
		Ativo:        e.Ativo,
		CriadoEm:     e.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm: e.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func toEmpresaResponseFromCreate(e querier.CreateEmpresaRow) EmpresaResponse {
	return EmpresaResponse{
		ID:           e.ID,
		Nome:         e.Nome,
		Cnpj:         e.Cnpj,
		Ativo:        e.Ativo,
		CriadoEm:     e.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm: e.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func toEmpresaResponseFromList(e querier.ListEmpresasRow) EmpresaResponse {
	return EmpresaResponse{
		ID:           e.ID,
		Nome:         e.Nome,
		Cnpj:         e.Cnpj,
		Ativo:        e.Ativo,
		CriadoEm:     e.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm: e.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func toEmpresaResponseFromUpdateAtivo(e querier.UpdateEmpresaAtivoRow) EmpresaResponse {
	return EmpresaResponse{
		ID:           e.ID,
		Nome:         e.Nome,
		Cnpj:         e.Cnpj,
		Ativo:        e.Ativo,
		CriadoEm:     e.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
		AtualizadoEm: e.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
	}
}

// writePlatformAuthorizationError traduz falhas de autorização de plataforma.
func writePlatformAuthorizationError(w http.ResponseWriter, err error) {
	if errors.Is(err, auth.ErrSemPermissaoPlataforma) || errors.Is(err, auth.ErrUsuarioInativo) {
		http.Error(w, "Forbidden: platform administrator required", http.StatusForbidden)
		return
	}
	log.Error().Err(err).Msg("Failed to authorize platform administrator")
	http.Error(w, "Internal server error", http.StatusInternalServerError)
}

func (h *Handler) CreateEmpresa(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Apenas o super-admin de plataforma cria empresas (cross-tenant).
	if err := h.authSvc.AuthorizePlatformAdmin(r.Context(), claims.UsuarioID); err != nil {
		writePlatformAuthorizationError(w, err)
		return
	}

	var req CreateEmpresaRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid create empresa request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	req.Nome = strings.TrimSpace(req.Nome)
	req.Cnpj = strings.TrimSpace(req.Cnpj)
	if req.Nome == "" || req.Cnpj == "" {
		http.Error(w, "Nome and cnpj are required", http.StatusBadRequest)
		return
	}
	if len(req.Nome) > 255 {
		http.Error(w, "Nome is too long", http.StatusBadRequest)
		return
	}

	// Valida formato e dígitos verificadores do CNPJ
	if !isValidCNPJ(req.Cnpj) {
		http.Error(w, "Invalid CNPJ format or check digits", http.StatusBadRequest)
		return
	}

	empresa, err := h.querier.CreateEmpresa(r.Context(), querier.CreateEmpresaParams{
		Nome: req.Nome,
		Cnpj: req.Cnpj,
	})
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			http.Error(w, "CNPJ already registered", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to create empresa")
		http.Error(w, "Failed to create empresa", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(toEmpresaResponseFromCreate(empresa))
}

// CreateEmpresaComAdmin cria a empresa e o seu primeiro administrador de forma
// atômica. O trigger on_empresa_created cria os papéis fixos (ADMIN/OPERADOR/
// PAINEL) na mesma transação, então o papel ADMIN já existe para o vínculo.
func (h *Handler) CreateEmpresaComAdmin(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if err := h.authSvc.AuthorizePlatformAdmin(r.Context(), claims.UsuarioID); err != nil {
		writePlatformAuthorizationError(w, err)
		return
	}

	var req CreateEmpresaComAdminRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid create empresa+admin request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	req.Nome = strings.TrimSpace(req.Nome)
	req.Cnpj = strings.TrimSpace(req.Cnpj)
	req.AdminNome = strings.TrimSpace(req.AdminNome)
	req.AdminEmail = strings.TrimSpace(req.AdminEmail)

	if req.Nome == "" || req.Cnpj == "" || req.AdminNome == "" || req.AdminEmail == "" || req.AdminSenha == "" {
		http.Error(w, "nome, cnpj, admin_nome, admin_email and admin_senha are required", http.StatusBadRequest)
		return
	}
	if len(req.Nome) > 255 || len(req.AdminNome) > 255 || len(req.AdminEmail) > 255 {
		http.Error(w, "nome/admin_nome/admin_email is too long", http.StatusBadRequest)
		return
	}
	if len(req.AdminSenha) < 12 || len(req.AdminSenha) > 72 {
		http.Error(w, "admin_senha must be 12 to 72 bytes", http.StatusBadRequest)
		return
	}
	if !isValidCNPJ(req.Cnpj) {
		http.Error(w, "Invalid CNPJ format or check digits", http.StatusBadRequest)
		return
	}
	parsedEmail, err := mail.ParseAddress(req.AdminEmail)
	if err != nil || parsedEmail.Address != req.AdminEmail {
		http.Error(w, "Invalid admin_email", http.StatusBadRequest)
		return
	}

	senhaHash, err := bcrypt.GenerateFromPassword([]byte(req.AdminSenha), bcrypt.DefaultCost)
	if err != nil {
		log.Error().Err(err).Msg("Failed to hash admin password")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	queries, ok := h.querier.(*querier.Queries)
	if !ok || h.db == nil {
		http.Error(w, "Company provisioning is unavailable", http.StatusInternalServerError)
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

	empresa, err := qtx.CreateEmpresa(r.Context(), querier.CreateEmpresaParams{Nome: req.Nome, Cnpj: req.Cnpj})
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			http.Error(w, "CNPJ already registered", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to create empresa")
		http.Error(w, "Failed to create empresa", http.StatusInternalServerError)
		return
	}

	usuario, err := qtx.CreateUsuario(r.Context(), querier.CreateUsuarioParams{
		EmpresaID: empresa.ID,
		LojaID:    pgtype.UUID{},
		Nome:      req.AdminNome,
		Email:     req.AdminEmail,
		SenhaHash: string(senhaHash),
	})
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			http.Error(w, "An account with this email already exists in this company", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to create empresa admin")
		http.Error(w, "Failed to create empresa admin", http.StatusInternalServerError)
		return
	}

	papel, err := qtx.GetPapelByNome(r.Context(), querier.GetPapelByNomeParams{EmpresaID: empresa.ID, Nome: "ADMIN"})
	if err != nil {
		log.Error().Err(err).Msg("Fixed ADMIN role not found for new empresa")
		http.Error(w, "Failed to assign admin role", http.StatusInternalServerError)
		return
	}
	if err := qtx.AddPapelGlobalToUsuario(r.Context(), querier.AddPapelGlobalToUsuarioParams{
		UsuarioID: usuario.ID, PapelID: papel.ID,
	}); err != nil {
		log.Error().Err(err).Msg("Failed to assign admin role")
		http.Error(w, "Failed to assign admin role", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		log.Error().Err(err).Msg("Failed to commit empresa creation")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	empresaID := empresa.ID
	h.recordAuditFromRequest(r, "empresa.criar", "empresa", &empresaID, map[string]any{
		"cnpj":        empresa.Cnpj,
		"admin_email": usuario.Email,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(EmpresaComAdminResponse{
		Empresa: toEmpresaResponseFromCreate(empresa),
		Admin:   toUsuarioResponse(usuario),
	})
}

func (h *Handler) ListEmpresas(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if err := h.authSvc.AuthorizePlatformAdmin(r.Context(), claims.UsuarioID); err != nil {
		writePlatformAuthorizationError(w, err)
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

	empresas, err := h.querier.ListEmpresas(r.Context(), querier.ListEmpresasParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to list empresas")
		http.Error(w, "Failed to list empresas", http.StatusInternalServerError)
		return
	}

	response := make([]EmpresaResponse, len(empresas))
	for i, e := range empresas {
		response[i] = toEmpresaResponseFromList(e)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// UpdateEmpresaAtivo ativa/desativa uma empresa (soft state) pelo super-admin.
func (h *Handler) UpdateEmpresaAtivo(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if err := h.authSvc.AuthorizePlatformAdmin(r.Context(), claims.UsuarioID); err != nil {
		writePlatformAuthorizationError(w, err)
		return
	}

	empresaID, err := uuid.Parse(chi.URLParam(r, "empresa_id"))
	if err != nil {
		http.Error(w, "Invalid empresa_id", http.StatusBadRequest)
		return
	}

	var req UpdateEmpresaAtivoRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	empresa, err := h.querier.UpdateEmpresaAtivo(r.Context(), querier.UpdateEmpresaAtivoParams{
		ID:    empresaID,
		Ativo: req.Ativo,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "Empresa not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to update empresa status")
		http.Error(w, "Failed to update empresa", http.StatusInternalServerError)
		return
	}

	empresaIDCopy := empresa.ID
	h.recordAuditFromRequest(r, "empresa.atualizar", "empresa", &empresaIDCopy, map[string]any{
		"ativo": empresa.Ativo,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(toEmpresaResponseFromUpdateAtivo(empresa))
}
