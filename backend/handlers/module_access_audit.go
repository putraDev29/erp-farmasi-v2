package handlers

import (
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

// MODULE_ACCESS_MODE mengatur rute yang belum punya aturan di apiRules:
//
//	log    (bawaan) : tetap diizinkan, tetapi dicatat sekali per rute di log server
//	strict          : ditolak (403) untuk non-admin
//
// Alur peralihan: jalankan mode log, daftarkan semua rute yang tercatat, lalu ganti ke strict.
func moduleAccessStrict() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("MODULE_ACCESS_MODE")), "strict")
}

var unruledSeen sync.Map

// noteUnruled mencatat rute tanpa aturan satu kali saja. true bila baru pertama terlihat.
func noteUnruled(method, path string) bool {
	_, loaded := unruledSeen.LoadOrStore(method+" "+path, true)
	if !loaded {
		mode := "log"
		if moduleAccessStrict() {
			mode = "strict"
		}
		log.Printf("[module-access] rute tanpa aturan (%s): %s %s", mode, method, path)
	}
	return !loaded
}

func denyUnruled(c *gin.Context, path string) {
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
		"success": false,
		"message": "Akses ditolak: fitur ini belum diatur hak aksesnya. Hubungi Administrator.",
	})
}

// publicAPIPrefixes: rute di luar ModuleAccess (login, health, websocket) tidak perlu aturan.
var publicAPIPrefixes = []string{"/auth/", "/health", "/ws"}

// AuditModuleRules mendaftar semua rute /api/v1 yang belum punya aturan di apiRules (saat server start).
func AuditModuleRules(r *gin.Engine) []string {
	seen := map[string]bool{}
	var out []string
	for _, ro := range r.Routes() {
		if !strings.HasPrefix(ro.Path, "/api/v1/") {
			continue
		}
		path := strings.TrimPrefix(paramSeg.ReplaceAllString(ro.Path, "/*"), "/api/v1")
		skip := false
		for _, p := range publicAPIPrefixes {
			if strings.HasPrefix(path, p) {
				skip = true
			}
		}
		if skip || findRule(path) != nil {
			continue
		}
		k := ro.Method + " " + path
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	sort.Strings(out)
	mode := "log"
	if moduleAccessStrict() {
		mode = "strict"
	}
	log.Printf("[module-access] mode=%s, %d rute belum punya aturan", mode, len(out))
	for _, k := range out {
		log.Printf("[module-access]   - %s", k)
	}
	return out
}
