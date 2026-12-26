package middleware

import (
	"os"
	"strconv"
	"sync"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"

	"github.com/google/uuid"
)

// Cek sesi login per permintaan API dengan cache singkat, supaya tidak menambah query di setiap request.
// Sesi yang dicabut (paksa keluar / reset authenticator) langsung dibuang dari cache lewat ForgetSession,
// jadi berlaku seketika di server ini.

type sessEntry struct {
	ok      bool
	checked time.Time
	seenAt  time.Time
}

var (
	sessMu    sync.Mutex
	sessCache = map[uuid.UUID]*sessEntry{}
)

const (
	sessTTL      = 30 * time.Second
	sessSeenStep = 2 * time.Minute
)

// mobileIdleLimit: sesi aplikasi HP yang tidak dipakai selama ini otomatis berakhir (MOBILE_IDLE_HOURS, bawaan 24 jam).
func mobileIdleLimit() time.Duration {
	h, err := strconv.Atoi(os.Getenv("MOBILE_IDLE_HOURS"))
	if err != nil || h < 1 {
		h = 24
	}
	return time.Duration(h) * time.Hour
}

// SessionActive: true bila sesi ada, belum dicabut, dan belum kedaluwarsa. Sekalian memperbarui last_seen_at (tiap 2 menit).
func SessionActive(sid uuid.UUID) bool {
	now := time.Now()
	sessMu.Lock()
	e := sessCache[sid]
	if e != nil && now.Sub(e.checked) < sessTTL {
		ok := e.ok
		touch := ok && now.Sub(e.seenAt) >= sessSeenStep
		if touch {
			e.seenAt = now
		}
		sessMu.Unlock()
		if touch {
			go database.DB.Model(&models.UserSession{}).Where("id = ?", sid).Update("last_seen_at", now)
		}
		return ok
	}
	sessMu.Unlock()

	var s models.UserSession
	ok := database.DB.Select("id, client, revoked_at, expires_at, last_seen_at").First(&s, "id = ?", sid).Error == nil &&
		s.RevokedAt == nil && s.ExpiresAt.After(now)
	if ok && s.Client == "mobile" && now.Sub(s.LastSeenAt) >= mobileIdleLimit() {
		// HP tidak dipakai lebih dari batas: sesi diakhiri, harus login lagi
		ok = false
		database.DB.Model(&models.UserSession{}).Where("id = ? AND revoked_at IS NULL", sid).
			Updates(map[string]interface{}{"revoked_at": now, "revoke_reason": "Tidak dipakai melebihi batas"})
	}
	seen := s.LastSeenAt
	if ok && now.Sub(seen) >= sessSeenStep {
		database.DB.Model(&models.UserSession{}).Where("id = ?", sid).Update("last_seen_at", now)
		seen = now
	}
	sessMu.Lock()
	if len(sessCache) > 20000 { // jaga memori
		sessCache = map[uuid.UUID]*sessEntry{}
	}
	sessCache[sid] = &sessEntry{ok: ok, checked: now, seenAt: seen}
	sessMu.Unlock()
	return ok
}

// ForgetSession membuang sesi dari cache (dipanggil setelah sesi dicabut).
func ForgetSession(ids ...uuid.UUID) {
	sessMu.Lock()
	for _, id := range ids {
		delete(sessCache, id)
	}
	sessMu.Unlock()
}
