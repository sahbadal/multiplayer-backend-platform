package profile

import (
	"context"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/profile"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GRPCServer implements pb.MetaServiceServer
type GRPCServer struct {
	pb.UnimplementedProfileServiceServer
	svc ProfileManager
}

func NewGRPCServer(svc ProfileManager) *GRPCServer {
	return &GRPCServer{svc: svc}
}

func (g *GRPCServer) GetInitState(ctx context.Context, req *pb.GetInitStateRequest) (*pb.InitStateResponse, error) {
	userID, err := middleware.GetUserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}

	// Load the initialization state for the user
	payload, err := g.svc.LoadInitState(ctx, userID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to load: %v", err)
	}

	return ToProtoInitState(payload), nil
}

func (g *GRPCServer) GetMatchmakingStats(ctx context.Context, req *pb.GetMatchmakingStatsRequest) (*pb.MatchmakingStats, error) {
	userID, err := middleware.GetUserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}

	stats, err := g.svc.GetMatchmakingStats(ctx, userID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to load matchmaking stats: %v", err)
	}

	return &pb.MatchmakingStats{
		UserId:    userID,
		CasualMmr: stats.CasualMMR,
		RankedMmr: stats.RankedMMR,
	}, nil
}
