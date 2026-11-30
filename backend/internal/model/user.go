package model

type Role string

const (
	RoleProvider Role = "provider"
	RoleBorrower Role = "borrower"
)

type User struct {
	ID                int64  `json:"id"`
	Email             string `json:"email"`
	PasswordHash      string `json:"-"`
	Role              Role   `json:"role"`
	IsProfileComplete bool   `json:"is_profile_complete"`
	CreatedAt         string `json:"created_at"`
	UpdatedAt         string `json:"updated_at"`
}

type Profile struct {
	UserID         int64  `json:"user_id"`
	FullName       string `json:"full_name"`
	Phone          string `json:"phone"`
	IdentityNumber string `json:"identity_number"`
	Address        string `json:"address"`
	Institution    string `json:"institution"`
	PhotoKey       string `json:"-"`
	PhotoMime      string `json:"-"`
	HasPhoto       bool   `json:"has_photo"`
	CreatedAt      string `json:"created_at,omitempty"`
	UpdatedAt      string `json:"updated_at,omitempty"`
}

type Session struct {
	ID        string
	UserID    int64
	TokenHash string
	ExpiresAt string
	CreatedAt string
}
