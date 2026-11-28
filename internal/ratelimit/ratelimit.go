package ratelimit

import (
	"sync"
	"time"
)

// RateLimiter define a interface para rate limiting
type RateLimiter interface {
	// Check verifica se a chave excedeu o limite e registra a tentativa
	// Retorna (allowed, retryAfter, error)
	Check(key string, limit int, window time.Duration) (bool, time.Duration, error)
	// Reset limpa o contador para uma chave
	Reset(key string)
}

// MemoryRateLimiter implementa RateLimiter em memória com TTL
type MemoryRateLimiter struct {
	mu       sync.RWMutex
	buckets  map[string]*tokenBucket
	cleanup  *time.Ticker
	stopChan chan struct{}
}

type tokenBucket struct {
	tokens     int
	lastRefill time.Time
	limit      int
	window     time.Duration
}

// NewMemoryRateLimiter cria um novo rate limiter em memória
func NewMemoryRateLimiter() *MemoryRateLimiter {
	rl := &MemoryRateLimiter{
		buckets:  make(map[string]*tokenBucket),
		cleanup:  time.NewTicker(5 * time.Minute),
		stopChan: make(chan struct{}),
	}
	go rl.cleanupLoop()
	return rl
}

// Check implementa a interface RateLimiter
func (rl *MemoryRateLimiter) Check(key string, limit int, window time.Duration) (bool, time.Duration, error) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	bucket, exists := rl.buckets[key]
	if !exists {
		bucket = &tokenBucket{
			tokens:     limit - 1,
			lastRefill: now,
			limit:      limit,
			window:     window,
		}
		rl.buckets[key] = bucket
		return true, 0, nil
	}

	// Refill tokens based on elapsed time
	elapsed := now.Sub(bucket.lastRefill)
	if elapsed >= bucket.window {
		// Window expired, full refill
		bucket.tokens = bucket.limit - 1
		bucket.lastRefill = now
		return true, 0, nil
	}

	// Check if tokens available
	if bucket.tokens > 0 {
		bucket.tokens--
		return true, 0, nil
	}

	// No tokens left, calculate retry-after
	retryAfter := bucket.window - elapsed
	return false, retryAfter, nil
}

// Reset limpa o contador para uma chave
func (rl *MemoryRateLimiter) Reset(key string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	delete(rl.buckets, key)
}

// cleanupLoop remove buckets expirados periodicamente
func (rl *MemoryRateLimiter) cleanupLoop() {
	for {
		select {
		case <-rl.cleanup.C:
			rl.mu.Lock()
			now := time.Now()
			for key, bucket := range rl.buckets {
				if now.Sub(bucket.lastRefill) > bucket.window*2 {
					delete(rl.buckets, key)
				}
			}
			rl.mu.Unlock()
		case <-rl.stopChan:
			rl.cleanup.Stop()
			return
		}
	}
}

// Close para o cleanup loop
func (rl *MemoryRateLimiter) Close() {
	close(rl.stopChan)
}

// LoginRateLimiter combina rate limiting por IP e por email com lockout progressivo
type LoginRateLimiter struct {
	ipLimiter    RateLimiter
	emailLimiter RateLimiter
	lockoutStore *LockoutStore
	// disabled desativa o rate limit/lockout (apenas desenvolvimento).
	disabled bool
}

// SetDisabled liga/desliga o rate limit de login. Em produção permanece ativo.
func (lrl *LoginRateLimiter) SetDisabled(disabled bool) {
	lrl.disabled = disabled
}

// LockoutStore gerencia lockouts progressivos por email
type LockoutStore struct {
	mu       sync.RWMutex
	lockouts map[string]*lockoutInfo
}

type lockoutInfo struct {
	failedAttempts int
	lockedUntil    time.Time
}

func NewLockoutStore() *LockoutStore {
	return &LockoutStore{
		lockouts: make(map[string]*lockoutInfo),
	}
}

// NewLoginRateLimiter cria um rate limiter específico para login
func NewLoginRateLimiter(ipLimiter, emailLimiter RateLimiter) *LoginRateLimiter {
	return &LoginRateLimiter{
		ipLimiter:    ipLimiter,
		emailLimiter: emailLimiter,
		lockoutStore: NewLockoutStore(),
	}
}

// CheckLogin verifica rate limits e lockout para uma tentativa de login
// Retorna (allowed, retryAfter, errorMessage, error)
func (lrl *LoginRateLimiter) CheckLogin(ip, email string) (bool, time.Duration, string, error) {
	if lrl.disabled {
		return true, 0, "", nil
	}

	// 1. Verificar lockout progressivo por email
	lrl.lockoutStore.mu.RLock()
	lockout, exists := lrl.lockoutStore.lockouts[email]
	lrl.lockoutStore.mu.RUnlock()

	if exists && time.Now().Before(lockout.lockedUntil) {
		retryAfter := time.Until(lockout.lockedUntil)
		return false, retryAfter, "Conta temporariamente bloqueada devido a muitas tentativas falhas. Tente novamente mais tarde.", nil
	}

	// 2. Verificar rate limit por IP (mais restritivo: 10 req/min)
	allowed, retryAfter, err := lrl.ipLimiter.Check("ip:"+ip, 10, time.Minute)
	if err != nil {
		return false, 0, "", err
	}
	if !allowed {
		return false, retryAfter, "Muitas tentativas de login deste IP. Tente novamente em " + retryAfter.Round(time.Second).String(), nil
	}

	// 3. Verificar rate limit por email (5 req/15min)
	allowed, retryAfter, err = lrl.emailLimiter.Check("email:"+email, 5, 15*time.Minute)
	if err != nil {
		return false, 0, "", err
	}
	if !allowed {
		return false, retryAfter, "Muitas tentativas para este e-mail. Tente novamente em " + retryAfter.Round(time.Second).String(), nil
	}

	return true, 0, "", nil
}

// RecordFailure registra uma tentativa falha e aplica lockout progressivo se necessário
func (lrl *LoginRateLimiter) RecordFailure(email string) {
	lrl.lockoutStore.mu.Lock()
	defer lrl.lockoutStore.mu.Unlock()

	lockout, exists := lrl.lockoutStore.lockouts[email]
	if !exists {
		lockout = &lockoutInfo{}
		lrl.lockoutStore.lockouts[email] = lockout
	}

	lockout.failedAttempts++

	// Lockout progressivo: 5 falhas = 5min, 10 falhas = 15min, 15+ falhas = 30min
	switch {
	case lockout.failedAttempts >= 15:
		lockout.lockedUntil = time.Now().Add(30 * time.Minute)
	case lockout.failedAttempts >= 10:
		lockout.lockedUntil = time.Now().Add(15 * time.Minute)
	case lockout.failedAttempts >= 5:
		lockout.lockedUntil = time.Now().Add(5 * time.Minute)
	}
}

// RecordSuccess limpa o lockout em caso de login bem-sucedido
func (lrl *LoginRateLimiter) RecordSuccess(email string) {
	lrl.lockoutStore.mu.Lock()
	defer lrl.lockoutStore.mu.Unlock()
	delete(lrl.lockoutStore.lockouts, email)
}
