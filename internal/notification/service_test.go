package notification

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

var errTestDelivery = errors.New("delivery failed")

type fakeRepository struct {
	createNotification *Notification
	createCreated      bool
	createErr          error
	createCalls        int
	lastCreateRequest  CreateRequest

	getNotification *Notification
	getErr          error
	getCalls        int

	listNotifications []Notification
	listErr           error
	listCalls         int
	lastListRequest   ListRequest

	unreadCount      int64
	unreadCountErr   error
	unreadCountCalls int

	markReadNotification *Notification
	markReadErr          error
	markReadCalls        int
	lastMarkReadUserID   string
	lastMarkReadID       string

	markAllReadCount int64
	markAllReadErr   error
	markAllReadCalls int

	deleteCount int64
	deleteErr   error
	deleteCalls int
}

func (f *fakeRepository) Create(
	ctx context.Context,
	req CreateRequest,
) (*Notification, bool, error) {
	f.createCalls++
	f.lastCreateRequest = req

	return f.createNotification, f.createCreated, f.createErr
}

func (f *fakeRepository) GetByID(
	ctx context.Context,
	userID string,
	notificationID string,
) (*Notification, error) {
	f.getCalls++
	return f.getNotification, f.getErr
}

func (f *fakeRepository) List(
	ctx context.Context,
	req ListRequest,
) ([]Notification, error) {
	f.listCalls++
	f.lastListRequest = req

	return f.listNotifications, f.listErr
}

func (f *fakeRepository) CountUnread(
	ctx context.Context,
	userID string,
) (int64, error) {
	f.unreadCountCalls++
	return f.unreadCount, f.unreadCountErr
}

func (f *fakeRepository) MarkRead(
	ctx context.Context,
	userID string,
	notificationID string,
) (*Notification, error) {
	f.markReadCalls++
	f.lastMarkReadUserID = userID
	f.lastMarkReadID = notificationID

	return f.markReadNotification, f.markReadErr
}

func (f *fakeRepository) MarkAllRead(
	ctx context.Context,
	userID string,
) (int64, error) {
	f.markAllReadCalls++
	return f.markAllReadCount, f.markAllReadErr
}

func (f *fakeRepository) DeleteOlderThan(
	ctx context.Context,
	days int,
) (int64, error) {
	f.deleteCalls++
	return f.deleteCount, f.deleteErr
}

type fakeDelivery struct {
	err              error
	calls            int
	lastNotification *Notification
}

func (f *fakeDelivery) Deliver(
	ctx context.Context,
	item *Notification,
) error {
	f.calls++
	f.lastNotification = item
	return f.err
}

func testNotification() *Notification {
	sourceID := "party-1"

	return &Notification{
		ID:        "notification-1",
		UserID:    "user-1",
		Type:      TypePartyInvite,
		Title:     "Party Invite",
		Message:   "You received a party invite",
		Data:      json.RawMessage(`{"partyId":"party-1"}`),
		SourceID:  &sourceID,
		IsRead:    false,
		CreatedAt: time.Now(),
	}
}

func validCreateRequest() CreateRequest {
	return CreateRequest{
		UserID:   "user-1",
		Type:     TypePartyInvite,
		Title:    "Party Invite",
		Message:  "You received a party invite",
		Data:     `{"partyId":"party-1"}`,
		SourceID: "party-1",
	}
}

func TestServiceCreate_PersistsAndDeliversNotification(t *testing.T) {
	ctx := context.Background()
	item := testNotification()

	repo := &fakeRepository{
		createNotification: item,
		createCreated:      true,
	}

	delivery := &fakeDelivery{}
	service := NewService(repo, delivery)

	got, created, err := service.Create(ctx, validCreateRequest())
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	if !created {
		t.Fatal("expected notification to be created")
	}

	if got == nil {
		t.Fatal("expected created notification, got nil")
	}

	if got.ID != item.ID {
		t.Fatalf("notification ID = %q; expected %q", got.ID, item.ID)
	}

	if repo.createCalls != 1 {
		t.Fatalf("repository Create calls = %d; expected 1", repo.createCalls)
	}

	if delivery.calls != 1 {
		t.Fatalf("delivery calls = %d; expected 1", delivery.calls)
	}

	if delivery.lastNotification == nil {
		t.Fatal("expected notification to be passed to delivery")
	}

	if delivery.lastNotification.ID != item.ID {
		t.Fatalf(
			"delivered notification ID = %q; expected %q",
			delivery.lastNotification.ID,
			item.ID,
		)
	}
}

func TestServiceCreate_DuplicateDoesNotDeliverAgain(t *testing.T) {
	ctx := context.Background()

	repo := &fakeRepository{
		createNotification: nil,
		createCreated:      false,
	}

	delivery := &fakeDelivery{}
	service := NewService(repo, delivery)

	got, created, err := service.Create(ctx, validCreateRequest())
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	if created {
		t.Fatal("expected duplicate notification not to be created")
	}

	if got != nil {
		t.Fatalf("expected nil notification for duplicate, got %#v", got)
	}

	if repo.createCalls != 1 {
		t.Fatalf("repository Create calls = %d; expected 1", repo.createCalls)
	}

	if delivery.calls != 0 {
		t.Fatalf("delivery calls = %d; expected 0", delivery.calls)
	}
}

func TestServiceCreate_DeliveryFailureDoesNotFailPersistence(t *testing.T) {
	ctx := context.Background()
	item := testNotification()

	repo := &fakeRepository{
		createNotification: item,
		createCreated:      true,
	}

	delivery := &fakeDelivery{
		err: errTestDelivery,
	}

	service := NewService(repo, delivery)

	got, created, err := service.Create(ctx, validCreateRequest())
	if err != nil {
		t.Fatalf(
			"expected delivery failure to be best-effort, got error: %v",
			err,
		)
	}

	if !created {
		t.Fatal("expected persisted notification to remain created")
	}

	if got == nil || got.ID != item.ID {
		t.Fatal("expected persisted notification in response")
	}

	if delivery.calls != 1 {
		t.Fatalf("delivery calls = %d; expected 1", delivery.calls)
	}
}

func TestServiceCreate_WithoutDeliveryStillSucceeds(t *testing.T) {
	ctx := context.Background()
	item := testNotification()

	repo := &fakeRepository{
		createNotification: item,
		createCreated:      true,
	}

	service := NewService(repo, nil)

	got, created, err := service.Create(ctx, validCreateRequest())
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	if !created {
		t.Fatal("expected notification to be created")
	}

	if got == nil || got.ID != item.ID {
		t.Fatal("expected created notification")
	}
}

func TestServiceCreate_InvalidRequestDoesNotCallRepository(t *testing.T) {
	ctx := context.Background()
	repo := &fakeRepository{}
	delivery := &fakeDelivery{}

	service := NewService(repo, delivery)

	_, _, err := service.Create(ctx, CreateRequest{})
	if !errors.Is(err, ErrInvalidNotification) {
		t.Fatalf(
			"expected ErrInvalidNotification, got %v",
			err,
		)
	}

	if repo.createCalls != 0 {
		t.Fatalf("repository Create calls = %d; expected 0", repo.createCalls)
	}

	if delivery.calls != 0 {
		t.Fatalf("delivery calls = %d; expected 0", delivery.calls)
	}
}

func TestServiceList_ForwardsRequestToRepository(t *testing.T) {
	ctx := context.Background()

	expected := []Notification{
		*testNotification(),
	}

	repo := &fakeRepository{
		listNotifications: expected,
	}

	service := NewService(repo, nil)

	req := ListRequest{
		UserID:     "user-1",
		UnreadOnly: true,
		Limit:      20,
		Offset:     5,
	}

	got, err := service.List(ctx, req)
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}

	if repo.listCalls != 1 {
		t.Fatalf("repository List calls = %d; expected 1", repo.listCalls)
	}

	if repo.lastListRequest != req {
		t.Fatalf(
			"repository request = %#v; expected %#v",
			repo.lastListRequest,
			req,
		)
	}

	if len(got) != 1 {
		t.Fatalf("notification count = %d; expected 1", len(got))
	}

	if got[0].ID != expected[0].ID {
		t.Fatalf(
			"notification ID = %q; expected %q",
			got[0].ID,
			expected[0].ID,
		)
	}
}

func TestServiceList_RejectsMissingUserID(t *testing.T) {
	ctx := context.Background()
	repo := &fakeRepository{}
	service := NewService(repo, nil)

	_, err := service.List(ctx, ListRequest{})
	if !errors.Is(err, ErrInvalidNotification) {
		t.Fatalf("expected ErrInvalidNotification, got %v", err)
	}

	if repo.listCalls != 0 {
		t.Fatalf("repository List calls = %d; expected 0", repo.listCalls)
	}
}

func TestServiceCountUnread(t *testing.T) {
	ctx := context.Background()

	repo := &fakeRepository{
		unreadCount: 3,
	}

	service := NewService(repo, nil)

	count, err := service.CountUnread(ctx, "user-1")
	if err != nil {
		t.Fatalf("CountUnread returned error: %v", err)
	}

	if count != 3 {
		t.Fatalf("unread count = %d; expected 3", count)
	}

	if repo.unreadCountCalls != 1 {
		t.Fatalf(
			"repository CountUnread calls = %d; expected 1",
			repo.unreadCountCalls,
		)
	}
}

func TestServiceMarkRead(t *testing.T) {
	ctx := context.Background()

	item := testNotification()
	item.IsRead = true
	now := time.Now()
	item.ReadAt = &now

	repo := &fakeRepository{
		markReadNotification: item,
	}

	service := NewService(repo, nil)

	got, err := service.MarkRead(ctx, "user-1", "notification-1")
	if err != nil {
		t.Fatalf("MarkRead returned error: %v", err)
	}

	if got == nil || !got.IsRead {
		t.Fatal("expected notification to be marked read")
	}

	if repo.markReadCalls != 1 {
		t.Fatalf(
			"repository MarkRead calls = %d; expected 1",
			repo.markReadCalls,
		)
	}

	if repo.lastMarkReadUserID != "user-1" {
		t.Fatalf(
			"user ID = %q; expected user-1",
			repo.lastMarkReadUserID,
		)
	}

	if repo.lastMarkReadID != "notification-1" {
		t.Fatalf(
			"notification ID = %q; expected notification-1",
			repo.lastMarkReadID,
		)
	}
}

func TestServiceMarkRead_RejectsMissingIDs(t *testing.T) {
	tests := []struct {
		name           string
		userID         string
		notificationID string
	}{
		{
			name:           "missing user id",
			userID:         "",
			notificationID: "notification-1",
		},
		{
			name:           "missing notification id",
			userID:         "user-1",
			notificationID: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{}
			service := NewService(repo, nil)

			_, err := service.MarkRead(
				context.Background(),
				tt.userID,
				tt.notificationID,
			)
			if !errors.Is(err, ErrInvalidNotification) {
				t.Fatalf(
					"expected ErrInvalidNotification, got %v",
					err,
				)
			}

			if repo.markReadCalls != 0 {
				t.Fatalf(
					"repository MarkRead calls = %d; expected 0",
					repo.markReadCalls,
				)
			}
		})
	}
}

func TestServiceMarkAllRead(t *testing.T) {
	ctx := context.Background()

	repo := &fakeRepository{
		markAllReadCount: 4,
	}

	service := NewService(repo, nil)

	count, err := service.MarkAllRead(ctx, "user-1")
	if err != nil {
		t.Fatalf("MarkAllRead returned error: %v", err)
	}

	if count != 4 {
		t.Fatalf("updated count = %d; expected 4", count)
	}

	if repo.markAllReadCalls != 1 {
		t.Fatalf(
			"repository MarkAllRead calls = %d; expected 1",
			repo.markAllReadCalls,
		)
	}
}

func TestServiceDeleteOlderThan(t *testing.T) {
	ctx := context.Background()

	repo := &fakeRepository{
		deleteCount: 12,
	}

	service := NewService(repo, nil)

	count, err := service.DeleteOlderThan(ctx, 90)
	if err != nil {
		t.Fatalf("DeleteOlderThan returned error: %v", err)
	}

	if count != 12 {
		t.Fatalf("deleted count = %d; expected 12", count)
	}

	if repo.deleteCalls != 1 {
		t.Fatalf(
			"repository DeleteOlderThan calls = %d; expected 1",
			repo.deleteCalls,
		)
	}
}

func TestServiceDeleteOlderThan_RejectsInvalidDays(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo, nil)

	_, err := service.DeleteOlderThan(context.Background(), 0)
	if err == nil {
		t.Fatal("expected error for invalid retention days")
	}

	if repo.deleteCalls != 0 {
		t.Fatalf(
			"repository DeleteOlderThan calls = %d; expected 0",
			repo.deleteCalls,
		)
	}
}
