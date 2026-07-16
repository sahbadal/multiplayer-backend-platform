package notification

import (
	"context"
	"fmt"
	"log/slog"
)

type Service interface {
	Create(ctx context.Context, req CreateRequest) (*Notification, bool, error)
	GetByID(ctx context.Context, userID, notificationID string) (*Notification, error)
	List(ctx context.Context, req ListRequest) ([]Notification, error)
	CountUnread(ctx context.Context, userID string) (int64, error)
	MarkRead(ctx context.Context, userID, notificationID string) (*Notification, error)
	MarkAllRead(ctx context.Context, userID string) (int64, error)
	DeleteOlderThan(ctx context.Context, days int) (int64, error)
}

type notificationService struct {
	repo     Repository
	delivery Delivery
}

func NewService(repo Repository, delivery Delivery) Service {
	return &notificationService{
		repo:     repo,
		delivery: delivery,
	}
}

var _ Service = (*notificationService)(nil)

func (s *notificationService) Create(
	ctx context.Context,
	req CreateRequest,
) (*Notification, bool, error) {
	if err := ValidateCreateRequest(req); err != nil {
		return nil, false, err
	}

	createdNotification, created, err := s.repo.Create(ctx, req)
	if err != nil {
		return nil, false, fmt.Errorf("create notification: %w", err)
	}

	if !created {
		return nil, false, nil
	}

	if s.delivery != nil {
		if err := s.delivery.Deliver(ctx, createdNotification); err != nil {
			slog.WarnContext(ctx, "real-time notification delivery failed",
				"notificationID", createdNotification.ID,
				"userID", createdNotification.UserID,
				"type", createdNotification.Type,
				"err", err,
			)
		}
	}

	return createdNotification, created, nil
}

func (s *notificationService) GetByID(
	ctx context.Context,
	userID string,
	notificationID string,
) (*Notification, error) {
	if userID == "" || notificationID == "" {
		return nil, ErrInvalidNotification
	}

	return s.repo.GetByID(ctx, userID, notificationID)
}

func (s *notificationService) List(
	ctx context.Context,
	req ListRequest,
) ([]Notification, error) {
	if req.UserID == "" {
		return nil, ErrInvalidNotification
	}

	return s.repo.List(ctx, req)
}

func (s *notificationService) CountUnread(
	ctx context.Context,
	userID string,
) (int64, error) {
	if userID == "" {
		return 0, ErrInvalidNotification
	}

	return s.repo.CountUnread(ctx, userID)
}

func (s *notificationService) MarkRead(
	ctx context.Context,
	userID string,
	notificationID string,
) (*Notification, error) {
	if userID == "" || notificationID == "" {
		return nil, ErrInvalidNotification
	}

	return s.repo.MarkRead(ctx, userID, notificationID)
}

func (s *notificationService) MarkAllRead(
	ctx context.Context,
	userID string,
) (int64, error) {
	if userID == "" {
		return 0, ErrInvalidNotification
	}

	return s.repo.MarkAllRead(ctx, userID)
}

func (s *notificationService) DeleteOlderThan(
	ctx context.Context,
	days int,
) (int64, error) {
	if days <= 0 {
		return 0, fmt.Errorf("retention days must be greater than zero")
	}

	return s.repo.DeleteOlderThan(ctx, days)
}
