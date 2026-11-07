package web

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLoginLimiterIsBoundedAndPrunesExpiredEntries(t *testing.T) {
	limiter := newLoginLimiter()
	now := time.Now()
	for i := 0; i < maxLoginEntries; i++ {
		if !limiter.allow(fmt.Sprintf("ip-%d", i), now) {
			t.Fatalf("entry %d was unexpectedly rejected", i)
		}
	}
	if limiter.allow("overflow", now) {
		t.Fatal("new entry should be rejected at the configured cap")
	}
	if limiter.allow("fresh", now.Add(loginWindow+time.Minute)) != true {
		t.Fatal("new entry should be accepted after stale entries are pruned")
	}
	if len(limiter.entries) != 1 {
		t.Fatalf("stale entries were not removed; remaining=%d", len(limiter.entries))
	}
}

func TestForwardedClientIPRequiresTrustedProxy(t *testing.T) {
	app := &App{trustedProxies: parseTrustedProxyCIDRs("127.0.0.0/8,::1/128")}
	request := httptest.NewRequest("POST", "/login", nil)
	request.RemoteAddr = "198.51.100.8:443"
	request.Header.Set("X-Forwarded-For", "203.0.113.9")
	if got := app.clientAddress(request); got != "198.51.100.8" {
		t.Fatalf("untrusted forwarded header was accepted: got %q", got)
	}
	request.RemoteAddr = "127.0.0.1:8080"
	request.Header.Set("X-Forwarded-For", "198.51.100.66, 203.0.113.9, 127.0.0.2")
	if got := app.clientAddress(request); got != "203.0.113.9" {
		t.Fatalf("right-to-left trusted proxy walk returned wrong client: got %q", got)
	}
}
