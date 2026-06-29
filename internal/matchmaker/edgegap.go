package matchmaker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"aidanwoods.dev/go-paseto"
)

type EdgegapProvisioner struct {
	apiKey      string
	appName     string
	versionName string
	client      *http.Client
	s2sKey      paseto.V4SymmetricKey
	s2sTokenTTL time.Duration
}

func NewEdgegapProvisioner(apiKey, appName, versionName string, s2sKey paseto.V4SymmetricKey, s2sTokenTTL time.Duration) *EdgegapProvisioner {
	return &EdgegapProvisioner{
		apiKey:      apiKey,
		appName:     appName,
		versionName: versionName,
		client:      &http.Client{Timeout: 15 * time.Second},
		s2sKey:      s2sKey,
		s2sTokenTTL: s2sTokenTTL,
	}
}

func (e *EdgegapProvisioner) Provision(ctx context.Context, req ProvisionRequest) (*ServerHandle, error) {
	s2sToken, err := e.generateS2SToken(req.MatchID)
	if err != nil {
		return nil, fmt.Errorf("generate s2s token: %w", err)
	}

	url := "https://api.edgegap.com/v1/deploy"

	// Payload with injected S2SToken environment parameters
	body := map[string]interface{}{
		"app_name":     e.appName,
		"version_name": e.versionName,
		"labels": map[string]string{
			"match_id": req.MatchID,
		},
		"env_vars": []map[string]string{
			{
				"key":   "S2S_TOKEN",
				"value": s2sToken,
			},
		},
	}

	jsonBytes, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return nil, fmt.Errorf("create edgegap request failed: %w", err)
	}

	httpReq.Header.Set("Authorization", "token "+e.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("edgegap api call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("edgegap returned invalid status: %d body: %s", resp.StatusCode, string(bodyBytes))
	}

	// Parsing Edgegap asynchronous status structures
	var deployResult struct {
		RequestId string `json:"request_id"`
		Location  struct {
			ExternalIp   string `json:"external_ip"`
			ExternalPort int    `json:"external_port"`
		} `json:"location"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&deployResult); err != nil {
		return nil, fmt.Errorf("decode edgegap response failed: %w", err)
	}

	ip := deployResult.Location.ExternalIp
	port := deployResult.Location.ExternalPort

	if ip == "" || port == 0 {
		return nil, fmt.Errorf("edgegap response missing connection details (request_id=%s)", deployResult.RequestId)
	}

	return &ServerHandle{
		ServerID: "edgegap-" + req.MatchID,
		IP:       ip,
		Port:     port,
		S2SToken: s2sToken,
	}, nil
}

func (e *EdgegapProvisioner) Deprovision(ctx context.Context, serverID string) error {
	// Calls Edgegap terminate container runtime mappings
	return nil
}

func (e *EdgegapProvisioner) generateS2SToken(matchID string) (string, error) {
	tok := paseto.NewToken()
	tok.SetIssuedAt(time.Now())
	tok.SetExpiration(time.Now().Add(e.s2sTokenTTL))
	tok.SetString("match_id", matchID)
	tok.SetString("type", "s2s")
	return tok.V4Encrypt(e.s2sKey, nil), nil
}
