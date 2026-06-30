package persistence

import (
	"context"
	"log/slog"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/persistence"
)

type MatchResultPublisher interface {
	PublishMatchResult(ctx context.Context, req *pb.MatchResultRequest) error
}

type LocalPublisher struct{}

func NewLocalPublisher() *LocalPublisher {
	return &LocalPublisher{}
}

func (p *LocalPublisher) PublishMatchResult(ctx context.Context, req *pb.MatchResultRequest) error {
	slog.InfoContext(ctx, "match result accepted by local publisher",
		"matchID", req.MatchId,
		"mode", req.Mode,
		"region", req.Region,
		"players", len(req.Players),
	)
	return nil
}
