package profile

import (
	"strings"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/profile"
)

func ToProtoInitState(payload *InitStateResponse) *pb.InitStateResponse {
	profile := ToProtoPlayerProfile(payload.Profile.PlayerProfile)
	profile.FirstName = payload.Profile.FirstName
	profile.LastName = payload.Profile.LastName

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

func ToProtoPlayerProfile(profile PlayerProfile) *pb.PlayerProfile {
	p := &pb.PlayerProfile{
		UserId:     profile.UserID,
		Username:   profile.Username,
		AvatarData: string(profile.AvatarData),
		Level:      int32(profile.Level),
		Xp:         profile.XP,
		Coins:      profile.Coins,
		Gems:       int32(profile.Gems),
		Reputation: int32(profile.Reputation),
		CreatedAt:  profile.CreatedAt.Unix(),
		UpdatedAt:  profile.UpdatedAt.Unix(),
	}

	if profile.LastLoginAt != nil {
		p.LastLoginAt = profile.LastLoginAt.Unix()
	}

	return p
}

func ToProtoGrantRewardResponse(res *GrantRewardResponse) *pb.GrantRewardResponse {

	items := make([]*pb.InventoryItem, len(res.GrantedItems))

	for i, item := range res.GrantedItems {
		items[i] = ToProtoInventoryItem(item)
	}

	return &pb.GrantRewardResponse{
		Profile:       ToProtoPlayerProfile(res.Profile),
		GrantedItems:  items,
		Progression:   ToProtoProgressionState(res.Progression),
		LeveledUp:     res.LeveledUp,
		PreviousLevel: int32(res.PreviousLevel),
	}
}
func ToProtoProgressionState(state ProgressionState) *pb.ProgressionState {
	return &pb.ProgressionState{
		Level:              int32(state.Level),
		TotalXp:            state.TotalXP,
		CurrentLevelXp:     state.CurrentLevelXP,
		NextLevelXp:        state.NextLevelXP,
		ProgressXp:         state.ProgressXP,
		RequiredXp:         state.RequiredXP,
		ProgressPercentage: state.ProgressPercentage,
	}
}

func rewardReasonFromProto(reason pb.RewardReason) RewardReason {
	switch reason {
	case pb.RewardReason_REWARD_REASON_MISSION:
		return RewardReasonMission
	case pb.RewardReason_REWARD_REASON_MATCH:
		return RewardReasonMatch
	case pb.RewardReason_REWARD_REASON_DAILY_REWARD:
		return RewardReasonDailyReward
	case pb.RewardReason_REWARD_REASON_ACHIEVEMENT:
		return RewardReasonAchievement
	case pb.RewardReason_REWARD_REASON_ADMIN:
		return RewardReasonAdmin
	default:
		return ""
	}
}
