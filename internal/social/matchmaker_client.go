package social

import (
	"context"
	"fmt"
	"time"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
	pb "github.com/sahbadal/multiplayer-backend-platform/pb/matchmaker"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type MatchmakerClient struct {
	conn    *grpc.ClientConn
	client  pb.MatchmakerServiceClient
	timeout time.Duration
}

func NewMatchmakerClient(cfg *config.Config) (*MatchmakerClient, error) {
	addr := cfg.MatchmakerGRPCAddr

	conn, err := grpc.NewClient(
		addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("connect matchmaker: %w", err)
	}

	return &MatchmakerClient{
		conn:    conn,
		client:  pb.NewMatchmakerServiceClient(conn),
		timeout: 3 * time.Second,
	}, nil
}

func (m *MatchmakerClient) JoinQueue(ctx context.Context, userID, mode, region string, skillRating float64, partyID string, partyMemberIDs []string) (bool, int64, string, error) {
	callCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()

	res, err := m.client.JoinQueue(callCtx, &pb.JoinQueueRequest{
		UserId:         userID,
		Mode:           mode,
		Region:         region,
		SkillRating:    skillRating,
		PartyId:        partyID,
		PartyMemberIds: partyMemberIDs,
	})
	if err != nil {
		return false, 0, "", err
	}

	return res.AlreadyQueued, res.QueueSize, res.Region, nil
}

func (m *MatchmakerClient) LeaveQueue(ctx context.Context, userID, mode, region string, partyID string, partyMemberIDs []string) error {
	callCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()

	_, err := m.client.LeaveQueue(callCtx, &pb.LeaveQueueRequest{
		UserId:         userID,
		Mode:           mode,
		Region:         region,
		PartyId:        partyID,
		PartyMemberIds: partyMemberIDs,
	})
	return err
}

func (m *MatchmakerClient) LeaveAllQueues(ctx context.Context, userID string) error {
	callCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()

	_, err := m.client.LeaveAllQueues(callCtx, &pb.LeaveAllQueuesRequest{
		UserId: userID,
	})
	return err
}

func (m *MatchmakerClient) Close() error {
	return m.conn.Close()
}
