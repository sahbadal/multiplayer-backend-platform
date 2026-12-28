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
	svc     *MatchmakingService
	tickets JoinTicketVerifier
	catalog *QueueCatalog
}

func NewGRPCServer(svc *MatchmakingService, catalog *QueueCatalog) *GRPCServer {
	return &GRPCServer{svc: svc, catalog: catalog}
}

func (g *GRPCServer) JoinQueue(ctx context.Context, req *pb.JoinQueueRequest) (*pb.JoinQueueResponse, error) {
	mode, region, err := g.catalog.Resolve(req.Mode, req.Region)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	alreadyQueued, size, err := g.svc.JoinQueue(ctx, req.UserId, mode, region, req.SkillRating, req.PartyId, req.PartyMemberIds)
	if err != nil {
		slog.ErrorContext(ctx, "join queue failed", "userID", req.UserId, "mode", mode, "region", region, "err", err)
		return nil, status.Error(codes.Internal, "failed to join queue")
	}

	return &pb.JoinQueueResponse{
		AlreadyQueued: alreadyQueued,
		QueueSize:     size,
		Region:        region,
	}, nil
}

func (g *GRPCServer) LeaveQueue(ctx context.Context, req *pb.LeaveQueueRequest) (*pb.LeaveQueueResponse, error) {
	mode, region, err := g.catalog.Resolve(req.Mode, req.Region)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if err := g.svc.LeaveQueue(ctx, req.UserId, mode, region, req.PartyId, req.PartyMemberIds); err != nil {
		slog.ErrorContext(ctx, "leave queue failed", "userID", req.UserId, "mode", mode, "region", region, "err", err)
		return nil, status.Error(codes.Internal, "failed to leave queue")
	}

	return &pb.LeaveQueueResponse{
		Removed: true,
	}, nil
}

// LeaveAllQueues removes the user from every configured (mode, region) queue.
func (g *GRPCServer) LeaveAllQueues(ctx context.Context, req *pb.LeaveAllQueuesRequest) (*pb.LeaveAllQueuesResponse, error) {
	left := g.svc.LeaveAllQueues(ctx, req.UserId, g.catalog.Modes(), g.catalog.Regions())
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
		return nil, status.Error(codes.Internal, "failed to end match")
	}

	return &pb.EndMatchResponse{Removed: true}, nil
}
