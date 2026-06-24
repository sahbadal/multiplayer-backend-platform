package email

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Sender interface
type Sender interface {
	SendOTP(ctx context.Context, firstName, toEmail, otp string) error
}

// ResendMailer holds our reusable HTTP client
type ResendMailer struct {
	apiKey string
	apiURL string
	from   string
	client *http.Client
}

// NewResendMailer allocates the HTTP client once for reuse
func NewResendMailer(apiKey, apiURL, from string) *ResendMailer {
	// Fallback standard URL
	if apiURL == "" {
		apiURL = "https://api.resend.com/emails"
	}
	return &ResendMailer{
		apiKey: apiKey,
		apiURL: apiURL,
		from:   from,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Resend API Payload Struct
type ResendRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Html    string   `json:"html"`
}

// Implementation
func (m *ResendMailer) SendOTP(ctx context.Context, firstName, toEmail, otp string) error {
	// Build Resend payload cleanly
	payload := ResendRequest{
		From:    m.from,
		To:      []string{toEmail},
		Subject: "Your Registration OTP",
		Html:    fmt.Sprintf("<div><b>Hello %s,</b><br><br>Your OTP for registration is: <h2>%s</h2><br>It is valid for 10 minutes.</div>", firstName, otp),
	}
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal email payload: %w", err)
	}

	// Create HTTP Request with Context
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.apiURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create http request: %w", err)
	}

	// Set Resend Specific Headers (Crucial: Bearer token format)
	req.Header.Set("Authorization", "Bearer "+m.apiKey)
	req.Header.Set("Content-Type", "application/json")

	// Execute using the pooled client
	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to execute api request: %w", err)
	}
	defer resp.Body.Close()

	// Check response
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("resend api error (status %d): %s", resp.StatusCode, string(bodyBytes))
	}
	return nil
}
