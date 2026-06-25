package profile

const (
	// -- name: GetPlayerProfile :one
	getPlayerProfileQuery = `
		SELECT 
            pp.user_id, pp.username, pp.avatar_data, pp.level, pp.xp,
            pp.coins, pp.gems, pp.reputation, pp.last_login_at,
            pp.created_at, pp.updated_at,
            u.first_name, u.last_name
        FROM player_profiles pp
        JOIN users u ON u.id = pp.user_id
        WHERE pp.user_id = $1`

	// -- name: CreatePlayerProfile :exec
	createPlayerProfileQuery = `
		INSERT INTO player_profiles (user_id, username)
		VALUES ($1, $2)`

	// -- name: UpdateLastLogin :exec
	updateLastLoginQuery = `
		UPDATE player_profiles
        SET last_login_at = NOW()
        WHERE user_id = $1
        RETURNING last_login_at`

	// -- name: GetPlayerStats :one
	getPlayerStatsQuery = `
		SELECT user_id, quests_done, distance_km, parties_joined, 
		       places_visited, playtime_mins, last_location, updated_at
		FROM player_stats
		WHERE user_id = $1`

	// -- name: CreatePlayerStats :exec
	createPlayerStatsQuery = `
		INSERT INTO player_stats (user_id)
		VALUES ($1)`

	// -- name: GetInventory :many
	getInventoryQuery = `
		SELECT id, user_id, item_id, item_type, metadata, quantity, is_equipped, acquired_at
		FROM inventory_items
		WHERE user_id = $1
		ORDER BY acquired_at DESC
		LIMIT $2 OFFSET $3`

	// -- name: GetFriendsWithUsername :many
	getFriendsQuery = `
        SELECT f.friend_id, pp.username, f.status
        FROM friends f
        JOIN player_profiles pp ON pp.user_id = f.friend_id
        WHERE f.user_id = $1
        AND f.status IN ('accepted', 'pending')

        UNION

        SELECT f.user_id AS friend_id, pp.username, f.status
        FROM friends f
        JOIN player_profiles pp ON pp.user_id = f.user_id
        WHERE f.friend_id = $1
        AND f.status = 'accepted'

        ORDER BY status, username
        LIMIT $2 OFFSET $3`
)
