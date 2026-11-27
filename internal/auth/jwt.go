package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
	ErrRevokedToken = errors.New("token revoked")
)

type Claims struct {
	UsuarioID  uuid.UUID  `json:"usuario_id"`
	EmpresaID  uuid.UUID  `json:"empresa_id"`
	LojaID     *uuid.UUID `json:"loja_id,omitempty"`
	Papeis     []string   `json:"papeis"`
	Permissoes []string   `json:"permissoes"`
	jwt.RegisteredClaims
}

// RefreshClaims são as claims do refresh token (mais simples, só JTI e subject)
type RefreshClaims struct {
	UsuarioID uuid.UUID `json:"usuario_id"`
	JTI       string    `json:"jti"`
	jwt.RegisteredClaims
}

type JWTManager struct {
	secretKey       string
	accessDuration  time.Duration // 15 minutos
	refreshDuration time.Duration // 7 dias
}

func NewJWTManager(secretKey string, accessDuration, refreshDuration time.Duration) *JWTManager {
	return &JWTManager{
		secretKey:       secretKey,
		accessDuration:  accessDuration,
		refreshDuration: refreshDuration,
	}
}

// GenerateAccessToken gera um access token curto (15 min)
func (m *JWTManager) GenerateAccessToken(usuarioID, empresaID uuid.UUID, lojaID *uuid.UUID, papeis, permissoes []string) (string, error) {
	claims := Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     lojaID,
		Papeis:     papeis,
		Permissoes: permissoes,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(m.accessDuration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			Subject:   usuarioID.String(),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(m.secretKey))
}

// GenerateRefreshToken gera um refresh token longo (7 dias) com JTI único
func (m *JWTManager) GenerateRefreshToken(usuarioID uuid.UUID) (string, string, error) {
	// Gerar JTI único (32 bytes = 64 chars hex)
	jtiBytes := make([]byte, 32)
	if _, err := rand.Read(jtiBytes); err != nil {
		return "", "", err
	}
	jti := hex.EncodeToString(jtiBytes)

	claims := RefreshClaims{
		UsuarioID: usuarioID,
		JTI:       jti,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(m.refreshDuration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			Subject:   usuarioID.String(),
			ID:        jti, // JTI no campo ID padrão
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(m.secretKey))
	if err != nil {
		return "", "", err
	}

	return tokenString, jti, nil
}

// VerifyAccessToken verifica e valida um access token
func (m *JWTManager) VerifyAccessToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return []byte(m.secretKey), nil
	})

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// VerifyRefreshToken verifica e valida um refresh token (retorna claims + JTI)
func (m *JWTManager) VerifyRefreshToken(tokenString string) (*RefreshClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &RefreshClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return []byte(m.secretKey), nil
	})

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*RefreshClaims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// HashRefreshToken cria hash SHA256 do refresh token para armazenamento seguro
// Usa SHA256 em vez de bcrypt porque JWTs podem exceder 72 bytes
func HashRefreshToken(token string) (string, error) {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:]), nil
}

// CheckRefreshTokenHash verifica se o token corresponde ao hash armazenado
func CheckRefreshTokenHash(token, hash string) bool {
	tokenHash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(tokenHash[:]) == hash
}

func (c *Claims) HasPermissao(permissao string) bool {
	for _, p := range c.Permissoes {
		if p == permissao {
			return true
		}
	}
	return false
}

func (c *Claims) HasPapel(papel string) bool {
	for _, p := range c.Papeis {
		if p == papel {
			return true
		}
	}
	return false
}

// Generate (deprecated) - mantém compatibilidade com código antigo
// Gera apenas access token com a duração configurada
func (m *JWTManager) Generate(usuarioID, empresaID uuid.UUID, lojaID *uuid.UUID, papeis, permissoes []string) (string, error) {
	return m.GenerateAccessToken(usuarioID, empresaID, lojaID, papeis, permissoes)
}
