package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rs/zerolog/log"
)

type CreateEmpresaRequest struct {
	Nome string `json:"nome"`
	Cnpj string `json:"cnpj"`
}

var cnpjRegex = regexp.MustCompile(`^\d{2}\.?\d{3}\.?\d{3}\/?\d{4}-?\d{2}$`)

func isValidCNPJ(cnpj string) bool {
	// Remove formatação
	clean := regexp.MustCompile(`\D`).ReplaceAllString(cnpj, "")
	if len(clean) != 14 {
		return false
	}
	// Verifica se todos os dígitos são iguais (inválido)
	if regexp.MustCompile(`^(\d)\1+$`).MatchString(clean) {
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

func (h *Handler) CreateEmpresa(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetClaims(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Requer permissão global empresa.gerenciar
	if err := h.authSvc.AuthorizeGlobalPermission(r.Context(), claims.UsuarioID, "empresa.gerenciar"); err != nil {
		if errors.Is(err, auth.ErrSemPermissaoLoja) || errors.Is(err, auth.ErrUsuarioInativo) || errors.Is(err, auth.ErrEmpresaInativa) {
			http.Error(w, "Forbidden: global company management permission required", http.StatusForbidden)
		} else {
			log.Error().Err(err).Msg("Failed to authorize global company creation")
			http.Error(w, "Internal server error", http.StatusInternalServerError)
		}
		return
	}

	var req CreateEmpresaRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid create empresa request")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Nome == "" || req.Cnpj == "" {
		http.Error(w, "Nome and cnpj are required", http.StatusBadRequest)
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

func (h *Handler) ListEmpresas(w http.ResponseWriter, r *http.Request) {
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
