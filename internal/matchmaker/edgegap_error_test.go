package matchmaker

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func fakeHTTPResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestEdgegapHTTPError_UsesResponseBody(t *testing.T) {
	resp := fakeHTTPResponse(http.StatusBadRequest, `  {"message":"app version not found"}  `)

	err := edgegapHTTPError("create deployment", resp)

	var apiErr *edgegapAPIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *edgegapAPIError, got %T", err)
	}
	if apiErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", apiErr.StatusCode)
	}
	if apiErr.Message != `{"message":"app version not found"}` {
		t.Fatalf("expected trimmed response body as message, got %q", apiErr.Message)
	}
}

func TestEdgegapHTTPError_EmptyBody_FallsBackToStatusText(t *testing.T) {
	resp := fakeHTTPResponse(http.StatusServiceUnavailable, "   ")

	err := edgegapHTTPError("get deployment status", resp)

	var apiErr *edgegapAPIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *edgegapAPIError, got %T", err)
	}
	if apiErr.Message != http.StatusText(http.StatusServiceUnavailable) {
		t.Fatalf("expected status text fallback, got %q", apiErr.Message)
	}
}

func TestValidateEdgegapRegion(t *testing.T) {
	tests := []struct {
		region  string
		wantErr bool
	}{
		{"asia", false},
		{"  India ", false},
		{"sg", false},
		{"eu", false},
		{"us-east", false},
		{"us-west", false},
		{"local", true},
		{"", true},
		{"mars", true},
	}

	for _, tt := range tests {
		t.Run(tt.region, func(t *testing.T) {
			err := ValidateEdgegapRegion(tt.region)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateEdgegapRegion(%q) err=%v, wantErr=%v", tt.region, err, tt.wantErr)
			}
		})
	}
}
