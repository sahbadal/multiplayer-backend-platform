package identity

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"time"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/email"
)

// RegisterPayload carries the user details submitted during registration initiation.
type RegisterPayload struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	DOB       string `json:"dob"`
	Email     string `json:"email"`
}

// pendingRegistration is the temporary struct stored in Valkey
// while the user has not yet verified their OTP.
type pendingRegistration struct {
	Code string          `json:"code"`
	User RegisterPayload `json:"user"`
}

// OTPService encapsulates the logic for handling OTP-based registration.
type OTPService struct {
	repo               UserRepository
	session            cache.SessionStore
	mailer             email.Sender
	otpExpiry          time.Duration
	otpMaxAttempts     int
	otpLockoutDuration time.Duration
}

// NewOTPService constructs a new OTPService with the provided dependencies and configuration.
func NewOTPService(cfg *config.Config, repo UserRepository, store cache.SessionStore, mailer email.Sender) *OTPService {
	return &OTPService{
		repo:               repo,
		session:            store,
		mailer:             mailer,
		otpExpiry:          cfg.OTPExpiry,
		otpMaxAttempts:     cfg.OTPMaxAttempts,
		otpLockoutDuration: cfg.OTPLockoutDuration,
	}
}

// Repo exposes the underlying UserRepository so the handler
// can open a transaction that spans OTP and token writes.
func (s *OTPService) Repo() UserRepository {
	return s.repo
}

// RegisterInit validates that the email is not taken, generates a 6-digit OTP,
// stores the pending registration in Valkey with a TTL, and sends the OTP via email.
func (s *OTPService) RegisterInit(ctx context.Context, p RegisterPayload) (string, error) {
	// Reject if the email is already registered
	_, err := s.repo.GetUserByEmail(ctx, p.Email)
	if err == nil {
		return "", ErrEmailAlreadyExists
	}

	// Generate a cryptographically random 6-digit OTP (100000–999999)
	n, _ := rand.Int(rand.Reader, big.NewInt(900000))
	code := fmt.Sprintf("%06d", n.Int64()+100000)

	data := pendingRegistration{Code: code, User: p}
	dataJSON, _ := json.Marshal(data)

	// Store in Valkey with the configured OTP expiry TTL
	if err := s.session.Set(ctx, keyRegInit(p.Email), string(dataJSON), s.otpExpiry); err != nil {
		return "", fmt.Errorf("session error: %w", err)
	}

	// Deliver the OTP to the user's inbox
	if err := s.mailer.SendOTP(ctx, p.FirstName, p.Email, code); err != nil {
		return "", fmt.Errorf("could not send email: %w", err)
	}

	return code, nil
}

// RegisterVerify checks the submitted OTP against the one stored in Valkey.
// On success it creates the user in Postgres and issues a token pair.
// On failure it tracks attempt counts and locks out after 5 wrong tries.
func (s *OTPService) RegisterVerify(ctx context.Context, email, code string) (*User, error) {
	initKey := keyRegInit(email)
	failKey := keyRegFails(email)

	// Fetch the pending registration — missing key means expired or never sent
	val, err := s.session.Get(ctx, initKey)
	if err != nil {
		return nil, ErrInvalidOTP
	}

	var data pendingRegistration
	if err := json.Unmarshal([]byte(val), &data); err != nil {
		return nil, errors.New("data corruption")
	}

	// Wrong OTP — increment failure counter and check lockout threshold
	if data.Code != code {
		fails, err := s.session.Increment(ctx, failKey)
		if err == nil {
			// Set a 10-minute TTL on the first failure
			if fails == 1 {
				s.session.Expire(ctx, failKey, s.otpLockoutDuration)
			}
			// Lock out after 5 wrong attempts — delete both keys
			if fails >= int64(s.otpMaxAttempts) {
				s.session.Delete(ctx, initKey, failKey)
				return nil, ErrMaxAttemptsReached
			}
		}
		return nil, ErrInvalidOTP
	}

	// OTP matched — clean up Valkey keys immediately
	s.session.Delete(ctx, initKey, failKey)

	// Create the user in Postgres
	dob, _ := time.Parse("2006-01-02", data.User.DOB)
	newUser := &User{
		Email:     data.User.Email,
		FirstName: data.User.FirstName,
		LastName:  data.User.LastName,
		DOB:       &dob,
	}

	return newUser, nil
}
