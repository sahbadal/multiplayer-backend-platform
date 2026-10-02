package persistence

import (
	"context"
	"errors"
	"log/slog"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/persistence"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedPersistenceServiceServer
	publisher MatchResultPublisher
	guard     MatchGuard
	limits    RewardLimits
}

func NewServer(publisher MatchResultPublisher, guard MatchGuard, limits RewardLimits) *Server {
	return &Server{
		publisher: publisher,
		guard:     guard,
		limits:    limits,
	}
}

func (s *Server) SubmitMatchResult(ctx context.Context, req *pb.MatchResultRequest) (*pb.MatchResultResponse, error) {
	tokenMatchID, ok := middleware.GetS2SMatchID(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "match_id missing from s2s token")
	}

	if tokenMatchID != req.GetMatchId() {
		slog.WarnContext(ctx, "s2s match_id mismatch",
			"tokenMatchID", tokenMatchID,
			"payloadMatchID", req.GetMatchId(),
		)
		return nil, status.Error(codes.PermissionDenied, "s2s token does not match payload match_id")
	}

	if err := ValidateMatchResult(req); err != nil {
		slog.WarnContext(ctx, "invalid match result payload", "matchID", req.GetMatchId(), "err", err)
		return nil, status.Errorf(codes.InvalidArgument, "invalid match result: %v", err)
	}

	if err := ValidateRewardLimits(req, s.limits); err != nil {
		slog.WarnContext(ctx, "match result exceeds reward limits", "matchID", req.MatchId, "err", err)
		return nil, status.Errorf(codes.InvalidArgument, "invalid match result: %v", err)
	}

	active, err := s.guard.GetActiveMatch(ctx, req.MatchId)
	if err != nil {
		if errors.Is(err, ErrMatchNotActive) {
			slog.WarnContext(ctx, "match result for inactive match", "matchID", req.MatchId)
			return nil, status.Error(codes.FailedPrecondition, "match is not active")
		}
		slog.ErrorContext(ctx, "failed to load active match", "matchID", req.MatchId, "err", err)
		return nil, status.Error(codes.Internal, "failed to verify match")
	}

	if err := ValidateRoster(req, active); err != nil {
		slog.WarnContext(ctx, "match result does not match roster", "matchID", req.MatchId, "err", err)
		return nil, status.Errorf(codes.PermissionDenied, "invalid match result: %v", err)
	}

	claimed, err := s.guard.ClaimResult(ctx, req.MatchId)
	if err != nil {
		slog.ErrorContext(ctx, "failed to claim match result", "matchID", req.MatchId, "err", err)
		return nil, status.Error(codes.Internal, "failed to record match result")
	}
	if !claimed {
		slog.WarnContext(ctx, "duplicate match result submission", "matchID", req.MatchId)
		return nil, status.Error(codes.AlreadyExists, "match result already submitted")
	}

	if err := s.publisher.PublishMatchResult(ctx, req); err != nil {
		slog.ErrorContext(ctx, "failed to publish match result", "matchID", req.MatchId, "err", err)

		if releaseErr := s.guard.ReleaseResult(ctx, req.MatchId); releaseErr != nil {
			slog.ErrorContext(ctx, "failed to release result claim", "matchID", req.MatchId, "err", releaseErr)
		}
		return nil, status.Error(codes.Internal, "failed to publish match result")
	}

	slog.InfoContext(ctx, "match result accepted", "matchID", req.MatchId, "players", len(req.Players))

	return &pb.MatchResultResponse{
		Accepted: true,
		MatchId:  req.MatchId,
	}, nil
}
