package matchmaker

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrActiveGameServerNotFound = errors.New("active game server not found")

type ActiveGameServer struct {
	MatchID   string    `json:"matchId"`
	ServerID  string    `json:"serverId"`
	Provider  string    `json:"provider"`
	IP        string    `json:"ip"`
	Port      int       `json:"port"`
	Mode      string    `json:"mode"`
	Region    string    `json:"region"`
	Players   []string  `json:"players"`
	CreatedAt time.Time `json:"createdAt"`
}

func NewActiveGameServer(
	matchID string,
	mode string,
	region string,
	players []string,
	handle *ServerHandle,
) (*ActiveGameServer, error) {
	if strings.TrimSpace(matchID) == "" {
		return nil, fmt.Errorf("match id is required")
	}

	if handle == nil {
		return nil, fmt.Errorf("server handle is required")
	}

	if err := handle.Validate(); err != nil {
		return nil, fmt.Errorf("validate server handle: %w", err)
	}

	return &ActiveGameServer{
		MatchID:   matchID,
		ServerID:  handle.ServerID,
		Provider:  handle.Provider,
		IP:        handle.IP,
		Port:      handle.Port,
		Mode:      mode,
		Region:    region,
		Players:   append([]string(nil), players...),
		CreatedAt: time.Now().UTC(),
	}, nil
}

func (s *ActiveGameServer) Marshal() ([]byte, error) {
	if s == nil {
		return nil, fmt.Errorf("active game server is required")
	}

	return json.Marshal(s)
}

func ParseActiveGameServer(data string) (*ActiveGameServer, error) {
	if strings.TrimSpace(data) == "" {
		return nil, fmt.Errorf("active game server data is required")
	}

	var server ActiveGameServer

	if err := json.Unmarshal([]byte(data), &server); err != nil {
		return nil, fmt.Errorf("decode active game server: %w", err)
	}

	if strings.TrimSpace(server.MatchID) == "" {
		return nil, fmt.Errorf("active game server match id is required")
	}

	if strings.TrimSpace(server.ServerID) == "" {
		return nil, fmt.Errorf("active game server server id is required")
	}

	return &server, nil
}
