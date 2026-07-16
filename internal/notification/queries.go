package notification

const (
	createNotificationQuery = `
		INSERT INTO notifications (
			user_id,
			type,
			title,
			message,
			data,
			source_id
		)
		VALUES ($1, $2, $3, $4, $5::jsonb, NULLIF($6, ''))
		ON CONFLICT (user_id, type, source_id)
		DO NOTHING
		RETURNING
			id,
			user_id,
			type,
			title,
			message,
			data,
			source_id,
			is_read,
			created_at,
			read_at`

	getNotificationByIDQuery = `
		SELECT
			id,
			user_id,
			type,
			title,
			message,
			data,
			source_id,
			is_read,
			created_at,
			read_at
		FROM notifications
		WHERE id = $1 AND user_id = $2`

	listNotificationsQuery = `
		SELECT
			id,
			user_id,
			type,
			title,
			message,
			data,
			source_id,
			is_read,
			created_at,
			read_at
		FROM notifications
		WHERE user_id = $1
		  AND ($2 = false OR is_read = false)
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4`

	countUnreadNotificationsQuery = `
		SELECT COUNT(*)
		FROM notifications
		WHERE user_id = $1
		  AND is_read = false`

	markNotificationReadQuery = `
		UPDATE notifications
		SET
			is_read = true,
			read_at = COALESCE(read_at, NOW())
		WHERE id = $1
		  AND user_id = $2
		RETURNING
			id,
			user_id,
			type,
			title,
			message,
			data,
			source_id,
			is_read,
			created_at,
			read_at`

	markAllNotificationsReadQuery = `
		UPDATE notifications
		SET
			is_read = true,
			read_at = COALESCE(read_at, NOW())
		WHERE user_id = $1
		  AND is_read = false`

	deleteOldNotificationsQuery = `
		DELETE FROM notifications
		WHERE created_at < NOW() - ($1 * INTERVAL '1 day')`
)
