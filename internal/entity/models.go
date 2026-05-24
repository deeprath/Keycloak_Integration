package entity

import "time"

type Session struct {
	ID               string    `json:"id"`
	UserID           string    `json:"user_id"`
	Email            string    `json:"email"`
	Name             string    `json:"name"`
	Roles            []string  `json:"roles"`
	Groups           []string  `json:"groups"`
	AccessTokenHash  string    `json:"-"`
	RefreshTokenHash string    `json:"-"`
	AccessToken      string    `json:"-"`
	RefreshToken     string    `json:"-"`
	IDToken          string    `json:"-"`
	CreatedAt        time.Time `json:"created_at"`
	LastActivity     time.Time `json:"last_activity"`
	ExpiresAt        time.Time `json:"expires_at"`
	TokenExpiresAt   time.Time `json:"token_expires_at"`
	IPAddress        string    `json:"ip_address"`
	UserAgent        string    `json:"user_agent"`
	MFAVerified      bool      `json:"mfa_verified"`
	RememberMe       bool      `json:"remember_me"`
}

type AuthState struct {
	State        string
	CodeVerifier string
	Nonce        string
	Email        string
	IDPHint      string
	RedirectTo   string
	CreatedAt    time.Time
	ExpiresAt    time.Time
	IPAddress    string
	UserAgent    string
	RememberMe   bool
}

type User struct {
	ID            string    `json:"id"`
	Email         string    `json:"email"`
	Username      string    `json:"username"`
	FirstName     string    `json:"first_name"`
	LastName      string    `json:"last_name"`
	EmailVerified bool      `json:"email_verified"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
	LastLogin     time.Time `json:"last_login"`
}

// Request/Response DTOs

type SignupRequest struct {
	Email       string `json:"email" binding:"required,email"`
	Password    string `json:"password" binding:"required,min=12"`
	FirstName   string `json:"first_name" binding:"required"`
	LastName    string `json:"last_name" binding:"required"`
	CompanyName string `json:"company_name" binding:"required"`
}

type LoginRequest struct {
	Email      string `json:"email" binding:"omitempty,email"`
	RememberMe bool   `json:"remember_me"`
	RedirectTo string `json:"redirect_to"`
}

type AuthResponse struct {
	Success bool   `json:"success"`
	User    *User  `json:"user,omitempty"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

type UserResponse struct {
	ID     string   `json:"id"`
	Email  string   `json:"email"`
	Name   string   `json:"name"`
	Roles  []string `json:"roles"`
	Groups []string `json:"groups"`
}
