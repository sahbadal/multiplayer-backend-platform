package identity

const (
	// -- name: CreateUser :one
	createUserQuery = `
		INSERT INTO users (email, first_name, last_name, dob) 
		VALUES ($1, $2, $3, $4) 
		RETURNING id, created_at`

	// -- name: GetUserByEmail :one
	getUserByEmailQuery = `
		SELECT id, email, first_name, last_name, dob, created_at, deleted_at 
		FROM users WHERE email = $1`

	// -- name: GetUserByID :one
	getUserByIDQuery = `
		SELECT id, email, first_name, last_name, dob, created_at, deleted_at
		FROM users WHERE id = $1`

	// -- name: CreateCredential :one
	createCredentialQuery = `
		INSERT INTO credentials (user_id, credential_id, public_key, sign_count, device_name, backup_eligible, backup_state)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at`

	// -- name: GetCredentialByRawID :one
	getCredentialByRawIDQuery = `
		SELECT id, user_id, credential_id, public_key, sign_count, device_name, backup_eligible, backup_state, created_at 
		FROM credentials 
		WHERE credential_id = $1`

	// -- name: UpdateSignCount :exec
	updateSignCountQuery = `
		UPDATE credentials SET sign_count = $1 WHERE credential_id = $2`

	// -- name: GetCredentialsByUserID :many
	getCredentialsByUserIDQuery = `
		SELECT id, user_id, credential_id, public_key, sign_count, device_name, backup_eligible, backup_state, created_at 
		FROM credentials 
		WHERE user_id = $1`

	// refresh token queries
	// -- name: InsertRefreshToken :one
	insertRefreshTokenQuery = `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)`

	// -- name: GetRefreshTokenByHash :one
	getRefreshTokenQuery = `
		SELECT id, user_id, token_hash, expires_at, revoked, created_at
		FROM refresh_tokens
		WHERE token_hash = $1
		  AND revoked = false
		  AND expires_at > NOW()`

	// -- name: RevokeRefreshToken :exec
	revokeRefreshTokenQuery = `
		UPDATE refresh_tokens SET revoked = true
		WHERE token_hash = $1 AND revoked = false`

	// -- name: RevokeAllUserTokens :exec
	revokeAllUserTokensQuery = `
		UPDATE refresh_tokens SET revoked = true
		WHERE user_id = $1 AND revoked = false`

	// -- name: CleanupExpiredTokens :exec
	cleanupExpiredTokensQuery = `
        DELETE FROM refresh_tokens 
        WHERE revoked = true OR expires_at < NOW()`

	// account deletion queries
	// -- name: RequestAccountDeletion :exec
	requestAccountDeletionQuery = `
		UPDATE users SET deleted_at = NOW() WHERE id = $1 AND deleted_at IS NULL`

	// -- name: CancelAccountDeletion :exec
	cancelAccountDeletionQuery = `
		UPDATE users SET deleted_at = NULL WHERE id = $1`

	// -- name: HardDeleteExpiredUsers :exec
	hardDeleteExpiredUsersQuery = `
		DELETE FROM users WHERE deleted_at IS NOT NULL AND deleted_at < NOW() - INTERVAL '30 days'`
)
