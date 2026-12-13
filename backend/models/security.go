package models

import (
	"time"

	"github.com/google/uuid"
)

// UserSession: satu baris per login yang berhasil. Token akses membawa ID sesi ini (klaim "sid"),
// sehingga Superadmin bisa memaksa keluar (RevokedAt diisi) sebelum token kedaluwarsa.
type UserSession struct {
	ID           uuid.UUID  `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	UserID       uuid.UUID  `gorm:"type:uuid;index;not null" json:"user_id"`
	CompanyID    uuid.UUID  `gorm:"type:uuid;index" json:"company_id"`
	Client       string     `gorm:"size:20;not null;default:'web'" json:"client"`      // web | mobile
	Method       string     `gorm:"size:30;not null;default:'password'" json:"method"` // password | authenticator | kode_cadangan | daftar
	IPAddress    string     `gorm:"size:64" json:"ip_address"`
	UserAgent    string     `gorm:"size:255" json:"user_agent"`
	Device       string     `gorm:"size:100" json:"device"`
	CreatedAt    time.Time  `gorm:"index" json:"created_at"`
	LastSeenAt   time.Time  `json:"last_seen_at"`
	ExpiresAt    time.Time  `gorm:"index" json:"expires_at"`
	RevokedAt    *time.Time `gorm:"index" json:"revoked_at"`
	RevokedBy    *uuid.UUID `gorm:"type:uuid" json:"revoked_by"`
	RevokeReason string     `gorm:"size:100" json:"revoke_reason"`

	User *User `gorm:"foreignKey:UserID" json:"user,omitempty"`
}
