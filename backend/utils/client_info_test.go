package utils

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGetClientIPBehindProxy(t *testing.T) {
	ip := func(remote, fwd string) string {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/", nil)
		c.Request.RemoteAddr = remote + ":5000"
		c.Request.Header.Set("X-Forwarded-For", fwd)
		return GetClientIP(c)
	}
	t.Setenv("TRUSTED_PROXIES", "172.28.0.0/24")
	if got := ip("172.28.0.5", "36.80.1.2"); got != "36.80.1.2" {
		t.Error("lewat Caddy:", got)
	}
	if got := ip("8.8.8.8", "1.1.1.1"); got != "8.8.8.8" {
		t.Error("header palsu dipercaya:", got)
	}
	t.Setenv("TRUSTED_PROXIES", "")
	if got := ip("172.28.0.5", "36.80.1.2"); got != "172.28.0.5" {
		t.Error("tanpa pengaturan:", got)
	}
}
