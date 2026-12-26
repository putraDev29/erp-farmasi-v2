package middleware

import (
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func redactQuery(raw string) string {
	vals, err := url.ParseQuery(raw)
	if err != nil {
		return "[REDACTED]"
	}
	for k := range vals {
		lk := strings.ToLower(k)
		if lk == "token" || lk == "access_token" || lk == "jwt" || lk == "password" || lk == "otp" || lk == "secret" {
			vals.Set(k, "REDACTED")
		}
	}
	return vals.Encode()
}

func StructuredLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		raw := c.Request.URL.RawQuery

		c.Next()

		latency := time.Since(start)
		clientIP := c.ClientIP()
		method := c.Request.Method
		statusCode := c.Writer.Status()

		if raw != "" {
			path = path + "?" + redactQuery(raw)
		}

		log.Printf("[HTTP] %d | %12v | %s | %-7s %s",
			statusCode,
			latency,
			clientIP,
			method,
			path,
		)
	}
}
