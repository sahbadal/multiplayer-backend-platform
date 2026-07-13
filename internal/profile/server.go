package profile

import (
	"context"
	"errors"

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

func (g *GRPCServer) GetInventory(ctx context.Context, req *pb.GetInventoryRequest) (*pb.GetInventoryResponse, error) {
	userID, err := middleware.GetUserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}

	items, err := g.svc.GetInventory(
		ctx,
		userID,
		req.ItemType,
		req.EquippedOnly,
		int(req.Limit),
		int(req.Offset),
	)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to load inventory: %v", err)
	}

	res := &pb.GetInventoryResponse{
		Items: make([]*pb.InventoryItem, 0, len(items)),
	}

	for _, item := range items {
		res.Items = append(res.Items, ToProtoInventoryItem(item))
	}

	return res, nil
}

func (g *GRPCServer) EquipItem(ctx context.Context, req *pb.EquipItemRequest) (*pb.InventoryItem, error) {
	userID, err := middleware.GetUserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}

	if req.InventoryItemId == "" {
		return nil, status.Error(codes.InvalidArgument, "inventory_item_id is required")
	}

	item, err := g.svc.EquipItem(ctx, userID, req.InventoryItemId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to equip item: %v", err)
	}

	return ToProtoInventoryItem(*item), nil
}

func (g *GRPCServer) UnequipItem(ctx context.Context, req *pb.UnequipItemRequest) (*pb.InventoryItem, error) {
	userID, err := middleware.GetUserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}

	if req.InventoryItemId == "" {
		return nil, status.Error(codes.InvalidArgument, "inventory_item_id is required")
	}

	item, err := g.svc.UnequipItem(ctx, userID, req.InventoryItemId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to unequip item: %v", err)
	}

	return ToProtoInventoryItem(*item), nil
}

func (g *GRPCServer) UseItem(ctx context.Context, req *pb.UseItemRequest) (*pb.UseItemResponse, error) {
	userID, err := middleware.GetUserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}

	if req.InventoryItemId == "" {
		return nil, status.Error(codes.InvalidArgument, "inventory_item_id is required")
	}

	quantity := int(req.Quantity)
	if quantity <= 0 {
		quantity = 1
	}

	remaining, err := g.svc.UseItem(ctx, userID, req.InventoryItemId, quantity)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to use item: %v", err)
	}

	return &pb.UseItemResponse{
		Consumed:          remaining == 0,
		RemainingQuantity: int32(remaining),
	}, nil
}

func (g *GRPCServer) UpdateUsername(ctx context.Context, req *pb.UpdateUsernameRequest) (*pb.PlayerProfile, error) {
	userID, err := middleware.GetUserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}

	profile, err := g.svc.UpdateUsername(ctx, userID, req.Username)
	if err != nil {

		switch {

		case errors.Is(err, ErrUsernameTaken):
			return nil, status.Error(codes.AlreadyExists, err.Error())

		case errors.Is(err, ErrUsernameAlreadySet):
			return nil, status.Error(codes.FailedPrecondition, err.Error())

		default:
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
	}

	return ToProtoPlayerProfile(*profile), nil
}

func (g *GRPCServer) UpdateAvatarData(ctx context.Context, req *pb.UpdateAvatarDataRequest) (*pb.PlayerProfile, error) {
	userID, err := middleware.GetUserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}

	profile, err := g.svc.UpdateAvatarData(ctx, userID, req.AvatarData)
	if err != nil {

		switch {

		case errors.Is(err, ErrInvalidAvatar):
			return nil, status.Error(codes.InvalidArgument, err.Error())

		default:
			return nil, status.Error(codes.Internal, err.Error())
		}
	}

	return ToProtoPlayerProfile(*profile), nil
}

func (g *GRPCServer) GrantReward(ctx context.Context, req *pb.GrantRewardRequest) (*pb.GrantRewardResponse, error) {

	userID, err := middleware.GetUserID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}

	reward := GrantRewardRequest{
		XP:         req.Xp,
		Coins:      req.Coins,
		Gems:       int(req.Gems),
		Reputation: int(req.Reputation),
		Reason:     rewardReasonFromProto(req.Reason),
		SourceID:   req.SourceId,
		RewardData: req.RewardData,
	}

	for _, item := range req.Items {

		reward.Items = append(reward.Items, RewardItem{
			ItemID:   item.ItemId,
			ItemType: item.ItemType,
			Quantity: int(item.Quantity),
			Metadata: item.Metadata,
		})
	}

	res, err := g.svc.GrantReward(ctx, userID, reward)
	if err != nil {
		switch {
		case errors.Is(err, ErrRewardAlreadyGranted):
			return nil, status.Error(codes.AlreadyExists, err.Error())

		default:
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
	}

	return ToProtoGrantRewardResponse(res), nil
}
