package identity

import "errors"

var (
	ErrInvalidOTP         = errors.New("invalid or expired OTP")
	ErrMaxAttemptsReached = errors.New("maximum attempts exceeded, OTP invalidated")
	ErrUserNotFound       = errors.New("user not found")
	ErrInvalidToken       = errors.New("invalid or expired token")
	ErrEmailAlreadyExists = errors.New("email already registered")
	ErrTokenAlreadyUsed   = errors.New("token already used — all sessions revoked for security")
)
