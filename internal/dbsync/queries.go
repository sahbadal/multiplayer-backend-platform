package dbsync

const (
	insertMatchResultQuery = `
		INSERT INTO match_results (
			match_id,
			mode,
			region,
			ended_at,
			player_count
		)
		VALUES ($1, $2, $3, to_timestamp($4), $5)
		ON CONFLICT (match_id) DO NOTHING`

	insertProcessedMatchQuery = `
		INSERT INTO processed_matches (match_id)
		VALUES ($1)
		ON CONFLICT (match_id) DO NOTHING`

	isMatchProcessedQuery = `
		SELECT EXISTS(
			SELECT 1 FROM processed_matches WHERE match_id = $1
		)`

	updatePlayerProfileQuery = `
		UPDATE player_profiles
		SET xp = xp + $2,
		    coins = coins + $3
		WHERE user_id = $1`

	updatePlayerStatsQuery = `
		UPDATE player_stats
		SET quests_done = quests_done + $2,
		    distance_km = distance_km + $3,
		    playtime_mins = playtime_mins + $4,
		    last_location = CASE 
				WHEN $5 != '' THEN $5::jsonb 
				ELSE last_location 
			END
		WHERE user_id = $1`

	updateCasualMMRQuery = `
		UPDATE player_stats
		SET casual_mmr = casual_mmr + $2
		WHERE user_id = $1`

	updateRankedMMRQuery = `
		UPDATE player_stats
		SET ranked_mmr = ranked_mmr + $2
		WHERE user_id = $1`

	upsertInventoryItemQuery = `
		INSERT INTO inventory_items (
			user_id,
			item_id,
			item_type,
			metadata,
			quantity
		)
		VALUES ($1, $2, $3, $4::jsonb, $5)
		ON CONFLICT (user_id, item_id)
		DO UPDATE SET quantity = inventory_items.quantity + EXCLUDED.quantity`
)
