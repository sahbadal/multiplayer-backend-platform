package social

const (
	getFriendIDs = `
		SELECT friend_id FROM friends
		WHERE user_id = $1 AND status = 'accepted'`

	insertFriendRequest = `
		INSERT INTO friends (user_id, friend_id, status)
		VALUES ($1, $2, 'pending')
		ON CONFLICT DO NOTHING`

	acceptFriendRequest = `
		UPDATE friends SET status = 'accepted'
		WHERE ((user_id = $1 AND friend_id = $2) OR (user_id = $2 AND friend_id = $1))
		AND status = 'pending'`

	replicateFriendAccept = `
		INSERT INTO friends (user_id, friend_id, status) 
		VALUES ($1, $2, 'accepted') 
		ON CONFLICT (user_id, friend_id) 
		DO UPDATE SET status = 'accepted'`

	declineFriendRequest = `
		DELETE FROM friends
		WHERE ((user_id = $1 AND friend_id = $2) OR (user_id = $2 AND friend_id = $1))
		AND status = 'pending'`

	createParty = `
		INSERT INTO parties (leader_id, max_size, status)
		VALUES ($1, $2, 'idle')
		RETURNING id`

	addPartyMember = `
		INSERT INTO party_members (party_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`

	removePartyMember = `
		DELETE FROM party_members WHERE party_id = $1 AND user_id = $2`

	getPartyMembers = `
		SELECT user_id FROM party_members WHERE party_id = $1`

	disbandParty = `
		DELETE FROM parties WHERE id = $1`

	getUserCurrentParty = `
		SELECT party_id FROM party_members 
		WHERE user_id = $1
		LIMIT 1`

	getPartyLeader = `
		SELECT leader_id FROM parties 
		WHERE id = $1`

	updatePartyLeader = `
		UPDATE parties SET leader_id = $1 
		WHERE id = $2`

	updatePartyState = `
		UPDATE parties SET status = $1, updated_at = NOW()
		WHERE id = $2`

	insertPartyInvite = `
        INSERT INTO party_invites (party_id, invited_by, invited_user_id)
        VALUES ($1, $2, $3)
        ON CONFLICT (party_id, invited_user_id) DO NOTHING`

	checkPartyInvite = `
        SELECT EXISTS(
            SELECT 1 FROM party_invites
            WHERE party_id = $1 AND invited_user_id = $2 AND status = 'pending'
        )`

	consumePartyInvite = `
        UPDATE party_invites
        SET status = 'accepted'
        WHERE party_id = $1 AND invited_user_id = $2`

	checkAreFriends = `
        SELECT EXISTS(
            SELECT 1 FROM friends
            WHERE user_id = $1 AND friend_id = $2 AND status = 'accepted'
        )`
)
