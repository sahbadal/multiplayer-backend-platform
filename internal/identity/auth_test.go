package identity

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/database"
)

// MockMailer satisfies the email.Sender interface without sending real emails.
type MockMailer struct{}

func (m *MockMailer) SendOTP(_ context.Context, _, _, _ string) error {
	return nil
}

// newTestService spins up a real AuthService
func newTestService(t *testing.T) (*OTPService, *TokenService, UserRepository) {
	t.Helper()

	cfg := &config.Config{
		DBUrl:              "postgres://postgres:password8541@localhost:5432/app_db?sslmode=disable",
		ValkeyAddr:         "localhost:6379",
		AccessPasetoKey:    "707172737475767778797a7b7c7d7e7f808182838485868788898a8b8c8d8e8f",
		RefreshPasetoKey:   "8f8e8d8c8b8a898887868584838281807f7e7d7c7b7a79787776757473727170",
		OTPExpiry:          5 * time.Minute,
		OTPMaxAttempts:     5,
		OTPLockoutDuration: 10 * time.Minute,
		AccessTokenExpiry:  15 * time.Minute,
		RefreshTokenExpiry: 7 * 24 * time.Hour,
		DBMinConns:         2,
		DBMaxConns:         10,
		DBMaxConnIdle:      15 * time.Minute,
		ResendKey:          "mock_key",
		ResendURL:          "https://mock.resend.invalid",
		ResendFrom:         "noreply@test.com",
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelStartup()

	dbPool, err := database.NewPostgres(startupCtx, cfg)
	if err != nil {
		t.Skip("Skipping integration test: Postgres not available on localhost:5432")
		return nil, nil, nil
	}
	t.Cleanup(func() {
		_, err := dbPool.Exec(context.Background(), "TRUNCATE users, refresh_tokens, credentials RESTART IDENTITY CASCADE")
		if err != nil {
			t.Logf("Cleanup failed: %v", err)
		}
		dbPool.Close()
	})

	vk, err := database.NewValkey(startupCtx, cfg)
	if err != nil {
		t.Skip("Skipping integration test: Valkey not available on localhost:6379")
		return nil, nil, nil
	}
	t.Cleanup(func() {
		vk.Do(context.Background(), vk.B().Flushdb().Build())
		vk.Close()
	})

	store := cache.NewValkeyStore(vk)
	repo := NewUserRepository(dbPool)
	otpSvc := NewOTPService(cfg, repo, store, &MockMailer{})

	tokenSvc, err := NewTokenService(cfg, repo)
	if err != nil {
		t.Fatalf("token service init failed: %v", err)
	}

	return otpSvc, tokenSvc, repo
}

// registerUser is a test helper that replicates the full RegisterVerify handler flow:
// OTP verify + CreateUser + IssueTokenPairTx all in one atomic transaction.
func registerUser(t *testing.T, otpSvc *OTPService, tokenSvc *TokenService, ctx context.Context, payload RegisterPayload) (*User, string, string) {
	t.Helper()

	otp, err := otpSvc.RegisterInit(ctx, payload)
	if err != nil {
		t.Fatalf("RegisterInit failed: %v", err)
	}

	// Step 1: Validate OTP — no DB write yet
	user, err := otpSvc.RegisterVerify(ctx, payload.Email, otp)
	if err != nil {
		t.Fatalf("RegisterVerify failed: %v", err)
	}

	// Step 2: CreateUser + InsertRefreshToken in one atomic transaction
	var accessToken, refreshToken string
	err = otpSvc.Repo().ExecTx(ctx, func(txRepo UserRepository) error {
		if err := txRepo.CreateUser(ctx, user); err != nil {
			return err
		}
		var txErr error
		accessToken, refreshToken, txErr = tokenSvc.IssueTokenPairTx(ctx, txRepo, user)
		return txErr
	})
	if err != nil {
		t.Fatalf("registration transaction failed: %v", err)
	}

	return user, accessToken, refreshToken
}

// uniqueEmail generates a unique email per test run to avoid collisions.
func uniqueEmail() string {
	return fmt.Sprintf("test-%d@example.com", time.Now().UnixNano())
}

// Registration Tests
func TestRegisterInit_Success(t *testing.T) {
	otpSvc, _, _ := newTestService(t)
	ctx := context.Background()

	payload := RegisterPayload{
		FirstName: "Test",
		LastName:  "User",
		DOB:       "2000-01-01",
		Email:     uniqueEmail(),
	}

	otp, err := otpSvc.RegisterInit(ctx, payload)
	if err != nil {
		t.Fatalf("RegisterInit failed: %v", err)
	}
	if len(otp) != 6 {
		t.Errorf("expected 6-digit OTP, got %q", otp)
	}
}

func TestRegisterInit_DuplicateEmail(t *testing.T) {
	otpSvc, tokenSvc, _ := newTestService(t)
	ctx := context.Background()

	payload := RegisterPayload{
		FirstName: "Test",
		LastName:  "User",
		DOB:       "2000-01-01",
		Email:     uniqueEmail(),
	}

	// First registration using helper
	registerUser(t, otpSvc, tokenSvc, ctx, payload)

	// Second registration with same email should fail
	_, err := otpSvc.RegisterInit(ctx, payload)
	if !errors.Is(err, ErrEmailAlreadyExists) {
		t.Errorf("expected %v for duplicate email, got %v", ErrEmailAlreadyExists, err)
	}

}

func TestRegisterVerify_Success(t *testing.T) {
	otpSvc, tokenSvc, repo := newTestService(t)
	ctx := context.Background()

	email := uniqueEmail()
	payload := RegisterPayload{
		FirstName: "Test",
		LastName:  "User",
		DOB:       "2000-01-01",
		Email:     email,
	}

	user, accessToken, refreshToken := registerUser(t, otpSvc, tokenSvc, ctx, payload)

	// User checks
	if user.Email != email {
		t.Errorf("email mismatch: got %s", user.Email)
	}

	// Token checks
	if accessToken == "" {
		t.Error("expected access token, got empty string")
	}
	if refreshToken == "" {
		t.Error("expected refresh token, got empty string")
	}

	// DB check — user must exist
	dbUser, err := repo.GetUserByEmail(ctx, email)
	if err != nil {
		t.Fatalf("user not found in DB: %v", err)
	}
	if dbUser.FirstName != "Test" {
		t.Errorf("first name mismatch: got %s", dbUser.FirstName)
	}
}

func TestRegisterVerify_WrongOTP(t *testing.T) {
	otpSvc, _, _ := newTestService(t)
	ctx := context.Background()

	payload := RegisterPayload{
		FirstName: "Test",
		LastName:  "User",
		DOB:       "2000-01-01",
		Email:     uniqueEmail(),
	}

	_, err := otpSvc.RegisterInit(ctx, payload)
	if err != nil {
		t.Fatalf("RegisterInit failed: %v", err)
	}

	_, err = otpSvc.RegisterVerify(ctx, payload.Email, "000000")
	if !errors.Is(err, ErrInvalidOTP) {
		t.Errorf("expected %v for wrong OTP, got %v", ErrInvalidOTP, err)
	}
}

func TestRegisterVerify_MaxAttempts(t *testing.T) {
	otpSvc, _, _ := newTestService(t)
	ctx := context.Background()

	payload := RegisterPayload{
		FirstName: "Test",
		LastName:  "User",
		DOB:       "2000-01-01",
		Email:     uniqueEmail(),
	}

	_, err := otpSvc.RegisterInit(ctx, payload)
	if err != nil {
		t.Fatalf("RegisterInit failed: %v", err)
	}

	// 4 wrong attempts — should return ErrInvalidOTP
	for i := range 4 {
		_, err = otpSvc.RegisterVerify(ctx, payload.Email, fmt.Sprintf("00000%d", i))
		if !errors.Is(err, ErrInvalidOTP) {
			t.Errorf("expected %v, got %v", ErrInvalidOTP, err)
		}
	}

	// 5th attempt — must return ErrMaxAttemptsReached
	_, err = otpSvc.RegisterVerify(ctx, payload.Email, "000004")
	if !errors.Is(err, ErrMaxAttemptsReached) {
		t.Errorf("expected %v, got %v", ErrMaxAttemptsReached, err)
	}
}

// Token Tests
func TestVerifyToken_ValidToken(t *testing.T) {
	otpSvc, tokenSvc, _ := newTestService(t)
	ctx := context.Background()

	email := uniqueEmail()
	payload := RegisterPayload{
		FirstName: "Test",
		LastName:  "User",
		DOB:       "2000-01-01",
		Email:     email,
	}
	user, accessToken, _ := registerUser(t, otpSvc, tokenSvc, ctx, payload)

	userID, err := tokenSvc.VerifyToken(accessToken)
	if err != nil {
		t.Fatalf("VerifyToken failed: %v", err)
	}

	if userID != user.ID {
		t.Errorf("user ID mismatch: got %s, want %s", userID, user.ID)
	}
}

func TestRefreshToken_Rotation(t *testing.T) {
	otpSvc, tokenSvc, _ := newTestService(t)
	ctx := context.Background()

	email := uniqueEmail()
	payload := RegisterPayload{
		FirstName: "Test",
		LastName:  "User",
		DOB:       "2000-01-01",
		Email:     email,
	}

	_, _, refreshToken := registerUser(t, otpSvc, tokenSvc, ctx, payload)

	// Use refresh token — should get new pair
	newAccess, newRefresh, err := tokenSvc.Refresh(ctx, refreshToken)
	if err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	if newAccess == "" || newRefresh == "" {
		t.Error("expected new token pair, got empty string")
	}

	// Old refresh token must be rejected now
	_, _, err = tokenSvc.Refresh(ctx, refreshToken)
	if !errors.Is(err, ErrTokenAlreadyUsed) {
		t.Errorf("expected %v reusing old refresh token, got %v", ErrTokenAlreadyUsed, err)
	}
}

func TestLogout_Success(t *testing.T) {
	otpSvc, tokenSvc, _ := newTestService(t)
	ctx := context.Background()

	email := uniqueEmail()
	payload := RegisterPayload{
		FirstName: "Test",
		LastName:  "User",
		DOB:       "2000-01-01",
		Email:     email,
	}

	_, _, refreshToken := registerUser(t, otpSvc, tokenSvc, ctx, payload)

	// Logout
	if err := tokenSvc.Logout(ctx, refreshToken); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}

	// Refresh after logout must fail
	_, _, err := tokenSvc.Refresh(ctx, refreshToken)
	if !errors.Is(err, ErrTokenAlreadyUsed) {
		t.Errorf("expected %v refreshing after logout, got %v", ErrTokenAlreadyUsed, err)
	}
}

func TestLogout_AlreadyLoggedOut(t *testing.T) {
	otpSvc, tokenSvc, _ := newTestService(t)
	ctx := context.Background()

	email := uniqueEmail()
	payload := RegisterPayload{
		FirstName: "Test",
		LastName:  "User",
		DOB:       "2000-01-01",
		Email:     email,
	}

	_, _, refreshToken := registerUser(t, otpSvc, tokenSvc, ctx, payload)

	// First logout
	if err := tokenSvc.Logout(ctx, refreshToken); err != nil {
		t.Fatalf("first Logout failed: %v", err)
	}

	// Second logout — must fail
	if err := tokenSvc.Logout(ctx, refreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("expected %v on second logout, got %v", ErrInvalidToken, err)
	}
}
