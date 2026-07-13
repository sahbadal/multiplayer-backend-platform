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

	updateUsernameQuery = `
	    UPDATE player_profiles
	    SET username = $2
	    WHERE user_id = $1
	    RETURNING user_id, username, avatar_data, level, xp, coins, gems, reputation,
	           last_login_at, created_at, updated_at`

	updateAvatarDataQuery = `
	    UPDATE player_profiles
	    SET avatar_data = $2::jsonb
	    WHERE user_id = $1
	    RETURNING user_id, username, avatar_data, level, xp, coins, gems, reputation,
	           last_login_at, created_at, updated_at`

	// -- name: GetPlayerStats :one
	getPlayerStatsQuery = `
		SELECT user_id, quests_done, distance_km, parties_joined, 
		       places_visited, playtime_mins, last_location, updated_at,
			   casual_mmr, ranked_mmr
		FROM player_stats
		WHERE user_id = $1`

	getMatchmakingStatsQuery = `
	   SELECT user_id, casual_mmr, ranked_mmr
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
        SELECT 
           f.friend_id, 
           pp.username, 
           f.status
        FROM friends f
        JOIN player_profiles pp ON pp.user_id = f.friend_id
        WHERE f.user_id = $1
        AND f.status IN ('accepted', 'pending')
        ORDER BY f.status, pp.username
        LIMIT $2 OFFSET $3`

	getInventoryFilteredQuery = `
	    SELECT id, user_id, item_id, item_type, metadata, quantity, is_equipped, acquired_at
	    FROM inventory_items
	    WHERE user_id = $1
	    AND ($2 = '' OR item_type = $2)
	    AND ($3 = false OR is_equipped = true)
	    ORDER BY acquired_at DESC
	    LIMIT $4 OFFSET $5`

	getInventoryItemByIDQuery = `
	    SELECT id, user_id, item_id, item_type, metadata, quantity, is_equipped, acquired_at
	    FROM inventory_items
	    WHERE id = $1 AND user_id = $2`

	equipInventoryItemQuery = `
	    UPDATE inventory_items
	    SET is_equipped = true
	    WHERE id = $1 AND user_id = $2
	    RETURNING id, user_id, item_id, item_type, metadata, quantity, is_equipped, acquired_at`

	unequipInventoryItemQuery = `
	    UPDATE inventory_items
	    SET is_equipped = false
	    WHERE id = $1 AND user_id = $2
	    RETURNING id, user_id, item_id, item_type, metadata, quantity, is_equipped, acquired_at`

	decrementInventoryItemQuery = `
	    UPDATE inventory_items
	    SET quantity = quantity - $3
	    WHERE id = $1 AND user_id = $2 AND quantity >= $3
	    RETURNING quantity`

	deleteEmptyInventoryItemQuery = `
	    DELETE FROM inventory_items
	    WHERE id = $1 AND user_id = $2 AND quantity <= 0`

	lockPlayerProfileForRewardQuery = `
	    SELECT xp
	    FROM player_profiles
	    WHERE user_id = $1
	    FOR UPDATE`

	grantRewardProfileQuery = `
	    UPDATE player_profiles
	    SET xp = xp + $2,
		    level = $3,
	        coins = coins + $4,
	        gems = gems + $5,
	        reputation = reputation + $6
	    WHERE user_id = $1
	    RETURNING user_id, username, avatar_data, level, xp, coins, gems, reputation,
	              last_login_at, created_at, updated_at`

	insertRewardHistoryQuery = `
	    INSERT INTO reward_history (user_id, reason, source_id, xp, coins, gems, reputation, reward_data)
	    VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb)
	    RETURNING id, user_id, reason, source_id, xp, coins, gems, reputation, reward_data, created_at`

	grantInventoryItemQuery = `
	    INSERT INTO inventory_items (user_id, item_id, item_type, metadata, quantity)
	    VALUES ($1, $2, $3, $4::jsonb, $5)
	    ON CONFLICT (user_id, item_id)
	    DO UPDATE SET
		    quantity = inventory_items.quantity + EXCLUDED.quantity,
		    metadata = EXCLUDED.metadata
	    RETURNING id, user_id, item_id, item_type, metadata, quantity, is_equipped, acquired_at`
)
