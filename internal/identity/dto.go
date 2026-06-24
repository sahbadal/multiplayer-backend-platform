package identity

import (
	"encoding/json"
	"strings"
)

type RegisterInitRequest struct {
	FirstName string `json:"firstName" validate:"required,min=2,max=100"`
	LastName  string `json:"lastName" validate:"required,min=2,max=100"`
	DOB       string `json:"dob" validate:"omitempty,dob_format"`
	Email     string `json:"email" validate:"required,email,max=254"`
}

func (r *RegisterInitRequest) Sanitize() {
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	r.FirstName = strings.TrimSpace(r.FirstName)
	r.LastName = strings.TrimSpace(r.LastName)
	r.DOB = strings.TrimSpace(r.DOB)
}

type RegisterVerifyRequest struct {
	Email string `json:"email" validate:"required,email"`
	Code  string `json:"code" validate:"required,len=6,numeric"`
}

func (r *RegisterVerifyRequest) Sanitize() {
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	r.Code = strings.TrimSpace(r.Code)
}

type LoginChallengeRequest struct {
	Email string `json:"email" validate:"required,email"`
}

func (r *LoginChallengeRequest) Sanitize() {
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
}

type LoginVerifyRequest struct {
	Email      string          `json:"email" validate:"required,email"`
	Credential json.RawMessage `json:"credential" validate:"required,gt=0"`
}

func (r *LoginVerifyRequest) Sanitize() {
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}
