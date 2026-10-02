package matchmaker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"aidanwoods.dev/go-paseto"
)

const (
	defaultEdgegapBaseURL      = "https://api.edgegap.com"
	defaultEdgegapPollInterval = 2 * time.Second

	edgegapStatusReady      = "READY"
	edgegapStatusError      = "ERROR"
	edgegapStatusTerminated = "TERMINATED"
)

type EdgegapProvisioner struct {
	apiKey      string
	appName     string
	versionName string

	baseURL      string
	client       *http.Client
	pollInterval time.Duration

	deploymentTimeout time.Duration
	maxStatusFailures int

	s2sKey      paseto.V4SymmetricKey
	s2sTokenTTL time.Duration

	maxRetries int
	retryDelay time.Duration
}

func NewEdgegapProvisioner(
	apiKey string,
	appName string,
	versionName string,
	s2sKey paseto.V4SymmetricKey,
	s2sTokenTTL time.Duration,
) *EdgegapProvisioner {
	return &EdgegapProvisioner{
		apiKey:            apiKey,
		appName:           appName,
		versionName:       versionName,
		baseURL:           defaultEdgegapBaseURL,
		client:            &http.Client{Timeout: 15 * time.Second},
		pollInterval:      defaultEdgegapPollInterval,
		s2sKey:            s2sKey,
		s2sTokenTTL:       s2sTokenTTL,
		maxRetries:        3,
		retryDelay:        2 * time.Second,
		deploymentTimeout: 2 * time.Minute,
		maxStatusFailures: 3,
	}
}

func (e *EdgegapProvisioner) Provision(
	ctx context.Context,
	req ProvisionRequest,
) (*ServerHandle, error) {
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("validate provision request: %w", err)
	}

	if err := e.validateConfig(); err != nil {
		return nil, err
	}

	s2sToken, err := e.generateS2SToken(req.MatchID)
	if err != nil {
		return nil, fmt.Errorf("generate s2s token: %w", err)
	}

	latitude, longitude, err := edgegapCoordinatesForRegion(req.Region)
	if err != nil {
		return nil, err
	}

	deploymentID, err := e.createDeployment(
		ctx,
		req,
		s2sToken,
		latitude,
		longitude,
	)
	if err != nil {
		return nil, err
	}

	handle, err := e.waitUntilReady(ctx, deploymentID, s2sToken)
	if err != nil {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if stopErr := e.Deprovision(stopCtx, deploymentID); stopErr != nil {
			return nil, errors.Join(
				err,
				fmt.Errorf("cleanup failed deployment %s: %w", deploymentID, stopErr),
			)
		}

		return nil, err
	}

	return handle, nil
}

func (e *EdgegapProvisioner) createDeployment(
	ctx context.Context,
	req ProvisionRequest,
	s2sToken string,
	latitude float64,
	longitude float64,
) (string, error) {
	var lastErr error

	for attempt := 1; attempt <= e.maxRetries; attempt++ {
		deploymentID, err := e.createDeploymentOnce(
			ctx,
			req,
			s2sToken,
			latitude,
			longitude,
		)
		if err == nil {
			return deploymentID, nil
		}

		lastErr = err

		if ctx.Err() != nil {
			return "", fmt.Errorf(
				"create Edgegap deployment cancelled: %w",
				ctx.Err(),
			)
		}

		if !isRetryableEdgegapError(err) {
			return "", fmt.Errorf(
				"create Edgegap deployment failed: %w",
				err,
			)
		}

		if attempt == e.maxRetries {
			break
		}

		slog.WarnContext(
			ctx,
			"Edgegap deployment request failed, retrying",
			"attempt",
			attempt,
			"max_retries",
			e.maxRetries,
			"error",
			err,
		)

		timer := time.NewTimer(e.retryDelay)

		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}

			return "", fmt.Errorf(
				"create Edgegap deployment cancelled while waiting to retry: %w",
				ctx.Err(),
			)

		case <-timer.C:
		}
	}

	return "", fmt.Errorf(
		"Edgegap deployment failed after %d attempts: %w",
		e.maxRetries,
		lastErr,
	)
}

func (e *EdgegapProvisioner) createDeploymentOnce(
	ctx context.Context,
	req ProvisionRequest,
	s2sToken string,
	latitude float64,
	longitude float64,
) (string, error) {
	payload := edgegapDeployRequest{
		Application:            e.appName,
		Version:                e.versionName,
		RequireCachedLocations: false,
		Users: []edgegapDeploymentUser{
			{
				UserType: "geo_coordinates",
				UserData: edgegapUserData{
					Latitude:  latitude,
					Longitude: longitude,
				},
			},
		},
		EnvironmentVariables: []edgegapEnvironmentVar{
			{
				Key:      "MATCH_ID",
				Value:    req.MatchID,
				IsHidden: false,
			},
			{
				Key:      "MATCH_MODE",
				Value:    req.Mode,
				IsHidden: false,
			},
			{
				Key:      "MATCH_REGION",
				Value:    req.Region,
				IsHidden: false,
			},
			{
				Key:      "EXPECTED_PLAYERS",
				Value:    strings.Join(req.Players, ","),
				IsHidden: false,
			},
			{
				Key:      "S2S_TOKEN",
				Value:    s2sToken,
				IsHidden: true,
			},
		},
		Tags: []string{
			"match-" + req.MatchID,
			"mode-" + req.Mode,
			"region-" + req.Region,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal edgegap deployment request: %w", err)
	}

	endpoint := strings.TrimRight(e.baseURL, "/") + "/v2/deployments"

	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		endpoint,
		bytes.NewReader(body),
	)
	if err != nil {
		return "", fmt.Errorf("create edgegap deployment request: %w", err)
	}

	e.setV2Headers(httpReq)

	resp, err := e.client.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("send edgegap deployment request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusAccepted {
		return "", edgegapHTTPError("create deployment", resp)
	}

	var result edgegapDeployResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode edgegap deployment response: %w", err)
	}

	if strings.TrimSpace(result.RequestID) == "" {
		return "", fmt.Errorf("edgegap deployment response missing request_id")
	}

	return result.RequestID, nil
}

func (e *EdgegapProvisioner) waitUntilReady(
	ctx context.Context,
	deploymentID string,
	s2sToken string,
) (*ServerHandle, error) {
	if strings.TrimSpace(deploymentID) == "" {
		return nil, fmt.Errorf("deployment id is required")
	}

	pollCtx, cancel := context.WithTimeout(ctx, e.deploymentTimeout)
	defer cancel()

	consecutiveFailures := 0

	for {
		status, err := e.getDeploymentStatus(pollCtx, deploymentID)
		if err != nil {
			if pollCtx.Err() != nil {
				return nil, fmt.Errorf(
					"wait for Edgegap deployment %s: %w",
					deploymentID,
					pollCtx.Err(),
				)
			}

			if !isRetryableEdgegapError(err) {
				return nil, fmt.Errorf(
					"get Edgegap deployment %s status: %w",
					deploymentID,
					err,
				)
			}

			consecutiveFailures++

			if consecutiveFailures > e.maxStatusFailures {
				return nil, fmt.Errorf(
					"get Edgegap deployment %s status failed %d consecutive times: %w",
					deploymentID,
					consecutiveFailures,
					err,
				)
			}

			slog.WarnContext(
				pollCtx,
				"Edgegap status request failed, retrying",
				"deployment_id", deploymentID,
				"failure_count", consecutiveFailures,
				"max_failures", e.maxStatusFailures,
				"error", err,
			)
		} else {
			consecutiveFailures = 0

			if status.Error {
				detail := strings.TrimSpace(status.ErrorDetail)
				if detail == "" {
					detail = "unknown deployment error"
				}

				return nil, fmt.Errorf(
					"Edgegap deployment %s failed: %s",
					deploymentID,
					detail,
				)
			}

			switch normalizeEdgegapStatus(status.CurrentStatus) {
			case edgegapStatusReady:
				host := strings.TrimSpace(status.FQDN)
				if host == "" {
					host = strings.TrimSpace(status.PublicIP)
				}

				if host == "" {
					return nil, fmt.Errorf(
						"Edgegap deployment %s is ready but has no FQDN or public IP",
						deploymentID,
					)
				}

				port, err := selectGamePort(status.Ports)
				if err != nil {
					return nil, fmt.Errorf(
						"Edgegap deployment %s is ready without a usable port: %w",
						deploymentID,
						err,
					)
				}

				handle := &ServerHandle{
					ServerID: deploymentID,
					Provider: ProviderEdgegap,
					IP:       host,
					Port:     port,
					S2SToken: s2sToken,
				}

				if err := handle.Validate(); err != nil {
					return nil, fmt.Errorf(
						"validate Edgegap server handle: %w",
						err,
					)
				}

				return handle, nil

			case edgegapStatusError:
				detail := strings.TrimSpace(status.ErrorDetail)
				if detail == "" {
					detail = "deployment entered error state"
				}

				return nil, fmt.Errorf(
					"Edgegap deployment %s failed: %s",
					deploymentID,
					detail,
				)

			case edgegapStatusTerminated:
				return nil, fmt.Errorf(
					"Edgegap deployment %s terminated before becoming ready",
					deploymentID,
				)
			}
		}

		timer := time.NewTimer(e.pollInterval)

		select {
		case <-pollCtx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}

			return nil, fmt.Errorf(
				"wait for Edgegap deployment %s: %w",
				deploymentID,
				pollCtx.Err(),
			)

		case <-timer.C:
		}
	}
}

func normalizeEdgegapStatus(status string) string {
	normalized := strings.ToUpper(strings.TrimSpace(status))
	normalized = strings.TrimPrefix(normalized, "STATUS.")

	return normalized
}

func (e *EdgegapProvisioner) getDeploymentStatus(
	ctx context.Context,
	deploymentID string,
) (*edgegapStatusResponse, error) {
	endpoint := strings.TrimRight(e.baseURL, "/") +
		"/v1/status/" +
		url.PathEscape(deploymentID)

	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		endpoint,
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create edgegap status request: %w", err)
	}

	e.setV1Headers(httpReq)

	resp, err := e.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("send edgegap status request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, edgegapHTTPError("get deployment status", resp)
	}

	var status edgegapStatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		return nil, fmt.Errorf("decode edgegap status response: %w", err)
	}

	return &status, nil
}

func (e *EdgegapProvisioner) Deprovision(
	ctx context.Context,
	serverID string,
) error {
	if strings.TrimSpace(serverID) == "" {
		return fmt.Errorf("server id is required")
	}

	endpoint := strings.TrimRight(e.baseURL, "/") +
		"/v1/stop/" +
		url.PathEscape(serverID)

	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodDelete,
		endpoint,
		nil,
	)
	if err != nil {
		return fmt.Errorf("create edgegap stop request: %w", err)
	}

	e.setV1Headers(httpReq)

	resp, err := e.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("send edgegap stop request: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK,
		http.StatusAccepted,
		http.StatusGone:
		return nil

	default:
		return edgegapHTTPError("stop deployment", resp)
	}
}

func (e *EdgegapProvisioner) validateConfig() error {
	if strings.TrimSpace(e.apiKey) == "" {
		return fmt.Errorf("edgegap api key is required")
	}

	if strings.TrimSpace(e.appName) == "" {
		return fmt.Errorf("edgegap app name is required")
	}

	if strings.TrimSpace(e.versionName) == "" {
		return fmt.Errorf("edgegap version name is required")
	}

	if e.client == nil {
		return fmt.Errorf("edgegap http client is required")
	}

	if e.pollInterval <= 0 {
		return fmt.Errorf("edgegap poll interval must be greater than zero")
	}

	if e.deploymentTimeout <= 0 {
		return fmt.Errorf("Edgegap deployment timeout must be greater than zero")
	}

	if e.maxStatusFailures < 0 {
		return fmt.Errorf("Edgegap max status failures cannot be negative")
	}

	if e.maxRetries <= 0 {
		return fmt.Errorf("Edgegap max retries must be greater than zero")
	}

	if e.retryDelay < 0 {
		return fmt.Errorf("Edgegap retry delay cannot be negative")
	}

	return nil
}

func (e *EdgegapProvisioner) setV2Headers(req *http.Request) {
	req.Header.Set("Authorization", e.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
}

func (e *EdgegapProvisioner) setV1Headers(req *http.Request) {
	req.Header.Set("Authorization", "token "+e.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
}

func (e *EdgegapProvisioner) generateS2SToken(matchID string) (string, error) {
	now := time.Now()

	token := paseto.NewToken()
	token.SetIssuedAt(now)
	token.SetExpiration(now.Add(e.s2sTokenTTL))
	token.SetString("match_id", matchID)
	token.SetString("type", "s2s")

	return token.V4Encrypt(e.s2sKey, nil), nil
}

func selectGamePort(ports map[string]edgegapPort) (int, error) {
	if len(ports) == 0 {
		return 0, fmt.Errorf("no ports returned")
	}

	if port, exists := ports["7777"]; exists && port.External > 0 {
		return port.External, nil
	}

	for _, port := range ports {
		if port.External <= 0 {
			continue
		}

		if strings.EqualFold(port.Protocol, "UDP") {
			return port.External, nil
		}
	}

	for _, port := range ports {
		if port.External > 0 {
			return port.External, nil
		}
	}

	return 0, fmt.Errorf("no valid external port returned")
}

func edgegapHTTPError(operation string, resp *http.Response) error {
	message := http.StatusText(resp.StatusCode)

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err == nil {
		responseMessage := strings.TrimSpace(string(body))
		if responseMessage != "" {
			message = responseMessage
		}
	}

	return &edgegapAPIError{
		Operation:  operation,
		StatusCode: resp.StatusCode,
		Message:    message,
	}
}

func isRetryableEdgegapError(err error) bool {
	if err == nil {
		return false
	}

	var apiErr *edgegapAPIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusRequestTimeout,
			http.StatusTooManyRequests:
			return true
		}

		return apiErr.StatusCode >= http.StatusInternalServerError
	}

	var networkErr net.Error
	if errors.As(err, &networkErr) {
		return true
	}

	return false
}

// Region-based matchmaking already selected the preferred deployment region.
// These coordinates give Edgegap a placement centroid for that region.
func edgegapCoordinatesForRegion(region string) (float64, float64, error) {
	switch strings.ToLower(strings.TrimSpace(region)) {
	case "asia", "asia-south", "india", "in":
		return 19.0760, 72.8777, nil // Mumbai

	case "asia-southeast", "singapore", "sg":
		return 1.3521, 103.8198, nil

	case "eu", "europe", "eu-west":
		return 50.1109, 8.6821, nil // Frankfurt

	case "us-east", "na-east":
		return 39.0438, -77.4874, nil

	case "us-west", "na-west":
		return 37.7749, -122.4194, nil

	default:
		return 0, 0, fmt.Errorf(
			"unsupported edgegap deployment region: %s",
			region,
		)
	}
}

// ValidateEdgegapRegion reports whether region can be used for Edgegap deployments.
func ValidateEdgegapRegion(region string) error {
	_, _, err := edgegapCoordinatesForRegion(region)
	return err
}
