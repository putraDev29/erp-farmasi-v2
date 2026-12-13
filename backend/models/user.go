package models

import (
	"time"

	"github.com/google/uuid"
)

type Permission struct {
	BaseModel
	Name        string `gorm:"size:100;uniqueIndex;not null" json:"name"` // e.g. "product:create"
	Module      string `gorm:"size:50;not null;index" json:"module"`     // e.g. "master", "purchasing", "sales"
	Description string `gorm:"size:255" json:"description"`
}

type Role struct {
	BaseModel
	Name              string                 `gorm:"size:50;uniqueIndex;not null" json:"name"`
	Description       string                 `gorm:"size:255" json:"description"`
	IsSystem          bool                   `gorm:"default:false" json:"is_system"`
	Permissions       []Permission           `gorm:"many2many:role_permissions;" json:"permissions,omitempty"`
	ModulePermissions []RoleModulePermission `gorm:"foreignKey:RoleID" json:"module_permissions,omitempty"`
}

type RoleModulePermission struct {
	BaseModel
	RoleID                uuid.UUID `gorm:"type:uuid;index;not null" json:"role_id"`
	Category              string    `gorm:"size:50;not null" json:"category"`
	Module                string    `gorm:"size:255;not null" json:"module"`
	CanOpen               bool      `gorm:"default:false" json:"can_open"`
	CanCreate             bool      `gorm:"default:false" json:"can_create"`
	CanEdit               bool      `gorm:"default:false" json:"can_edit"`
	CanDelete             bool      `gorm:"default:false" json:"can_delete"`
	LockTransactionNumber bool      `gorm:"default:false" json:"lock_transaction_number"`
	LockDate              bool      `gorm:"default:false" json:"lock_date"`
	Value                 int       `gorm:"default:0" json:"value"`
}

type RolePermission struct {
	RoleID       uuid.UUID `gorm:"type:uuid;primaryKey" json:"role_id"`
	PermissionID uuid.UUID `gorm:"type:uuid;primaryKey" json:"permission_id"`
}

type User struct {
	BaseModel
	CompanyID           uuid.UUID  `gorm:"type:uuid;index" json:"company_id"`
	BranchID            uuid.UUID  `gorm:"type:uuid;index" json:"branch_id"`
	Username            string     `gorm:"size:50;uniqueIndex;not null" json:"username"`
	Email               string     `gorm:"size:100;uniqueIndex;not null" json:"email"`
	PasswordHash        string     `gorm:"size:255;not null" json:"-"`
	FullName            string     `gorm:"size:150;not null" json:"full_name"`
	Phone               string     `gorm:"size:30" json:"phone"`
	IsActive            bool       `gorm:"default:true" json:"is_active"`
	DeactivatedAt       *time.Time `json:"deactivated_at"` // resign / diberhentikan (IsActive = false)
	DeactivatedReason   string     `gorm:"size:255" json:"deactivated_reason"`
	// Owner: boleh membuka semua unit usaha (PBF & Apotek) dan semua cabang
	IsOwner             bool       `gorm:"default:false" json:"is_owner"`
	LastLoginAt         *time.Time `json:"last_login_at"`
	LoginPeriodActive   bool       `gorm:"default:false" json:"login_period_active"`
	LoginPeriodFrom     string     `gorm:"size:10;default:'08:00'" json:"login_period_from"`
	LoginPeriodTo       string     `gorm:"size:10;default:'21:00'" json:"login_period_to"`
	LoginWithShift      bool       `gorm:"default:false" json:"login_with_shift"`
	WaDeviceID          string     `gorm:"size:100" json:"wa_device_id"`
	WarehouseAccessType string     `gorm:"size:50;default:'ALL'" json:"warehouse_access_type"`
	FailedLogins        int        `gorm:"default:0" json:"failed_logins"`          // salah password berturut-turut
	LockedUntil         *time.Time `json:"locked_until"`                             // terkunci sementara setelah 5x salah
	MustChangePassword  bool       `gorm:"default:false" json:"must_change_password"` // wajib ganti password saat login berikutnya

	// Authenticator (TOTP). Rahasia disimpan terenkripsi; kode cadangan disimpan sebagai hash (JSON array).
	TOTPSecret      string     `gorm:"column:totp_secret;size:255" json:"-"`
	TOTPEnabled     bool       `gorm:"column:totp_enabled;default:false" json:"totp_enabled"`
	TOTPEnabledAt   *time.Time `gorm:"column:totp_enabled_at" json:"totp_enabled_at"`
	TOTPLastCounter int64      `gorm:"column:totp_last_counter;default:0" json:"-"`
	TOTPBackupCodes string     `gorm:"column:totp_backup_codes;type:text" json:"-"`

	Company         *Company          `gorm:"foreignKey:CompanyID" json:"company,omitempty"`
	Branch          *Branch           `gorm:"foreignKey:BranchID" json:"branch,omitempty"`
	Roles           []Role            `gorm:"many2many:user_roles;" json:"roles,omitempty"`
	BranchAccesses  []BranchAccess    `gorm:"foreignKey:UserID" json:"branch_accesses,omitempty"`
	WarehouseAccesses []WarehouseAccess `gorm:"foreignKey:UserID" json:"warehouse_accesses,omitempty"`
}

type UserRole struct {
	UserID uuid.UUID `gorm:"type:uuid;primaryKey" json:"user_id"`
	RoleID uuid.UUID `gorm:"type:uuid;primaryKey" json:"role_id"`
}

type BranchAccess struct {
	UserID   uuid.UUID `gorm:"type:uuid;primaryKey" json:"user_id"`
	BranchID uuid.UUID `gorm:"type:uuid;primaryKey" json:"branch_id"`
}

type WarehouseAccess struct {
	UserID      uuid.UUID `gorm:"type:uuid;primaryKey" json:"user_id"`
	WarehouseID uuid.UUID `gorm:"type:uuid;primaryKey" json:"warehouse_id"`
}
