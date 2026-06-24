package identity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("record not found")

// Interface
type UserRepository interface {
	CreateUser(ctx context.Context, u *User) error
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	GetUserByID(ctx context.Context, id string) (*User, error)
	CreateCredential(ctx context.Context, c *Credential) error
	GetCredentialByRawID(ctx context.Context, rawID []byte) (*Credential, error)
	UpdateSignCount(ctx context.Context, credentialID []byte, newCount int64) error
	GetCredentialsByUserID(ctx context.Context, userID string) ([]Credential, error)
	InsertRefreshToken(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error
	GetRefreshToken(ctx context.Context, tokenHash string) (*RefreshToken, error)
	RevokeRefreshToken(ctx context.Context, tokenHash string) error
	RevokeAllUserTokens(ctx context.Context, userID string) error
	CleanupExpiredTokens(ctx context.Context) error
	RequestAccountDeletion(ctx context.Context, userID string) error
	CancelAccountDeletion(ctx context.Context, userID string) error
	HardDeleteExpiredUsers(ctx context.Context) (int64, error)

	// ExecTx runs multiple operations in a single atomic transaction.
	// If fn returns an error, the transaction is rolled back automatically.
	ExecTx(ctx context.Context, fn func(tx UserRepository) error) error
}

type postgresUserRepository struct {
	db *pgxpool.Pool
	tx pgx.Tx
}

func NewUserRepository(db *pgxpool.Pool) UserRepository {
	return &postgresUserRepository{db: db}
}

// ExecTx begins a transaction and passes a tx-wrapped repo to fn.
// Rolls back on error, commits on success.
func (r *postgresUserRepository) ExecTx(ctx context.Context, fn func(tx UserRepository) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	txRepo := &postgresUserRepository{db: r.db, tx: tx}

	if err := fn(txRepo); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}

	return tx.Commit(ctx)
}

// exec runs a write query using tx if inside a transaction, otherwise uses the pool.
func (r *postgresUserRepository) exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if r.tx != nil {
		return r.tx.Exec(ctx, sql, args...)
	}
	return r.db.Exec(ctx, sql, args...)
}

// querier returns tx if inside a transaction, otherwise the pool.
// Used by pgxscan methods (Get, Select) which need a Querier.
func (r *postgresUserRepository) querier() pgxscan.Querier {
	if r.tx != nil {
		return r.tx
	}
	return r.db
}

// Ensure postgresUserRepository implements UserRepository
var _ UserRepository = (*postgresUserRepository)(nil)

// CreateUser inserts a new user
func (r *postgresUserRepository) CreateUser(ctx context.Context, u *User) error {
	// Using pgxscan.Get to handle the RETURNING clause and map to struct automatically
	err := pgxscan.Get(ctx, r.querier(), u, createUserQuery, u.Email, u.FirstName, u.LastName, u.DOB)
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

// GetUserByEmail finds a user by email
func (r *postgresUserRepository) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	u := &User{}
	err := pgxscan.Get(ctx, r.querier(), u, getUserByEmailQuery, email)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	return u, nil
}

// GetUserByID finds a user by their UUID
func (r *postgresUserRepository) GetUserByID(ctx context.Context, id string) (*User, error) {
	u := &User{}
	err := pgxscan.Get(ctx, r.querier(), u, getUserByIDQuery, id)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get user by id: %w", err)
	}
	return u, nil
}

// CreateCredential saves a WebAuthn passkey
func (r *postgresUserRepository) CreateCredential(ctx context.Context, c *Credential) error {
	err := pgxscan.Get(ctx, r.querier(), c, createCredentialQuery, c.UserID, c.CredentialID, c.PublicKey, c.SignCount, c.DeviceName, c.BackupEligible, c.BackupState)

	if err != nil {
		return fmt.Errorf("save credential: %w", err)
	}
	return nil
}

// GetCredentialByRawID finds a passkey by its binary ID (for authentication)
func (r *postgresUserRepository) GetCredentialByRawID(ctx context.Context, rawID []byte) (*Credential, error) {
	c := &Credential{}
	err := pgxscan.Get(ctx, r.querier(), c, getCredentialByRawIDQuery, rawID)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get credential: %w", err)
	}
	return c, nil
}

// UpdateSignCount increments the counter to prevent replay attacks
func (r *postgresUserRepository) UpdateSignCount(ctx context.Context, credentialID []byte, newCount int64) error {
	_, err := r.exec(ctx, updateSignCountQuery, newCount, credentialID)
	if err != nil {
		return fmt.Errorf("update sign count: %w", err)
	}
	return nil
}

// GetCredentialsByUserID fetches all credentials for a user
func (r *postgresUserRepository) GetCredentialsByUserID(ctx context.Context, userID string) ([]Credential, error) {
	var creds []Credential
	// pgxscan.Select handles the rows.Next() loop, Scan, and Close automatically
	err := pgxscan.Select(ctx, r.querier(), &creds, getCredentialsByUserIDQuery, userID)
	if err != nil {
		return nil, fmt.Errorf("get credentials by user id: %w", err)
	}
	return creds, nil
}

// Refresh token methods
// InsertRefreshToken adds a new refresh token for a user
func (r *postgresUserRepository) InsertRefreshToken(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	_, err := r.exec(ctx, insertRefreshTokenQuery, userID, tokenHash, expiresAt)
	if err != nil {
		return fmt.Errorf("insert refresh token: %w", err)
	}
	return nil
}

// RevokeRefreshToken marks a token as revoked
func (r *postgresUserRepository) GetRefreshToken(ctx context.Context, tokenHash string) (*RefreshToken, error) {
	rt := &RefreshToken{}
	err := pgxscan.Get(ctx, r.querier(), rt, getRefreshTokenQuery, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get refresh token: %w", err)
	}
	return rt, nil
}

// RevokeRefreshToken marks a token as revoked
func (r *postgresUserRepository) RevokeRefreshToken(ctx context.Context, tokenHash string) error {

	result, err := r.exec(ctx, revokeRefreshTokenQuery, tokenHash)
	if err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RevokeAllUserTokens marks all of a user's tokens as revoked (used if a stolen token is detected)
func (r *postgresUserRepository) RevokeAllUserTokens(ctx context.Context, userID string) error {

	result, err := r.exec(ctx, revokeAllUserTokensQuery, userID)
	if err != nil {
		return fmt.Errorf("revoke all tokens: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CleanupExpiredTokens deletes tokens that have passed their expiration date (can be run as a periodic job)
func (r *postgresUserRepository) CleanupExpiredTokens(ctx context.Context) error {
	result, err := r.exec(ctx, cleanupExpiredTokensQuery)
	if err != nil {
		return fmt.Errorf("cleanup tokens: %w", err)
	}
	slog.Info("cleaned up tokens", "deleted", result.RowsAffected())
	return nil
}

// RequestAccountDeletion marks the account for deletion (soft delete)
func (r *postgresUserRepository) RequestAccountDeletion(ctx context.Context, userID string) error {
	result, err := r.exec(ctx, requestAccountDeletionQuery, userID)
	if err != nil {
		return fmt.Errorf("request account deletion: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CancelAccountDeletion reverses a pending deletion if user logs back in within grace period
func (r *postgresUserRepository) CancelAccountDeletion(ctx context.Context, userID string) error {
	result, err := r.exec(ctx, cancelAccountDeletionQuery, userID)
	if err != nil {
		return fmt.Errorf("cancel account deletion: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// HardDeleteExpiredUsers permanently removes users past their grace period (run as a cron job)
func (r *postgresUserRepository) HardDeleteExpiredUsers(ctx context.Context) (int64, error) {
	result, err := r.exec(ctx, hardDeleteExpiredUsersQuery)
	if err != nil {
		return 0, fmt.Errorf("hard delete expired users: %w", err)
	}
	return result.RowsAffected(), nil
}
