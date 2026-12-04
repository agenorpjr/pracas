package handler

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"

	"chamada-pracas/internal/auth"
	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"
)

type LoginRequest struct {
	Email         string `json:"email"`
	Senha         string `json:"senha"`
	EmpresaCodigo string `json:"empresa_codigo,omitempty"`
}

type LoginResponse struct {
	AccessToken  string          `json:"access_token"`
	RefreshToken string          `json:"refresh_token"`
	Usuario      UsuarioResponse `json:"usuario"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type RefreshResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

func pgtypeUUIDToUUID(u pgtype.UUID) *uuid.UUID {
	if !u.Valid {
		return nil
	}
	var result uuid.UUID
	copy(result[:], u.Bytes[:])
	return &result
}

// getClientIP extrai o IP do cliente do request.
//
// O nginx define X-Real-IP com $remote_addr (não controlável pelo cliente) e
// anexa o IP real ao X-Forwarded-For. Por isso preferimos X-Real-IP e, no
// X-Forwarded-For, usamos o ÚLTIMO valor (o anexado pelo proxy confiável).
// Usar o primeiro valor permitiria burlar rate limit/lockout forjando o header.
func getClientIP(r *http.Request) string {
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ips := strings.Split(xff, ",")
		if last := strings.TrimSpace(ips[len(ips)-1]); last != "" {
			return last
		}
	}
	// Fallback para RemoteAddr
	ip := r.RemoteAddr
	if host, _, err := net.SplitHostPort(ip); err == nil {
		return host
	}
	return ip
}

// setAuthCookies define os cookies de access_token e refresh_token
func (h *Handler) setAuthCookies(w http.ResponseWriter, accessToken, refreshToken string, isHTTPS bool) {
	sameSite := http.SameSiteLaxMode
	secure := isHTTPS
	if isHTTPS {
		sameSite = http.SameSiteNoneMode
	}

	// Access token cookie (15 min)
	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    accessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
		MaxAge:   15 * 60, // 15 minutes
	})

	// Refresh token cookie (7 days)
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
		MaxAge:   7 * 24 * 60 * 60, // 7 days
	})
}

// clearAuthCookies remove os cookies de autenticação
func (h *Handler) clearAuthCookies(w http.ResponseWriter, isHTTPS bool) {
	sameSite := http.SameSiteLaxMode
	secure := isHTTPS
	if isHTTPS {
		sameSite = http.SameSiteNoneMode
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
		MaxAge:   -1,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
		MaxAge:   -1,
	})
}

// writeError envia um erro em JSON para o cliente
func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"message": message})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid login request body")
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Email == "" || req.Senha == "" {
		writeError(w, http.StatusBadRequest, "Email and senha are required")
		return
	}

	// Rate limiting check
	clientIP := getClientIP(r)
	email := strings.ToLower(req.Email)

	allowed, retryAfter, errMsg, err := h.loginRateLimiter.CheckLogin(clientIP, email)
	if err != nil {
		log.Error().Err(err).Msg("Rate limiter error")
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if !allowed {
		log.Debug().Str("ip", clientIP).Str("email", email).Dur("retry_after", retryAfter).Msg("Rate limit exceeded")
		w.Header().Set("Retry-After", retryAfter.Round(time.Second).String())
		writeError(w, http.StatusTooManyRequests, errMsg)
		return
	}

	// Get users by email (case-insensitive) with empresa_codigo
	usuarios, err := h.querier.GetUsuariosByEmail(r.Context(), req.Email)
	if err != nil {
		log.Debug().Err(err).Str("email", req.Email).Msg("User not found")
		h.loginRateLimiter.RecordFailure(email)
		writeError(w, http.StatusUnauthorized, "Invalid credentials")
		return
	}

	if len(usuarios) == 0 {
		log.Debug().Str("email", req.Email).Msg("User not found")
		h.loginRateLimiter.RecordFailure(email)
		h.recordAudit(r.Context(), uuid.Nil, nil, getClientIP(r), "login_falha", "usuario", nil,
			map[string]any{"email": email, "motivo": "usuario_inexistente"})
		writeError(w, http.StatusUnauthorized, "Invalid credentials")
		return
	}

	// If empresa_codigo provided, find matching user
	var usuario *querier.GetUsuariosByEmailRow
	if req.EmpresaCodigo != "" {
		for i := range usuarios {
			if usuarios[i].EmpresaCodigo == req.EmpresaCodigo {
				usuario = &usuarios[i]
				break
			}
		}
		if usuario == nil {
			log.Debug().Str("email", req.Email).Str("empresa_codigo", req.EmpresaCodigo).Msg("User not found for empresa_codigo")
			h.loginRateLimiter.RecordFailure(email)
			h.recordAudit(r.Context(), uuid.Nil, nil, getClientIP(r), "login_falha", "usuario", nil,
				map[string]any{"email": email, "motivo": "empresa_codigo_invalido"})
			writeError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}
	} else if len(usuarios) == 1 {
		// Single user with this email, no empresa_codigo needed
		usuario = &usuarios[0]
	} else {
		// Multiple users with same email, need empresa_codigo
		log.Debug().Str("email", req.Email).Int("count", len(usuarios)).Msg("Multiple users with same email, empresa_codigo required")
		writeError(w, http.StatusBadRequest, "Multiple accounts found for this email. Please provide empresa_codigo.")
		return
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(usuario.SenhaHash), []byte(req.Senha)); err != nil {
		log.Debug().Str("email", req.Email).Msg("Invalid password")
		h.loginRateLimiter.RecordFailure(email)
		usuarioID := usuario.ID
		h.recordAudit(r.Context(), usuario.EmpresaID, &usuarioID, getClientIP(r), "login_falha", "usuario", &usuarioID,
			map[string]any{"email": email, "motivo": "senha_invalida"})
		writeError(w, http.StatusUnauthorized, "Invalid credentials")
		return
	}

	if !usuario.Ativo {
		h.loginRateLimiter.RecordFailure(email)
		usuarioID := usuario.ID
		h.recordAudit(r.Context(), usuario.EmpresaID, &usuarioID, getClientIP(r), "login_falha", "usuario", &usuarioID,
			map[string]any{"email": email, "motivo": "usuario_inativo"})
		writeError(w, http.StatusUnauthorized, "User is inactive")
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

	// Generate access token (15 min)
	accessToken, err := h.jwtManager.GenerateAccessToken(usuario.ID, usuario.EmpresaID, lojaID, papeis, permissoes)
	if err != nil {
		log.Error().Err(err).Msg("Failed to generate access token")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Generate refresh token (7 days) with JTI
	refreshToken, jti, err := h.jwtManager.GenerateRefreshToken(usuario.ID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to generate refresh token")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Hash refresh token for storage
	refreshTokenHash, err := auth.HashRefreshToken(refreshToken)
	if err != nil {
		log.Error().Err(err).Msg("Failed to hash refresh token")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Store session in database
	userAgent := r.UserAgent()
	clientIPForSession := getClientIP(r)
	expiresAt := time.Now().Add(7 * 24 * time.Hour)

	_, err = h.querier.CreateSessao(r.Context(), querier.CreateSessaoParams{
		UsuarioID:        usuario.ID,
		Jti:              jti,
		RefreshTokenHash: refreshTokenHash,
		UserAgent:        pgtype.Text{String: userAgent, Valid: userAgent != ""},
		Ip:               pgtype.Text{String: clientIPForSession, Valid: clientIPForSession != ""},
		ExpiraEm:         expiresAt,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to create session")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Success - clear any lockout
	h.loginRateLimiter.RecordSuccess(email)

	usuarioID := usuario.ID
	h.recordAudit(r.Context(), usuario.EmpresaID, &usuarioID, clientIPForSession, "login", "usuario", &usuarioID,
		map[string]any{"email": usuario.Email})

	// Detect HTTPS
	isHTTPS := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"

	// Set cookies
	h.setAuthCookies(w, accessToken, refreshToken, isHTTPS)

	response := LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		Usuario: UsuarioResponse{
			ID:              usuario.ID,
			EmpresaID:       usuario.EmpresaID,
			LojaID:          lojaID,
			Nome:            usuario.Nome,
			Email:           usuario.Email,
			Ativo:           usuario.Ativo,
			IsPlatformAdmin: usuario.IsPlatformAdmin,
			CriadoEm:        usuario.CriadoEm.Format("2006-01-02T15:04:05Z07:00"),
			AtualizadoEm:    usuario.AtualizadoEm.Format("2006-01-02T15:04:05Z07:00"),
			Papeis:          papeis,
			Permissoes:      permissoes,
		},
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

// Refresh renova o access token usando o refresh token
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		log.Debug().Err(err).Msg("Invalid refresh request body")
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Se não veio no body, tentar pegar do cookie
	refreshToken := req.RefreshToken
	if refreshToken == "" {
		cookie, err := r.Cookie("refresh_token")
		if err == nil {
			refreshToken = cookie.Value
		}
	}

	if refreshToken == "" {
		http.Error(w, "Refresh token required", http.StatusBadRequest)
		return
	}

	// Verificar refresh token
	refreshClaims, err := h.jwtManager.VerifyRefreshToken(refreshToken)
	if err != nil {
		log.Debug().Err(err).Msg("Invalid refresh token")
		h.clearAuthCookies(w, r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https")
		http.Error(w, "Invalid or expired refresh token", http.StatusUnauthorized)
		return
	}

	// Buscar sessão no banco
	sessao, err := h.querier.GetSessaoByJTI(r.Context(), refreshClaims.JTI)
	if err != nil {
		log.Debug().Err(err).Str("jti", refreshClaims.JTI).Msg("Session not found")
		h.clearAuthCookies(w, r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https")
		http.Error(w, "Session not found or revoked", http.StatusUnauthorized)
		return
	}

	// Verificar se sessão foi revogada
	if sessao.RevogadaEm.Valid {
		log.Debug().Str("jti", refreshClaims.JTI).Msg("Session revoked")
		h.clearAuthCookies(w, r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https")
		http.Error(w, "Session revoked", http.StatusUnauthorized)
		return
	}

	// Verificar hash do refresh token
	if !auth.CheckRefreshTokenHash(refreshToken, sessao.RefreshTokenHash) {
		log.Debug().Str("jti", refreshClaims.JTI).Msg("Refresh token hash mismatch")
		h.clearAuthCookies(w, r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https")
		http.Error(w, "Invalid refresh token", http.StatusUnauthorized)
		return
	}

	// Buscar usuário e permissões atualizadas
	usuario, err := h.querier.GetUsuario(r.Context(), refreshClaims.UsuarioID)
	if err != nil {
		log.Error().Err(err).Str("usuario_id", refreshClaims.UsuarioID.String()).Msg("User not found")
		h.clearAuthCookies(w, r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https")
		http.Error(w, "User not found", http.StatusUnauthorized)
		return
	}

	if !usuario.Ativo {
		log.Debug().Str("usuario_id", refreshClaims.UsuarioID.String()).Msg("User inactive")
		h.clearAuthCookies(w, r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https")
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

	// Generate new access token (15 min)
	newAccessToken, err := h.jwtManager.GenerateAccessToken(usuario.ID, usuario.EmpresaID, lojaID, papeis, permissoes)
	if err != nil {
		log.Error().Err(err).Msg("Failed to generate access token")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Generate new refresh token (rotation)
	newRefreshToken, newJTI, err := h.jwtManager.GenerateRefreshToken(usuario.ID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to generate refresh token")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Hash new refresh token
	newRefreshTokenHash, err := auth.HashRefreshToken(newRefreshToken)
	if err != nil {
		log.Error().Err(err).Msg("Failed to hash refresh token")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Revoke old session
	err = h.querier.RevogarSessao(r.Context(), querier.RevogarSessaoParams{
		Jti:            refreshClaims.JTI,
		RevogadaMotivo: pgtype.Text{String: "rotacao", Valid: true},
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to revoke old session")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Create new session
	userAgent := r.UserAgent()
	clientIPForSession := getClientIP(r)
	expiresAt := time.Now().Add(7 * 24 * time.Hour)

	_, err = h.querier.CreateSessao(r.Context(), querier.CreateSessaoParams{
		UsuarioID:        usuario.ID,
		Jti:              newJTI,
		RefreshTokenHash: newRefreshTokenHash,
		UserAgent:        pgtype.Text{String: userAgent, Valid: userAgent != ""},
		Ip:               pgtype.Text{String: clientIPForSession, Valid: clientIPForSession != ""},
		ExpiraEm:         expiresAt,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to create new session")
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Set new cookies
	isHTTPS := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	h.setAuthCookies(w, newAccessToken, newRefreshToken, isHTTPS)

	response := RefreshResponse{
		AccessToken:  newAccessToken,
		RefreshToken: newRefreshToken,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

// Logout revoga a sessão atual
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	// Tentar pegar refresh token do cookie
	refreshToken := ""
	cookie, err := r.Cookie("refresh_token")
	if err == nil {
		refreshToken = cookie.Value
	}

	// Se tem refresh token, tentar revogar a sessão
	if refreshToken != "" {
		refreshClaims, err := h.jwtManager.VerifyRefreshToken(refreshToken)
		if err == nil {
			// Revogar sessão no banco
			h.querier.RevogarSessao(r.Context(), querier.RevogarSessaoParams{
				Jti:            refreshClaims.JTI,
				RevogadaMotivo: pgtype.Text{String: "logout", Valid: true},
			})
			usuarioID := refreshClaims.UsuarioID
			h.recordAudit(r.Context(), uuid.Nil, &usuarioID, getClientIP(r), "logout", "usuario", &usuarioID, nil)
		}
	}

	// Limpar cookies
	isHTTPS := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	h.clearAuthCookies(w, isHTTPS)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": "Logged out successfully"})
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
		response.IsPlatformAdmin = usuario.IsPlatformAdmin
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}
