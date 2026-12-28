package social

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WSRepository — dependency inversion: services depend on this, not on pgxpool directly
type WSRepository interface {
	GetFriendIDs(ctx context.Context, userID string) ([]string, error)
	InsertFriendRequest(ctx context.Context, fromUserID, toUserID string) error
	AcceptFriendRequest(ctx context.Context, fromUserID, toUserID string) error
	DeclineFriendRequest(ctx context.Context, fromUserID, toUserID string) error
	CreateParty(ctx context.Context, leaderID string, maxSize int) (string, error)
	AddPartyMember(ctx context.Context, partyID, userID string) error
	RemovePartyMember(ctx context.Context, partyID, userID string) error
	GetPartyMembers(ctx context.Context, partyID string) ([]string, error)
	DisbandParty(ctx context.Context, partyID string) error
	GetUserCurrentParty(ctx context.Context, userID string) (string, error)
	GetPartyLeader(ctx context.Context, partyID string) (string, error)
	UpdatePartyLeader(ctx context.Context, partyID, newLeaderID string) error
	UpdatePartyState(ctx context.Context, partyID, state string) error
	AreFriends(ctx context.Context, userID1, userID2 string) (bool, error)
	InsertPartyInvite(ctx context.Context, partyID, invitedBy, invitedUserID string) error
	HasPendingInvite(ctx context.Context, partyID, userID string) (bool, error)
	ConsumePartyInvite(ctx context.Context, partyID, userID string) error
	GetAverageMMR(ctx context.Context, userIDs []string, mode string) (float64, error)
}

// postgresWSRepository — concrete implementation
type postgresWSRepository struct {
	db *pgxpool.Pool
}

func NewWSRepository(db *pgxpool.Pool) WSRepository {
	return &postgresWSRepository{db: db}
}

// Ensure postgresWSRepository implements WSRepository at compile time.
var _ WSRepository = (*postgresWSRepository)(nil)

// GetFriendIDs returns all accepted friend IDs for a user — checks both directions of the friendship row.
func (r *postgresWSRepository) GetFriendIDs(ctx context.Context, userID string) ([]string, error) {
	rows, err := r.db.Query(ctx, getFriendIDs, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// InsertFriendRequest creates a pending friend request. Silently ignores duplicates via ON CONFLICT.
func (r *postgresWSRepository) InsertFriendRequest(ctx context.Context, fromUserID, toUserID string) error {
	_, err := r.db.Exec(ctx, insertFriendRequest, fromUserID, toUserID)
	return err
}

// AcceptFriendRequest updates the pending request to accepted.
func (r *postgresWSRepository) AcceptFriendRequest(ctx context.Context, fromUserID, toUserID string) error {
	_, err := r.db.Exec(ctx, acceptFriendRequest, fromUserID, toUserID)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, replicateFriendAccept, toUserID, fromUserID)
	return err
}

// DeclineFriendRequest deletes the pending request row entirely.
func (r *postgresWSRepository) DeclineFriendRequest(ctx context.Context, fromUserID, toUserID string) error {
	_, err := r.db.Exec(ctx, declineFriendRequest, fromUserID, toUserID)
	return err
}

// CreateParty inserts a new party row and returns the generated party ID.
func (r *postgresWSRepository) CreateParty(ctx context.Context, leaderID string, maxSize int) (string, error) {
	var partyID string
	err := r.db.QueryRow(ctx, createParty, leaderID, maxSize).Scan(&partyID)
	return partyID, err
}

// AddPartyMember adds a user to a party. Silently ignores if already a member.
func (r *postgresWSRepository) AddPartyMember(ctx context.Context, partyID, userID string) error {
	_, err := r.db.Exec(ctx, addPartyMember, partyID, userID)
	return err
}

// RemovePartyMember removes a user from a party.
func (r *postgresWSRepository) RemovePartyMember(ctx context.Context, partyID, userID string) error {
	_, err := r.db.Exec(ctx, removePartyMember, partyID, userID)
	return err
}

// GetUserCurrentParty returns the party ID the user is currently in. Returns empty string if not in any party.
func (r *postgresWSRepository) GetPartyMembers(ctx context.Context, partyID string) ([]string, error) {
	rows, err := r.db.Query(ctx, getPartyMembers, partyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []string
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		members = append(members, uid)
	}
	return members, nil
}

func (r *postgresWSRepository) GetUserCurrentParty(ctx context.Context, userID string) (string, error) {
	var partyID string
	err := r.db.QueryRow(ctx, getUserCurrentParty, userID).Scan(&partyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}

	if err != nil {
		return "", nil
	}
	return partyID, nil
}

// GetPartyLeader returns the leader ID of a party.
func (r *postgresWSRepository) GetPartyLeader(ctx context.Context, partyID string) (string, error) {
	var leaderID string
	err := r.db.QueryRow(ctx, getPartyLeader, partyID).Scan(&leaderID)
	return leaderID, err
}

// UpdatePartyLeader transfers party leadership to a new user.
func (r *postgresWSRepository) UpdatePartyLeader(ctx context.Context, partyID, newLeaderID string) error {
	_, err := r.db.Exec(ctx, updatePartyLeader, newLeaderID, partyID)
	return err
}

// DisbandParty deletes the party row — cascades to party_members via FK constraint.
func (r *postgresWSRepository) DisbandParty(ctx context.Context, partyID string) error {
	_, err := r.db.Exec(ctx, disbandParty, partyID)
	return err
}

// UpdatePartyState changes the lobby state ("idle", "searching", "playing")
func (r *postgresWSRepository) UpdatePartyState(ctx context.Context, partyID, state string) error {
	_, err := r.db.Exec(ctx, updatePartyState, state, partyID) //
	return err
}

// AreFriends checks whether two users have an accepted friendship.
func (r *postgresWSRepository) AreFriends(ctx context.Context, userID1, userID2 string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, checkAreFriends, userID1, userID2).Scan(&exists)
	return exists, err
}

// InsertPartyInvite records that a user was invited to a party.
func (r *postgresWSRepository) InsertPartyInvite(ctx context.Context, partyID, invitedBy, invitedUserID string) error {
	_, err := r.db.Exec(ctx, insertPartyInvite, partyID, invitedBy, invitedUserID)
	return err
}

// HasPendingInvite checks whether a user has a pending invite to a party.
func (r *postgresWSRepository) HasPendingInvite(ctx context.Context, partyID, userID string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, checkPartyInvite, partyID, userID).Scan(&exists)
	return exists, err
}

// ConsumePartyInvite marks an invite as accepted so it cannot be reused.
func (r *postgresWSRepository) ConsumePartyInvite(ctx context.Context, partyID, userID string) error {
	_, err := r.db.Exec(ctx, consumePartyInvite, partyID, userID)
	return err
}
