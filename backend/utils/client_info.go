package utils

import (
	"net"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

var cachedRealIP string

// GetClientIP mengembalikan alamat IP client. Header X-Real-IP / X-Forwarded-For dari browser tidak dipercaya
// (bisa diisi sembarang); X-Forwarded-For hanya dipakai bila permintaan datang dari proxy di server yang sama.
func GetClientIP(c *gin.Context) string {
	if c != nil && c.Request != nil {
		host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		if err != nil {
			host = c.Request.RemoteAddr
		}
		ip := net.ParseIP(host)
		if ip != nil && ip.IsLoopback() {
			if fwd := strings.TrimSpace(c.GetHeader("X-Forwarded-For")); fwd != "" {
				parts := strings.Split(fwd, ",")
				if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
					return last
				}
			}
		} else if host != "" {
			return host
		}
	}

	// Akses dari komputer server sendiri: tampilkan IP jaringan lokal mesin
	if cachedRealIP != "" {
		return cachedRealIP
	}

	// Cari IP IPv4 non-loopback lokal mesin
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
				if ip4 := ipnet.IP.To4(); ip4 != nil {
					cachedRealIP = ip4.String()
					return cachedRealIP
				}
			}
		}
	}

	cachedRealIP = "127.0.0.1"
	return cachedRealIP
}

// GetComputerName mengembalikan nama komputer riil client / workstation
func GetComputerName(c *gin.Context, fallback ...string) string {
	if c != nil {
		if val := strings.TrimSpace(c.GetHeader("X-Computer-Name")); val != "" && val != "WEB-CLIENT" && val != "SERVER" && val != "Desktop (Windows)" && val != "-" {
			return val
		}
	}
	for _, f := range fallback {
		fTrim := strings.TrimSpace(f)
		if fTrim != "" && fTrim != "WEB-CLIENT" && fTrim != "SERVER" && fTrim != "Desktop (Windows)" && fTrim != "-" {
			return fTrim
		}
	}
	if comp := strings.TrimSpace(os.Getenv("COMPUTERNAME")); comp != "" {
		return comp
	}
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
		return strings.TrimSpace(host)
	}
	return "ISB-SEWA11-S-NB"
}
