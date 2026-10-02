package matchmaker

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestGetActiveGameServer_ReturnsServer(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})

	handle := &ServerHandle{
		ServerID: "server-1",
		Provider: ProviderLocal,
		IP:       "127.0.0.1",
		Port:     7777,
		S2SToken: "test-token",
	}

	expected, err := NewActiveGameServer(
		"match-1",
		"casual",
		"local",
		[]string{"user-1", "user-2"},
		handle,
	)
	if err != nil {
		t.Fatalf(
			"NewActiveGameServer failed: %v",
			err,
		)
	}

	serverData, err := expected.Marshal()
	if err != nil {
		t.Fatalf(
			"marshal active game server: %v",
			err,
		)
	}

	err = store.Set(
		ctx,
		KeyActiveServer(expected.MatchID),
		string(serverData),
		10*time.Minute,
	)
	if err != nil {
		t.Fatalf(
			"store active game server: %v",
			err,
		)
	}

	actual, err := svc.GetActiveGameServer(
		ctx,
		expected.MatchID,
	)
	if err != nil {
		t.Fatalf(
			"GetActiveGameServer failed: %v",
			err,
		)
	}

	if actual.MatchID != expected.MatchID {
		t.Fatalf(
			"expected match ID %s, got %s",
			expected.MatchID,
			actual.MatchID,
		)
	}

	if actual.ServerID != expected.ServerID {
		t.Fatalf(
			"expected server ID %s, got %s",
			expected.ServerID,
			actual.ServerID,
		)
	}

	if actual.IP != expected.IP {
		t.Fatalf(
			"expected IP %s, got %s",
			expected.IP,
			actual.IP,
		)
	}

	if actual.Port != expected.Port {
		t.Fatalf(
			"expected port %d, got %d",
			expected.Port,
			actual.Port,
		)
	}

	if actual.Provider != expected.Provider {
		t.Fatalf(
			"expected provider %s, got %s",
			expected.Provider,
			actual.Provider,
		)
	}
}

func TestGetActiveGameServer_NotFound(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})

	_, err := svc.GetActiveGameServer(
		ctx,
		"missing-match",
	)

	if !errors.Is(
		err,
		ErrActiveGameServerNotFound,
	) {
		t.Fatalf(
			"expected ErrActiveGameServerNotFound, got %v",
			err,
		)
	}
}

func TestGetActiveGameServer_EmptyMatchID(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})

	_, err := svc.GetActiveGameServer(ctx, "")
	if err == nil {
		t.Fatal("expected error for empty match ID")
	}
}

func TestGetActiveGameServer_InvalidStoredData(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})

	err := store.Set(
		ctx,
		KeyActiveServer("match-1"),
		"invalid-json",
		10*time.Minute,
	)
	if err != nil {
		t.Fatalf(
			"store invalid data: %v",
			err,
		)
	}

	_, err = svc.GetActiveGameServer(
		ctx,
		"match-1",
	)
	if err == nil {
		t.Fatal("expected parse error")
	}
}

func TestRemoveActiveGameServer(t *testing.T) {
	ctx := context.Background()

	store := newFakeStore()
	provisioner := &fakeProvisioner{}
	svc := testService(store, provisioner)

	handle := &ServerHandle{
		ServerID: "server-1",
		Provider: ProviderLocal,
		IP:       "127.0.0.1",
		Port:     7777,
		S2SToken: "token",
	}

	server, err := NewActiveGameServer(
		"match-1",
		"casual",
		"local",
		[]string{"u1", "u2"},
		handle,
	)
	if err != nil {
		t.Fatal(err)
	}

	data, err := server.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	err = store.Set(
		ctx,
		KeyActiveServer(server.MatchID),
		string(data),
		time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}

	err = svc.RemoveActiveGameServer(
		ctx,
		server.MatchID,
	)
	if err != nil {
		t.Fatal(err)
	}

	if provisioner.deprovisionedServerID != server.ServerID {
		t.Fatalf(
			"expected deprovision %s got %s",
			server.ServerID,
			provisioner.deprovisionedServerID,
		)
	}

	_, err = store.Get(
		ctx,
		KeyActiveServer(server.MatchID),
	)
	if err == nil {
		t.Fatal("expected active server deleted")
	}
}

func TestRemoveActiveGameServer_NotFound(t *testing.T) {
	ctx := context.Background()

	store := newFakeStore()
	svc := testService(
		store,
		&fakeProvisioner{},
	)

	err := svc.RemoveActiveGameServer(
		ctx,
		"missing-match",
	)

	if !errors.Is(
		err,
		ErrActiveGameServerNotFound,
	) {
		t.Fatalf(
			"expected ErrActiveGameServerNotFound got %v",
			err,
		)
	}
}
