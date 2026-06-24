package identity

import (
	"time"
)

// User table
type User struct {
	ID        string     `json:"id" db:"id"` // UUID
	Email     string     `json:"email" db:"email"`
	FirstName string     `json:"firstName" db:"first_name"`
	LastName  string     `json:"lastName" db:"last_name"`
	DOB       *time.Time `json:"dob" db:"dob"`
	CreatedAt time.Time  `json:"createdAt" db:"created_at"`
	DeletedAt *time.Time `json:"-" db:"deleted_at"`
}

// Credential (WebAuthn)
type Credential struct {
	ID             string    `json:"id" db:"id"`
	UserID         string    `json:"userId" db:"user_id"`
	CredentialID   []byte    `json:"-" db:"credential_id"`
	PublicKey      []byte    `json:"-" db:"public_key"`
	SignCount      int64     `json:"signCount" db:"sign_count"`
	DeviceName     string    `json:"deviceName" db:"device_name"`
	BackupEligible bool      `json:"backupEligible" db:"backup_eligible"`
	BackupState    bool      `json:"backupState" db:"backup_state"`
	CreatedAt      time.Time `json:"createdAt" db:"created_at"`
}

// RefreshToken table
type RefreshToken struct {
	ID        string    `db:"id"`
	UserID    string    `db:"user_id"`
	TokenHash string    `db:"token_hash"`
	ExpiresAt time.Time `db:"expires_at"`
	Revoked   bool      `db:"revoked"`
	CreatedAt time.Time `db:"created_at"`
}
