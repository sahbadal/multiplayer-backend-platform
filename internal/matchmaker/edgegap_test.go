package matchmaker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEdgegapCreateDeploymentRetriesAndSucceeds(t *testing.T) {
	t.Parallel()

	var requestCount int32

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Errorf("expected POST request, got %s", r.Method)
			}

			if r.URL.Path != "/v2/deployments" {
				t.Errorf(
					"expected path /v2/deployments, got %s",
					r.URL.Path,
				)
			}

			count := atomic.AddInt32(&requestCount, 1)

			if count < 3 {
				http.Error(
					w,
					`{"message":"temporary failure"}`,
					http.StatusInternalServerError,
				)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)

			_ = json.NewEncoder(w).Encode(edgegapDeployResponse{
				RequestID: "deployment-123",
			})
		},
	))
	defer server.Close()

	provisioner := &EdgegapProvisioner{
		apiKey:      "test-api-key",
		appName:     "test-app",
		versionName: "v1",
		baseURL:     server.URL,
		client:      server.Client(),

		maxRetries: 3,
		retryDelay: time.Millisecond,
	}

	deploymentID, err := provisioner.createDeployment(
		context.Background(),
		ProvisionRequest{
			MatchID: "match-123",
			Mode:    "duo",
			Region:  "india",
			Players: []string{
				"player-1",
				"player-2",
			},
		},
		"test-s2s-token",
		19.0760,
		72.8777,
	)
	if err != nil {
		t.Fatalf("createDeployment returned error: %v", err)
	}

	if deploymentID != "deployment-123" {
		t.Fatalf(
			"expected deployment id deployment-123, got %s",
			deploymentID,
		)
	}

	if got := atomic.LoadInt32(&requestCount); got != 3 {
		t.Fatalf("expected 3 requests, got %d", got)
	}
}

func TestEdgegapCreateDeploymentFailsAfterMaximumRetries(t *testing.T) {
	t.Parallel()

	var requestCount int32

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(&requestCount, 1)

			http.Error(
				w,
				`{"message":"service unavailable"}`,
				http.StatusServiceUnavailable,
			)
		},
	))
	defer server.Close()

	provisioner := &EdgegapProvisioner{
		apiKey:      "test-api-key",
		appName:     "test-app",
		versionName: "v1",
		baseURL:     server.URL,
		client:      server.Client(),

		maxRetries: 3,
		retryDelay: time.Millisecond,
	}

	_, err := provisioner.createDeployment(
		context.Background(),
		ProvisionRequest{
			MatchID: "match-123",
			Mode:    "duo",
			Region:  "india",
			Players: []string{
				"player-1",
				"player-2",
			},
		},
		"test-s2s-token",
		19.0760,
		72.8777,
	)
	if err == nil {
		t.Fatal("expected createDeployment to return an error")
	}

	if !strings.Contains(err.Error(), "failed after 3 attempts") {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := atomic.LoadInt32(&requestCount); got != 3 {
		t.Fatalf("expected 3 requests, got %d", got)
	}
}

func TestEdgegapWaitUntilReadyReturnsServerHandle(t *testing.T) {
	t.Parallel()

	var requestCount int32

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Errorf("expected GET request, got %s", r.Method)
			}

			if r.URL.Path != "/v1/status/deployment-123" {
				t.Errorf(
					"expected path /v1/status/deployment-123, got %s",
					r.URL.Path,
				)
			}

			count := atomic.AddInt32(&requestCount, 1)

			w.Header().Set("Content-Type", "application/json")

			if count == 1 {
				_ = json.NewEncoder(w).Encode(edgegapStatusResponse{
					RequestID:     "deployment-123",
					CurrentStatus: "Status.PROVISIONING",
					Running:       false,
				})
				return
			}

			_ = json.NewEncoder(w).Encode(edgegapStatusResponse{
				RequestID:     "deployment-123",
				CurrentStatus: "Status.READY",
				Running:       true,
				FQDN:          "game.example.edgegap.net",
				PublicIP:      "203.0.113.10",
				Ports: map[string]edgegapPort{
					"7777": {
						External: 32000,
						Internal: 7777,
						Protocol: "UDP",
						Name:     "game-port",
					},
				},
			})
		},
	))
	defer server.Close()

	provisioner := &EdgegapProvisioner{
		apiKey:       "test-api-key",
		baseURL:      server.URL,
		client:       server.Client(),
		pollInterval: time.Millisecond,

		deploymentTimeout: 2 * time.Second,
		maxStatusFailures: 3,
	}

	handle, err := provisioner.waitUntilReady(
		context.Background(),
		"deployment-123",
		"test-s2s-token",
	)
	if err != nil {
		t.Fatalf("waitUntilReady returned error: %v", err)
	}

	if handle.ServerID != "deployment-123" {
		t.Errorf(
			"expected server id deployment-123, got %s",
			handle.ServerID,
		)
	}

	if handle.Provider != ProviderEdgegap {
		t.Errorf(
			"expected provider %s, got %s",
			ProviderEdgegap,
			handle.Provider,
		)
	}

	if handle.IP != "game.example.edgegap.net" {
		t.Errorf(
			"expected FQDN game.example.edgegap.net, got %s",
			handle.IP,
		)
	}

	if handle.Port != 32000 {
		t.Errorf("expected port 32000, got %d", handle.Port)
	}

	if handle.S2SToken != "test-s2s-token" {
		t.Errorf("unexpected S2S token")
	}

	if got := atomic.LoadInt32(&requestCount); got != 2 {
		t.Fatalf("expected 2 status requests, got %d", got)
	}
}

func TestEdgegapWaitUntilReadyStopsOnTerminatedStatus(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")

			_ = json.NewEncoder(w).Encode(edgegapStatusResponse{
				RequestID:     "deployment-terminated",
				CurrentStatus: "Status.TERMINATED",
				Running:       false,
			})
		},
	))
	defer server.Close()

	provisioner := &EdgegapProvisioner{
		apiKey:       "test-api-key",
		baseURL:      server.URL,
		client:       server.Client(),
		pollInterval: time.Millisecond,

		deploymentTimeout: time.Second,
		maxStatusFailures: 3,
	}

	_, err := provisioner.waitUntilReady(
		context.Background(),
		"deployment-terminated",
		"test-s2s-token",
	)
	if err == nil {
		t.Fatal("expected terminated deployment to return an error")
	}

	if !strings.Contains(
		strings.ToLower(err.Error()),
		"terminated before becoming ready",
	) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEdgegapCreateDeploymentDoesNotRetryPermanentError(t *testing.T) {
	t.Parallel()

	var requestCount int32

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(&requestCount, 1)

			http.Error(
				w,
				`{"message":"invalid application"}`,
				http.StatusBadRequest,
			)
		},
	))
	defer server.Close()

	provisioner := &EdgegapProvisioner{
		apiKey:      "test-api-key",
		appName:     "test-app",
		versionName: "v1",
		baseURL:     server.URL,
		client:      server.Client(),
		maxRetries:  3,
		retryDelay:  time.Millisecond,
	}

	_, err := provisioner.createDeployment(
		context.Background(),
		ProvisionRequest{
			MatchID: "match-123",
			Mode:    "duo",
			Region:  "india",
			Players: []string{
				"player-1",
				"player-2",
			},
		},
		"test-s2s-token",
		19.0760,
		72.8777,
	)
	if err == nil {
		t.Fatal("expected permanent API error")
	}

	if !strings.Contains(err.Error(), "status 400") {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := atomic.LoadInt32(&requestCount); got != 1 {
		t.Fatalf(
			"expected permanent error to make 1 request, got %d",
			got,
		)
	}
}
