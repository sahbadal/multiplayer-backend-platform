package matchmaker

import "fmt"

type edgegapDeployRequest struct {
	Application            string                  `json:"application"`
	Version                string                  `json:"version"`
	RequireCachedLocations bool                    `json:"require_cached_locations"`
	Users                  []edgegapDeploymentUser `json:"users"`
	EnvironmentVariables   []edgegapEnvironmentVar `json:"environment_variables,omitempty"`
	Tags                   []string                `json:"tags,omitempty"`
}

type edgegapDeploymentUser struct {
	UserType string          `json:"user_type"`
	UserData edgegapUserData `json:"user_data"`
}

type edgegapUserData struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type edgegapEnvironmentVar struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	IsHidden bool   `json:"is_hidden"`
}

type edgegapDeployResponse struct {
	RequestID string `json:"request_id"`
}

type edgegapStatusResponse struct {
	RequestID     string                 `json:"request_id"`
	FQDN          string                 `json:"fqdn"`
	CurrentStatus string                 `json:"current_status"`
	Running       bool                   `json:"running"`
	Error         bool                   `json:"error"`
	ErrorDetail   string                 `json:"error_detail"`
	PublicIP      string                 `json:"public_ip"`
	Ports         map[string]edgegapPort `json:"ports"`
}

type edgegapPort struct {
	External int    `json:"external"`
	Internal int    `json:"internal"`
	Protocol string `json:"protocol"`
	Name     string `json:"name"`
	Link     string `json:"link"`
}

type edgegapAPIError struct {
	Operation  string
	StatusCode int
	Message    string
}

func (e *edgegapAPIError) Error() string {
	return fmt.Sprintf(
		"Edgegap %s returned status %d: %s",
		e.Operation,
		e.StatusCode,
		e.Message,
	)
}
