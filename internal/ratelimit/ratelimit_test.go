package ratelimit

import (
	"testing"
	"time"
)

func TestMemoryRateLimiter_Basic(t *testing.T) {
	rl := NewMemoryRateLimiter()
	defer rl.Close()

	key := "test-key"
	limit := 5
	window := time.Minute

	// First 5 requests should be allowed
	for i := 0; i < limit; i++ {
		allowed, retryAfter, err := rl.Check(key, limit, window)
		if err != nil {
			t.Fatalf("Check returned error: %v", err)
		}
		if !allowed {
			t.Errorf("Request %d should be allowed, got retryAfter=%v", i+1, retryAfter)
		}
		if retryAfter != 0 {
			t.Errorf("Request %d should have retryAfter=0, got %v", i+1, retryAfter)
		}
	}

	// 6th request should be denied
	allowed, retryAfter, err := rl.Check(key, limit, window)
	if err != nil {
		t.Fatalf("Check returned error: %v", err)
	}
	if allowed {
		t.Error("6th request should be denied")
	}
	if retryAfter <= 0 {
		t.Errorf("retryAfter should be > 0, got %v", retryAfter)
	}
}

func TestMemoryRateLimiter_WindowExpiry(t *testing.T) {
	rl := NewMemoryRateLimiter()
	defer rl.Close()

	key := "test-window"
	limit := 2
	window := 50 * time.Millisecond

	// Use 2 requests
	allowed, _, err := rl.Check(key, limit, window)
	if err != nil || !allowed {
		t.Fatal("First request should be allowed")
	}
	allowed, _, err = rl.Check(key, limit, window)
	if err != nil || !allowed {
		t.Fatal("Second request should be allowed")
	}

	// 3rd should be denied
	allowed, _, err = rl.Check(key, limit, window)
	if err != nil {
		t.Fatalf("Check returned error: %v", err)
	}
	if allowed {
		t.Error("3rd request should be denied before window expiry")
	}

	// Wait for window to expire
	time.Sleep(window + 10*time.Millisecond)

	// Should be allowed again
	allowed, retryAfter, err := rl.Check(key, limit, window)
	if err != nil {
		t.Fatalf("Check returned error: %v", err)
	}
	if !allowed {
		t.Error("Request after window expiry should be allowed")
	}
	if retryAfter != 0 {
		t.Errorf("retryAfter should be 0 after window expiry, got %v", retryAfter)
	}
}

func TestMemoryRateLimiter_DifferentKeys(t *testing.T) {
	rl := NewMemoryRateLimiter()
	defer rl.Close()

	limit := 2
	window := time.Minute

	// Exhaust key1
	rl.Check("key1", limit, window)
	rl.Check("key1", limit, window)
	allowed, _, _ := rl.Check("key1", limit, window)
	if allowed {
		t.Error("key1 should be exhausted")
	}

	// key2 should still work
	allowed, _, _ = rl.Check("key2", limit, window)
	if !allowed {
		t.Error("key2 should be allowed")
	}
}

func TestMemoryRateLimiter_Reset(t *testing.T) {
	rl := NewMemoryRateLimiter()
	defer rl.Close()

	key := "test-reset"
	limit := 2
	window := time.Minute

	// Exhaust the key
	rl.Check(key, limit, window)
	rl.Check(key, limit, window)
	allowed, _, _ := rl.Check(key, limit, window)
	if allowed {
		t.Error("Should be denied before reset")
	}

	// Reset
	rl.Reset(key)

	// Should work again
	allowed, retryAfter, _ := rl.Check(key, limit, window)
	if !allowed {
		t.Error("Should be allowed after reset")
	}
	if retryAfter != 0 {
		t.Errorf("retryAfter should be 0 after reset, got %v", retryAfter)
	}
}

func TestLoginRateLimiter_Basic(t *testing.T) {
	ipLimiter := NewMemoryRateLimiter()
	emailLimiter := NewMemoryRateLimiter()
	lrl := NewLoginRateLimiter(ipLimiter, emailLimiter)

	ip := "192.168.1.1"
	email := "test@example.com"

	// First 5 requests should be allowed (email limit)
	for i := 0; i < 5; i++ {
		allowed, retryAfter, msg, err := lrl.CheckLogin(ip, email)
		if err != nil {
			t.Fatalf("CheckLogin returned error: %v", err)
		}
		if !allowed {
			t.Errorf("Request %d should be allowed, got msg=%s retryAfter=%v", i+1, msg, retryAfter)
		}
	}

	// 6th request should be denied (email limit)
	allowed, _, msg, err := lrl.CheckLogin(ip, email)
	if err != nil {
		t.Fatalf("CheckLogin returned error: %v", err)
	}
	if allowed {
		t.Error("6th request should be denied due to email limit")
	}
	if msg == "" {
		t.Error("Should have error message")
	}
}

func TestLoginRateLimiter_IPLimit(t *testing.T) {
	ipLimiter := NewMemoryRateLimiter()
	emailLimiter := NewMemoryRateLimiter()
	lrl := NewLoginRateLimiter(ipLimiter, emailLimiter)

	ip := "192.168.1.100"

	// Exhaust IP limit (10 req/min) - use different emails to avoid email limit
	for i := 0; i < 10; i++ {
		email := "test2_" + string(rune('a'+i)) + "@example.com"
		allowed, _, _, err := lrl.CheckLogin(ip, email)
		if err != nil {
			t.Fatalf("CheckLogin returned error: %v", err)
		}
		if !allowed {
			t.Errorf("Request %d should be allowed", i+1)
		}
	}

	// 11th should be denied (same IP, new email)
	allowed, _, msg, err := lrl.CheckLogin(ip, "new@example.com")
	if err != nil {
		t.Fatalf("CheckLogin returned error: %v", err)
	}
	if allowed {
		t.Error("11th request should be denied due to IP limit")
	}
	if msg == "" {
		t.Error("Should have error message")
	}
}

func TestLoginRateLimiter_LockoutProgressive(t *testing.T) {
	ipLimiter := NewMemoryRateLimiter()
	emailLimiter := NewMemoryRateLimiter()
	lrl := NewLoginRateLimiter(ipLimiter, emailLimiter)

	ip := "192.168.1.200"
	email := "lockout@example.com"

	// Record 4 failures - should not lockout yet
	for i := 0; i < 4; i++ {
		lrl.RecordFailure(email)
		allowed, _, _, _ := lrl.CheckLogin(ip, email)
		if !allowed {
			t.Errorf("After %d failures, should not be locked out", i+1)
		}
	}

	// 5th failure - should lockout for 5 minutes
	lrl.RecordFailure(email)
	allowed, retryAfter, msg, _ := lrl.CheckLogin(ip, email)
	if allowed {
		t.Error("After 5 failures, should be locked out")
	}
	if retryAfter < 4*time.Minute || retryAfter > 6*time.Minute {
		t.Errorf("Lockout should be ~5 minutes, got %v", retryAfter)
	}
	if msg == "" {
		t.Error("Should have lockout message")
	}

	// 10th failure - should lockout for 15 minutes
	for i := 0; i < 5; i++ {
		lrl.RecordFailure(email)
	}
	allowed, retryAfter, _, _ = lrl.CheckLogin(ip, email)
	if allowed {
		t.Error("After 10 failures, should be locked out")
	}
	if retryAfter < 14*time.Minute || retryAfter > 16*time.Minute {
		t.Errorf("Lockout should be ~15 minutes, got %v", retryAfter)
	}

	// 15th failure - should lockout for 30 minutes
	for i := 0; i < 5; i++ {
		lrl.RecordFailure(email)
	}
	allowed, retryAfter, _, _ = lrl.CheckLogin(ip, email)
	if allowed {
		t.Error("After 15 failures, should be locked out")
	}
	if retryAfter < 29*time.Minute || retryAfter > 31*time.Minute {
		t.Errorf("Lockout should be ~30 minutes, got %v", retryAfter)
	}
}

func TestLoginRateLimiter_SuccessClearsLockout(t *testing.T) {
	ipLimiter := NewMemoryRateLimiter()
	emailLimiter := NewMemoryRateLimiter()
	lrl := NewLoginRateLimiter(ipLimiter, emailLimiter)

	ip := "192.168.1.201"
	email := "success@example.com"

	// Record 5 failures to trigger lockout
	for i := 0; i < 5; i++ {
		lrl.RecordFailure(email)
	}
	allowed, _, _, _ := lrl.CheckLogin(ip, email)
	if allowed {
		t.Error("Should be locked out after 5 failures")
	}

	// Record success - should clear lockout
	lrl.RecordSuccess(email)
	allowed, _, _, _ = lrl.CheckLogin(ip, email)
	if !allowed {
		t.Error("Should be allowed after success clears lockout")
	}
}

// TestLoginRateLimiterDisabled garante que o modo desativado (dev) nunca
// bloqueia, mesmo após muitas tentativas.
func TestLoginRateLimiterDisabled(t *testing.T) {
	lrl := NewLoginRateLimiter(NewMemoryRateLimiter(), NewMemoryRateLimiter())
	lrl.SetDisabled(true)

	for i := 0; i < 50; i++ {
		allowed, _, _, err := lrl.CheckLogin("1.2.3.4", "user@example.com")
		if err != nil {
			t.Fatalf("CheckLogin returned error: %v", err)
		}
		if !allowed {
			t.Fatalf("disabled limiter should always allow (iteration %d)", i)
		}
	}
}
