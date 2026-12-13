package middleware

import (
	"net/http"
	"sync"
	"time"

	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
)

// IPRateLimit membatasi jumlah permintaan per alamat IP dalam satu jendela waktu
// (dipakai untuk login & verifikasi kode agar tidak bisa ditebak beruntun).
func IPRateLimit(max int, window time.Duration) gin.HandlerFunc {
	type bucket struct {
		start time.Time
		count int
	}
	var mu sync.Mutex
	hits := map[string]*bucket{}
	lastSweep := time.Now()

	return func(c *gin.Context) {
		ip := utils.GetClientIP(c)
		now := time.Now()
		mu.Lock()
		if now.Sub(lastSweep) > window {
			for k, b := range hits {
				if now.Sub(b.start) > window {
					delete(hits, k)
				}
			}
			lastSweep = now
		}
		b := hits[ip]
		if b == nil || now.Sub(b.start) > window {
			b = &bucket{start: now}
			hits[ip] = b
		}
		b.count++
		over := b.count > max
		retry := int((window - now.Sub(b.start)).Seconds()) + 1
		mu.Unlock()

		if over {
			c.Header("Retry-After", itoa(retry))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"success": false,
				"message": "Terlalu banyak percobaan dari perangkat/jaringan ini. Coba lagi beberapa menit lagi.",
			})
			return
		}
		c.Next()
	}
}

func itoa(n int) string {
	if n <= 0 {
		return "1"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
