package middleware

import (
	"strings"
	"time"

	"farmasi/backend/config"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func CORSMiddleware() gin.HandlerFunc {
	return cors.New(cors.Config{
		AllowOriginFunc: OriginAllowed,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "HEAD"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Requested-With", "X-Company-ID", "X-Branch-ID", "X-Branch-View", "X-Computer-Name", "X-Approval-Reason", "X-Confirm-Unit-Change", "X-Approval-Id", "X-Approval-Code", "X-Real-IP", "X-Real-Ip", "X-Forwarded-For"},
		ExposeHeaders:    []string{"Content-Length", "Content-Disposition"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	})
}

// OriginAllowed: hanya alamat web ERP yang terdaftar di CORS_ALLOWED_ORIGINS (.env).
// Aplikasi HP tidak mengirim Origin, jadi tidak terpengaruh.
func OriginAllowed(origin string) bool {
	if origin == "" {
		return true
	}
	list := ""
	if config.AppConfig != nil {
		list = config.AppConfig.CORSAllowedOrigins
	}
	for _, o := range strings.Split(list, ",") {
		if strings.EqualFold(strings.TrimRight(strings.TrimSpace(o), "/"), strings.TrimRight(origin, "/")) {
			return true
		}
	}
	return false
}
