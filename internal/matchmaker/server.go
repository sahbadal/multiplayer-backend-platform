package matchmaker

import (
	"context"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/matchmaker"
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
