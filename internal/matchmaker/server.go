package matchmaker

import (
	"context"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/matchmaker"
)

type GRPCServer struct {
	pb.UnimplementedMatchmakerServiceServer
	svc *MatchmakingService
}

func NewGRPCServer(svc *MatchmakingService) *GRPCServer {
	return &GRPCServer{svc: svc}
}

func (g *GRPCServer) JoinQueue(ctx context.Context, req *pb.JoinQueueRequest) (*pb.JoinQueueResponse, error) {
	alreadyQueued, size, err := g.svc.JoinQueue(ctx, req.UserId, req.Mode, req.SkillRating)
	if err != nil {
		return nil, err
	}
	return &pb.JoinQueueResponse{
		AlreadyQueued: alreadyQueued,
		QueueSize:     size,
	}, nil
}

func (g *GRPCServer) LeaveQueue(ctx context.Context, req *pb.LeaveQueueRequest) (*pb.LeaveQueueResponse, error) {
	if err := g.svc.LeaveQueue(ctx, req.UserId, req.Mode); err != nil {
		return nil, err
	}
	return &pb.LeaveQueueResponse{
		Removed: true,
	}, nil
}

func (g *GRPCServer) LeaveAllQueues(ctx context.Context, req *pb.LeaveAllQueuesRequest) (*pb.LeaveAllQueuesResponse, error) {
	left := g.svc.LeaveAllQueues(ctx, req.UserId)
	return &pb.LeaveAllQueuesResponse{
		QueuesLeft: int32(left),
	}, nil
}
