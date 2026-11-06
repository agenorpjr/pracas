package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
)

type Claims struct {
	UsuarioID  uuid.UUID  `json:"usuario_id"`
	EmpresaID  uuid.UUID  `json:"empresa_id"`
	LojaID     *uuid.UUID `json:"loja_id,omitempty"`
	Papeis     []string   `json:"papeis"`
	Permissoes []string   `json:"permissoes"`
	jwt.RegisteredClaims
}

type JWTManager struct {
	secretKey     string
	tokenDuration time.Duration
}

func NewJWTManager(secretKey string, tokenDuration time.Duration) *JWTManager {
	return &JWTManager{
		secretKey:     secretKey,
		tokenDuration: tokenDuration,
	}
}

func (m *JWTManager) Generate(usuarioID, empresaID uuid.UUID, lojaID *uuid.UUID, papeis, permissoes []string) (string, error) {
	claims := Claims{
		UsuarioID:  usuarioID,
		EmpresaID:  empresaID,
		LojaID:     lojaID,
		Papeis:     papeis,
		Permissoes: permissoes,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(m.tokenDuration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			Subject:   usuarioID.String(),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(m.secretKey))
}

func (m *JWTManager) Verify(tokenString string) (*Claims, error) {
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
