package matchmaker

import (
	"context"
	"errors"
	"log/slog"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/matchmaker"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GRPCServer struct {
	pb.UnimplementedMatchmakerServiceServer
	svc           *MatchmakingService
	defaultRegion string
}

func NewGRPCServer(svc *MatchmakingService, defaultRegion string) *GRPCServer {
	return &GRPCServer{svc: svc, defaultRegion: defaultRegion}
}

func (g *GRPCServer) JoinQueue(ctx context.Context, req *pb.JoinQueueRequest) (*pb.JoinQueueResponse, error) {
	region := req.Region
	if region == "" {
		region = g.defaultRegion
	}
	alreadyQueued, size, err := g.svc.JoinQueue(ctx, req.UserId, req.Mode, region, req.SkillRating, req.PartyId, req.PartyMemberIds)
	if err != nil {
		return nil, err
	}
	return &pb.JoinQueueResponse{
		AlreadyQueued: alreadyQueued,
		QueueSize:     size,
	}, nil
}

func (g *GRPCServer) LeaveQueue(ctx context.Context, req *pb.LeaveQueueRequest) (*pb.LeaveQueueResponse, error) {
	region := req.Region
	if region == "" {
		region = g.defaultRegion
	}
	if err := g.svc.LeaveQueue(ctx, req.UserId, req.Mode, region, req.PartyId, req.PartyMemberIds); err != nil {
		return nil, err
	}
	return &pb.LeaveQueueResponse{
		Removed: true,
	}, nil
}

func (g *GRPCServer) LeaveAllQueues(ctx context.Context, req *pb.LeaveAllQueuesRequest) (*pb.LeaveAllQueuesResponse, error) {
	left := g.svc.LeaveAllQueues(ctx, req.UserId, g.defaultRegion)
	return &pb.LeaveAllQueuesResponse{
		QueuesLeft: int32(left),
	}, nil
}

func (g *GRPCServer) EndMatch(ctx context.Context, req *pb.EndMatchRequest) (*pb.EndMatchResponse, error) {
	tokenMatchID, ok := middleware.GetS2SMatchID(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "match_id missing from s2s token")
	}

	if tokenMatchID != req.MatchId {
		slog.WarnContext(ctx, "s2s match_id mismatch",
			"tokenMatchID", tokenMatchID,
			"payloadMatchID", req.MatchId,
		)
		return nil, status.Error(codes.PermissionDenied, "s2s token does not match payload match_id")
	}

	if err := g.svc.RemoveActiveGameServer(ctx, req.MatchId); err != nil {
		if errors.Is(err, ErrActiveGameServerNotFound) {
			slog.InfoContext(ctx, "end match: already removed", "matchID", req.MatchId)
			return &pb.EndMatchResponse{Removed: true}, nil
		}

		slog.ErrorContext(ctx, "failed to end match", "matchID", req.MatchId, "err", err)
		return nil, status.Errorf(codes.Internal, "failed to end match: %v", err)
	}

	return &pb.EndMatchResponse{Removed: true}, nil
}
