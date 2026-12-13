package utils

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type JWTClaim struct {
	UserID    uuid.UUID `json:"user_id"`
	CompanyID uuid.UUID `json:"company_id"`
	BranchID  uuid.UUID `json:"branch_id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Roles     []string  `json:"roles"`
	// SessionID: baris user_sessions (bisa dicabut Superadmin). Client: web | mobile.
	SessionID string `json:"sid,omitempty"`
	Client    string `json:"cli,omitempty"`
	// Purpose: kosong = token akses; "mfa" = token sementara antara password dan kode authenticator.
	Purpose string `json:"pur,omitempty"`
	jwt.RegisteredClaims
}

func GenerateToken(userID, companyID, branchID uuid.UUID, username, email string, roles []string, secret string, expHours int, sessionID, client string) (string, error) {
	claims := &JWTClaim{
		UserID:    userID,
		CompanyID: companyID,
		BranchID:  branchID,
		Username:  username,
		Email:     email,
		Roles:     roles,
		SessionID: sessionID,
		Client:    client,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(expHours) * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			Issuer:    "farmasi-erp",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

func ValidateToken(tokenString, secret string) (*JWTClaim, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaim{}, func(t *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})

	if err != nil {
		return nil, err
	}

	claims, ok := token.Claims.(*JWTClaim)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}

	return claims, nil
}

// GenerateMFAToken: token sementara (10 menit) setelah password benar, untuk langkah kode authenticator.
func GenerateMFAToken(userID uuid.UUID, client, secret string) (string, error) {
	claims := &JWTClaim{
		UserID:  userID,
		Client:  client,
		Purpose: "mfa",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(10 * time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "farmasi-erp",
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

// ValidateMFAToken: hanya menerima token sementara langkah authenticator.
func ValidateMFAToken(tokenString, secret string) (*JWTClaim, error) {
	claims, err := ValidateToken(tokenString, secret)
	if err != nil {
		return nil, err
	}
	if claims.Purpose != "mfa" {
		return nil, errors.New("bukan token verifikasi")
	}
	return claims, nil
}
