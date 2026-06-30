package social

import (
	"context"
	"fmt"
	"time"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
	pb "github.com/sahbadal/multiplayer-backend-platform/pb/profile"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

type ProfileClient struct {
	conn    *grpc.ClientConn
	client  pb.ProfileServiceClient
	timeout time.Duration
}

func NewProfileClient(cfg *config.Config) (*ProfileClient, error) {
	conn, err := grpc.NewClient(
		cfg.ProfileGRPCAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("connect profile grpc: %w", err)
	}

	return &ProfileClient{
		conn:    conn,
		client:  pb.NewProfileServiceClient(conn),
		timeout: 3 * time.Second,
	}, nil
}

func (p *ProfileClient) GetMatchmakingStats(ctx context.Context, accessToken string) (*pb.MatchmakingStats, error) {
	callCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	callCtx = metadata.AppendToOutgoingContext(
		callCtx,
		"authorization",
		"Bearer "+accessToken,
	)

	return p.client.GetMatchmakingStats(callCtx, &pb.GetMatchmakingStatsRequest{})
}

func (p *ProfileClient) Close() error {
	return p.conn.Close()
}
