package profile

import (
	"strings"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/profile"
)

func ToProtoInitState(payload *InitStateResponse) *pb.InitStateResponse {
	profile := &pb.PlayerProfile{
		UserId:     payload.Profile.UserID,
		Username:   payload.Profile.Username,
		AvatarData: string(payload.Profile.AvatarData),
		Level:      int32(payload.Profile.Level),
		Xp:         payload.Profile.XP,
		Coins:      payload.Profile.Coins,
		Gems:       int32(payload.Profile.Gems),
		Reputation: int32(payload.Profile.Reputation),
		FirstName:  payload.Profile.FirstName,
		LastName:   payload.Profile.LastName,
		CreatedAt:  payload.Profile.CreatedAt.Unix(),
		UpdatedAt:  payload.Profile.UpdatedAt.Unix(),
	}

	if payload.Profile.LastLoginAt != nil {
		profile.LastLoginAt = payload.Profile.LastLoginAt.Unix()
	}

	stats := &pb.PlayerStats{
		QuestsDone:    int32(payload.Stats.QuestsDone),
		DistanceKm:    payload.Stats.DistanceKM,
		PartiesJoined: int32(payload.Stats.PartiesJoined),
		PlacesVisited: int32(payload.Stats.PlacesVisited),
		PlaytimeMins:  payload.Stats.PlaytimeMins,
		LastLocation:  string(payload.Stats.LastLocation),
		UpdatedAt:     payload.Stats.UpdatedAt.Unix(),
		CasualMmr:     payload.Stats.CasualMMR,
		RankedMmr:     payload.Stats.RankedMMR,
	}

	inventory := make([]*pb.InventoryItem, len(payload.Inventory))
	for i, item := range payload.Inventory {
		inventory[i] = ToProtoInventoryItem(item)
	}

	friends := make([]*pb.Friend, len(payload.Friends))
	for i, f := range payload.Friends {
		friends[i] = &pb.Friend{
			FriendId: f.FriendID,
			Username: f.Username,
			Status:   pb.FriendStatus(pb.FriendStatus_value[strings.ToUpper(f.Status)]),
		}
	}

	return &pb.InitStateResponse{
		Profile:   profile,
		Stats:     stats,
		Inventory: inventory,
		Friends:   friends,
	}
}

func ToProtoInventoryItem(item InventoryItem) *pb.InventoryItem {
	return &pb.InventoryItem{
		Id:         item.ID,
		ItemId:     item.ItemID,
		ItemType:   item.ItemType,
		Metadata:   string(item.Metadata),
		Quantity:   int32(item.Quantity),
		IsEquipped: item.IsEquipped,
	}
}
