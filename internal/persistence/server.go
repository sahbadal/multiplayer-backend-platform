package persistence

import (
	"context"
	"log/slog"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/persistence"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedPersistenceServiceServer
	publisher MatchResultPublisher
}

func NewServer(publisher MatchResultPublisher) *Server {
	return &Server{
		publisher: publisher,
	}
}

func (s *Server) SubmitMatchResult(ctx context.Context, req *pb.MatchResultRequest) (*pb.MatchResultResponse, error) {
	if err := ValidateMatchResult(req); err != nil {
		slog.WarnContext(ctx, "invalid match result payload",
			"matchID", req.GetMatchId(),
			"err", err,
		)
		return nil, status.Errorf(codes.InvalidArgument, "invalid match result: %v", err)
	}

	if err := s.publisher.PublishMatchResult(ctx, req); err != nil {
		slog.ErrorContext(ctx, "failed to publish match result",
			"matchID", req.MatchId,
			"err", err,
		)
		return nil, status.Errorf(codes.Internal, "failed to publish match result: %v", err)
	}

	return &pb.MatchResultResponse{
		Accepted: true,
		MatchId:  req.MatchId,
	}, nil
}
