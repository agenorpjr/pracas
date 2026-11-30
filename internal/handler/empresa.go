package handler

import (
	"context"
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

// UpdateEmpresaRequest permite editar nome/CNPJ e/ou ativar/desativar uma
// empresa. Campos ausentes são preservados.
type UpdateEmpresaRequest struct {
	Nome  *string `json:"nome"`
	Cnpj  *string `json:"cnpj"`
	Ativo *bool   `json:"ativo"`
}

// EmpresaAdminResponse é o administrador (papel ADMIN global) de uma empresa.
type EmpresaAdminResponse struct {
	ID    uuid.UUID `json:"id"`
	Nome  string    `json:"nome"`
	Email string    `json:"email"`
	Ativo bool      `json:"ativo"`
}

// UpdateEmpresaAdminRequest edita o administrador da empresa. Campos ausentes
// são preservados; a senha só é alterada quando informada.
type UpdateEmpresaAdminRequest struct {
	Nome  *string `json:"nome"`
	Email *string `json:"email"`
	Senha *string `json:"senha"`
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

func toEmpresaResponseFromUpdate(e querier.UpdateEmpresaRow) EmpresaResponse {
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

	// A empresa do próprio super-admin é o tenant da plataforma e não aparece
	// na lista de empresas gerenciadas (ele gerencia os outros tenants).
	// Usa a empresa atual do usuário no banco (o token pode estar defasado se
	// a conta foi movida de empresa).
	empresaDoUsuario := claims.EmpresaID
	if usuario, err := h.querier.GetUsuario(r.Context(), claims.UsuarioID); err == nil {
		empresaDoUsuario = usuario.EmpresaID
	}
	response := make([]EmpresaResponse, 0, len(empresas))
	for _, e := range empresas {
		if e.ID == empresaDoUsuario {
			continue
		}
		response = append(response, toEmpresaResponseFromList(e))
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// UpdateEmpresa edita nome/CNPJ e/ou ativa/desativa uma empresa (super-admin).
func (h *Handler) UpdateEmpresa(w http.ResponseWriter, r *http.Request) {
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

	var req UpdateEmpresaRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if req.Nome == nil && req.Cnpj == nil && req.Ativo == nil {
		http.Error(w, "Informe nome, cnpj ou ativo", http.StatusBadRequest)
		return
	}

	atual, err := h.querier.GetEmpresa(r.Context(), empresaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "Empresa not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to load empresa")
		http.Error(w, "Failed to update empresa", http.StatusInternalServerError)
		return
	}

	nome := atual.Nome
	cnpj := atual.Cnpj
	ativo := atual.Ativo
	if req.Nome != nil {
		nome = strings.TrimSpace(*req.Nome)
		if nome == "" || len(nome) > 255 {
			http.Error(w, "Nome is required and must be at most 255 characters", http.StatusBadRequest)
			return
		}
	}
	if req.Cnpj != nil {
		cnpj = strings.TrimSpace(*req.Cnpj)
		if !isValidCNPJ(cnpj) {
			http.Error(w, "Invalid CNPJ format or check digits", http.StatusBadRequest)
			return
		}
	}
	if req.Ativo != nil {
		ativo = *req.Ativo
	}

	empresa, err := h.querier.UpdateEmpresa(r.Context(), querier.UpdateEmpresaParams{
		ID:    empresaID,
		Nome:  nome,
		Cnpj:  cnpj,
		Ativo: ativo,
	})
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			http.Error(w, "CNPJ already registered", http.StatusConflict)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "Empresa not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to update empresa")
		http.Error(w, "Failed to update empresa", http.StatusInternalServerError)
		return
	}

	empresaIDCopy := empresa.ID
	h.recordAuditFromRequest(r, "empresa.atualizar", "empresa", &empresaIDCopy, map[string]any{
		"nome":  empresa.Nome,
		"cnpj":  empresa.Cnpj,
		"ativo": empresa.Ativo,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(toEmpresaResponseFromUpdate(empresa))
}

// deleteEmpresaStatements executa o hard delete de um tenant na ordem exigida
// pelas FKs RESTRICT (empresas → lojas → praças → tickets, usuários/papéis/
// sessões). É a mesma ordem de scripts/cleanup-e2e-tenants.sh.
var deleteEmpresaStatements = []string{
	`DELETE FROM ticket_pracas WHERE ticket_id IN (
		SELECT t.id FROM tickets t JOIN lojas l ON l.id = t.loja_id WHERE l.empresa_id = $1)`,
	`DELETE FROM tickets WHERE loja_id IN (SELECT id FROM lojas WHERE empresa_id = $1)`,
	`DELETE FROM usuario_pracas WHERE usuario_id IN (SELECT id FROM usuarios WHERE empresa_id = $1)
		OR praca_id IN (SELECT p.id FROM pracas p JOIN lojas l ON l.id = p.loja_id WHERE l.empresa_id = $1)`,
	`DELETE FROM usuario_papeis WHERE usuario_id IN (SELECT id FROM usuarios WHERE empresa_id = $1)`,
	`DELETE FROM sessoes WHERE usuario_id IN (SELECT id FROM usuarios WHERE empresa_id = $1)`,
	`DELETE FROM usuarios WHERE empresa_id = $1`,
	`DELETE FROM pracas WHERE loja_id IN (SELECT id FROM lojas WHERE empresa_id = $1)`,
	`DELETE FROM lojas WHERE empresa_id = $1`,
	`DELETE FROM papel_permissoes WHERE papel_id IN (SELECT id FROM papeis WHERE empresa_id = $1)`,
	`DELETE FROM papeis WHERE empresa_id = $1`,
	`DELETE FROM empresas WHERE id = $1`,
}

// DeleteEmpresa remove definitivamente um tenant (hard delete) e todos os seus
// dados. Restrito ao super-admin de plataforma; recusa a própria empresa da
// plataforma e empresas com lojas ativas (é preciso desativá-las antes).
func (h *Handler) DeleteEmpresa(w http.ResponseWriter, r *http.Request) {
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

	empresa, err := h.querier.GetEmpresa(r.Context(), empresaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "Empresa not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to load empresa")
		http.Error(w, "Failed to delete empresa", http.StatusInternalServerError)
		return
	}

	// A empresa da plataforma abriga os super-admins (usuarios.empresa_id é NOT
	// NULL); apagá-la deixaria o próprio super-admin sem tenant.
	if empresa.ID == claims.EmpresaID {
		http.Error(w, "Não é possível excluir a empresa da plataforma", http.StatusConflict)
		return
	}

	if h.db == nil {
		http.Error(w, "Exclusão indisponível", http.StatusServiceUnavailable)
		return
	}

	ctx := r.Context()
	var lojasAtivas int64
	if err := h.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM lojas WHERE empresa_id = $1 AND ativo = true`, empresaID,
	).Scan(&lojasAtivas); err != nil {
		log.Error().Err(err).Msg("Failed to count active lojas")
		http.Error(w, "Failed to delete empresa", http.StatusInternalServerError)
		return
	}
	if lojasAtivas > 0 {
		http.Error(w, "Desative as lojas da empresa antes de excluí-la", http.StatusConflict)
		return
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		log.Error().Err(err).Msg("Failed to begin empresa delete transaction")
		http.Error(w, "Failed to delete empresa", http.StatusInternalServerError)
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, stmt := range deleteEmpresaStatements {
		if _, err := tx.Exec(ctx, stmt, empresaID); err != nil {
			log.Error().Err(err).Msg("Failed to delete empresa cascade")
			http.Error(w, "Failed to delete empresa", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		log.Error().Err(err).Msg("Failed to commit empresa delete")
		http.Error(w, "Failed to delete empresa", http.StatusInternalServerError)
		return
	}

	empresaIDCopy := empresaID
	h.recordAuditFromRequest(r, "empresa.excluir", "empresa", &empresaIDCopy, map[string]any{
		"nome": empresa.Nome,
		"cnpj": empresa.Cnpj,
	})

	w.WriteHeader(http.StatusNoContent)
}

// findEmpresaAdmin localiza o usuário com papel ADMIN global da empresa.
func (h *Handler) findEmpresaAdmin(ctx context.Context, empresaID uuid.UUID) (querier.Usuario, error) {
	usuarios, err := h.querier.ListUsuarios(ctx, querier.ListUsuariosParams{
		EmpresaID: empresaID,
		Limit:     1000,
		Offset:    0,
	})
	if err != nil {
		return querier.Usuario{}, err
	}
	for _, usuario := range usuarios {
		papeis, err := h.querier.GetUsuarioPapeisWithPermissoes(ctx, usuario.ID)
		if err != nil {
			continue
		}
		for _, papel := range papeis {
			if papel.PapelNome == "ADMIN" {
				return usuario, nil
			}
		}
	}
	return querier.Usuario{}, pgx.ErrNoRows
}

func toEmpresaAdminResponse(u querier.Usuario) EmpresaAdminResponse {
	return EmpresaAdminResponse{ID: u.ID, Nome: u.Nome, Email: u.Email, Ativo: u.Ativo}
}

// GetEmpresaAdmin retorna o administrador da empresa (super-admin de plataforma).
func (h *Handler) GetEmpresaAdmin(w http.ResponseWriter, r *http.Request) {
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

	usuario, err := h.findEmpresaAdmin(r.Context(), empresaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "Empresa admin not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to load empresa admin")
		http.Error(w, "Failed to load empresa admin", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(toEmpresaAdminResponse(usuario))
}

// UpdateEmpresaAdmin edita nome/e-mail/senha do administrador da empresa.
func (h *Handler) UpdateEmpresaAdmin(w http.ResponseWriter, r *http.Request) {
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

	var req UpdateEmpresaAdminRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if req.Nome == nil && req.Email == nil && req.Senha == nil {
		http.Error(w, "Informe nome, email ou senha", http.StatusBadRequest)
		return
	}

	usuario, err := h.findEmpresaAdmin(r.Context(), empresaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "Empresa admin not found", http.StatusNotFound)
			return
		}
		log.Error().Err(err).Msg("Failed to load empresa admin")
		http.Error(w, "Failed to update empresa admin", http.StatusInternalServerError)
		return
	}

	nome := usuario.Nome
	email := usuario.Email
	if req.Nome != nil {
		nome = strings.TrimSpace(*req.Nome)
		if nome == "" || len(nome) > 255 {
			http.Error(w, "Nome is required and must be at most 255 characters", http.StatusBadRequest)
			return
		}
	}
	if req.Email != nil {
		email = strings.TrimSpace(*req.Email)
		if len(email) > 255 {
			http.Error(w, "Email is too long", http.StatusBadRequest)
			return
		}
		parsed, err := mail.ParseAddress(email)
		if err != nil || parsed.Address != email {
			http.Error(w, "Invalid email", http.StatusBadRequest)
			return
		}
	}

	atualizado, err := h.querier.UpdateUsuario(r.Context(), querier.UpdateUsuarioParams{
		ID:        usuario.ID,
		EmpresaID: empresaID,
		LojaID:    usuario.LojaID,
		Nome:      nome,
		Email:     email,
		Ativo:     usuario.Ativo,
	})
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			http.Error(w, "An account with this email already exists in this company", http.StatusConflict)
			return
		}
		log.Error().Err(err).Msg("Failed to update empresa admin")
		http.Error(w, "Failed to update empresa admin", http.StatusInternalServerError)
		return
	}

	if req.Senha != nil {
		if len(*req.Senha) < 12 || len(*req.Senha) > 72 {
			http.Error(w, "Senha must be 12 to 72 bytes", http.StatusBadRequest)
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(*req.Senha), bcrypt.DefaultCost)
		if err != nil {
			log.Error().Err(err).Msg("Failed to hash empresa admin password")
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		if err := h.querier.UpdateUsuarioSenha(r.Context(), querier.UpdateUsuarioSenhaParams{
			ID: usuario.ID, EmpresaID: empresaID, SenhaHash: string(hash),
		}); err != nil {
			log.Error().Err(err).Msg("Failed to update empresa admin password")
			http.Error(w, "Failed to update empresa admin", http.StatusInternalServerError)
			return
		}
	}

	empresaIDCopy := empresaID
	h.recordAuditFromRequest(r, "empresa.admin.atualizar", "usuario", &atualizado.ID, map[string]any{
		"empresa_id": empresaIDCopy,
		"email":      atualizado.Email,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(toEmpresaAdminResponse(atualizado))
}
