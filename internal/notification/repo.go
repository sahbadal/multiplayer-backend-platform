package notification

import (
	"context"
	"errors"
	"fmt"

	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	Create(ctx context.Context, req CreateRequest) (*Notification, bool, error)
	GetByID(ctx context.Context, userID, notificationID string) (*Notification, error)
	List(ctx context.Context, req ListRequest) ([]Notification, error)
	CountUnread(ctx context.Context, userID string) (int64, error)
	MarkRead(ctx context.Context, userID, notificationID string) (*Notification, error)
	MarkAllRead(ctx context.Context, userID string) (int64, error)
	DeleteOlderThan(ctx context.Context, days int) (int64, error)
}

type postgresRepository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) Repository {
	return &postgresRepository{db: db}
}

var _ Repository = (*postgresRepository)(nil)

func (r *postgresRepository) Create(
	ctx context.Context,
	req CreateRequest,
) (*Notification, bool, error) {
	data := req.Data
	if data == "" {
		data = "{}"
	}

	var created Notification

	err := pgxscan.Get(
		ctx,
		r.db,
		&created,
		createNotificationQuery,
		req.UserID,
		req.Type,
		req.Title,
		req.Message,
		data,
		req.SourceID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		// ON CONFLICT DO NOTHING ke wajah se row return nahi hui.
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("create notification: %w", err)
	}

	return &created, true, nil
}

func (r *postgresRepository) GetByID(
	ctx context.Context,
	userID string,
	notificationID string,
) (*Notification, error) {
	var result Notification

	err := pgxscan.Get(
		ctx,
		r.db,
		&result,
		getNotificationByIDQuery,
		notificationID,
		userID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotificationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get notification: %w", err)
	}

	return &result, nil
}

func (r *postgresRepository) List(
	ctx context.Context,
	req ListRequest,
) ([]Notification, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	offset := req.Offset
	if offset < 0 {
		offset = 0
	}

	var results []Notification

	if err := pgxscan.Select(
		ctx,
		r.db,
		&results,
		listNotificationsQuery,
		req.UserID,
		req.UnreadOnly,
		limit,
		offset,
	); err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}

	if results == nil {
		results = []Notification{}
	}

	return results, nil
}

func (r *postgresRepository) CountUnread(
	ctx context.Context,
	userID string,
) (int64, error) {
	var count int64

	if err := r.db.QueryRow(
		ctx,
		countUnreadNotificationsQuery,
		userID,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf("count unread notifications: %w", err)
	}

	return count, nil
}

func (r *postgresRepository) MarkRead(
	ctx context.Context,
	userID string,
	notificationID string,
) (*Notification, error) {
	var result Notification

	err := pgxscan.Get(
		ctx,
		r.db,
		&result,
		markNotificationReadQuery,
		notificationID,
		userID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotificationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("mark notification read: %w", err)
	}

	return &result, nil
}

func (r *postgresRepository) MarkAllRead(
	ctx context.Context,
	userID string,
) (int64, error) {
	tag, err := r.db.Exec(
		ctx,
		markAllNotificationsReadQuery,
		userID,
	)
	if err != nil {
		return 0, fmt.Errorf("mark all notifications read: %w", err)
	}

	return tag.RowsAffected(), nil
}

func (r *postgresRepository) DeleteOlderThan(
	ctx context.Context,
	days int,
) (int64, error) {
	if days <= 0 {
		return 0, fmt.Errorf("retention days must be greater than zero")
	}

	tag, err := r.db.Exec(
		ctx,
		deleteOldNotificationsQuery,
		days,
	)
	if err != nil {
		return 0, fmt.Errorf("delete old notifications: %w", err)
	}

	return tag.RowsAffected(), nil
}
