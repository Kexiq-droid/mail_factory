package security

import (
	"testing"
	"time"
)

func TestRateLimiterWindow(t *testing.T) {
	l := NewRateLimiter(2, 50*time.Millisecond)
	if !l.Allow("127.0.0.1") || !l.Allow("127.0.0.1") {
		t.Fatal("first two requests should pass")
	}
	if l.Allow("127.0.0.1") {
		t.Fatal("third request should be limited")
	}
	time.Sleep(60 * time.Millisecond)
	if !l.Allow("127.0.0.1") {
		t.Fatal("new window should pass")
	}
}
