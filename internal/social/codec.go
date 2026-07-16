package social

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/internal/notification"
	pb "github.com/sahbadal/multiplayer-backend-platform/pb/social"
	"google.golang.org/protobuf/proto"
)

// EncodeOutgoing serializes OutgoingMessage to wire bytes
func EncodeOutgoing(msg OutgoingMessage, jsonMode bool) ([]byte, error) {
	if jsonMode {
		return json.Marshal(msg)
	}
	return encodeProto(msg)
}

// DecodeIncoming parses wire bytes → IncomingMessage
func DecodeIncoming(data []byte, jsonMode bool) (IncomingMessage, error) {
	if jsonMode {
		var msg IncomingMessage
		err := json.Unmarshal(data, &msg)
		return msg, err
	}
	return decodeProto(data)
}

func encodeProto(msg OutgoingMessage) ([]byte, error) {
	pbMsg := &pb.ServerMessage{
		Ts: msg.Timestamp,
	}

	var pbType pb.MessageType
	var ok bool

	for k, v := range protoTypeToString {
		if v == msg.Type {
			pbType = k
			ok = true
			break
		}
	}
	if !ok {
		// Fallback for client messages routed back
		pbType, ok = stringToProtoType[msg.Type]
	}
	if !ok {
		return nil, fmt.Errorf("unknown event type: %s", msg.Type)
	}
	pbMsg.Type = pbType

	if err := setServerPayload(pbMsg, msg.Type, msg.Payload); err != nil {
		return nil, err
	}

	return proto.Marshal(pbMsg)
}

func decodeProto(data []byte) (IncomingMessage, error) {
	var pbMsg pb.ClientMessage
	if err := proto.Unmarshal(data, &pbMsg); err != nil {
		return IncomingMessage{}, fmt.Errorf("proto unmarshal: %w", err)
	}

	eventStr, ok := protoTypeToString[pbMsg.Type]
	if !ok {
		for str, pt := range stringToProtoType {
			if pt == pbMsg.Type {
				eventStr = str
				ok = true
				break
			}
		}
	}
	if !ok {
		return IncomingMessage{}, fmt.Errorf("unknown proto type: %v", pbMsg.Type)
	}

	payloadBytes, err := extractClientPayload(&pbMsg)
	if err != nil {
		return IncomingMessage{}, err
	}

	return IncomingMessage{
		Type:    eventStr,
		Payload: payloadBytes,
	}, nil
}

// Payload helpers to convert between proto oneof and JSON payloads
func extractClientPayload(pbMsg *pb.ClientMessage) (json.RawMessage, error) {
	switch p := pbMsg.Payload.(type) {
	case *pb.ClientMessage_FriendRequest:
		return json.Marshal(map[string]string{"toUserId": p.FriendRequest.ToUserId})
	case *pb.ClientMessage_FriendAccept:
		return json.Marshal(map[string]string{"fromUserId": p.FriendAccept.FromUserId})
	case *pb.ClientMessage_FriendDecline:
		return json.Marshal(map[string]string{"fromUserId": p.FriendDecline.FromUserId})
	case *pb.ClientMessage_PartyInvite:
		return json.Marshal(map[string]string{"toUserId": p.PartyInvite.ToUserId})
	case *pb.ClientMessage_PartyJoin:
		return json.Marshal(map[string]string{"partyId": p.PartyJoin.PartyId})
	case *pb.ClientMessage_PartyLeave:
		return json.Marshal(map[string]string{"partyId": p.PartyLeave.PartyId})
	case *pb.ClientMessage_PartyDisband:
		return json.Marshal(map[string]string{"partyId": p.PartyDisband.PartyId})
	case *pb.ClientMessage_PartyDecline:
		return json.Marshal(map[string]string{"partyId": p.PartyDecline.PartyId})
	case *pb.ClientMessage_PartyChat:
		return json.Marshal(map[string]string{"message": p.PartyChat.Message})
	case *pb.ClientMessage_DirectChat:
		return json.Marshal(map[string]string{"targetUserId": p.DirectChat.TargetUserId, "message": p.DirectChat.Message})
	case *pb.ClientMessage_MatchAccept:
		return json.Marshal(map[string]string{"matchToken": p.MatchAccept.MatchToken})
	case *pb.ClientMessage_NotificationList:
		return json.Marshal(NotificationListPayload{
			UnreadOnly: p.NotificationList.UnreadOnly,
			Limit:      int(p.NotificationList.Limit),
			Offset:     int(p.NotificationList.Offset),
		})

	case *pb.ClientMessage_NotificationMarkRead:
		return json.Marshal(NotificationMarkReadPayload{
			NotificationID: p.NotificationMarkRead.NotificationId,
		})
	case nil:
		return nil, nil
	default:
		return nil, fmt.Errorf("unknown payload type")
	}
}

func setServerPayload(pbMsg *pb.ServerMessage, eventType string, payload any) error {
	if payload == nil {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	switch eventType {
	case EventFriendOnline:
		var e FriendOnlineEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_FriendOnline{FriendOnline: &pb.FriendOnlineEvent{UserId: e.UserID}}
	case EventFriendOffline:
		var e FriendOfflineEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_FriendOffline{FriendOffline: &pb.FriendOfflineEvent{UserId: e.UserID}}
	case EventFriendRequestRecv:
		var e FriendRequestReceivedEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_FriendRequestRecv{FriendRequestRecv: &pb.FriendRequestReceivedEvent{FromUserId: e.FromUserID}}
	case EventFriendAccepted:
		var e FriendAcceptedEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_FriendAccepted{FriendAccepted: &pb.FriendAcceptedEvent{ByUserId: e.ByUserID}}
	case EventPartyInviteRecv:
		var e PartyInviteReceivedEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_PartyInviteRecv{PartyInviteRecv: &pb.PartyInviteReceivedEvent{PartyId: e.PartyID, FromUserId: e.FromUserID}}
	case EventPartyJoined:
		var e PartyJoinedEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_PartyJoined{PartyJoined: &pb.PartyJoinedEvent{PartyId: e.PartyID, Members: e.Members}}
	case EventPartyMemberLeft:
		var e PartyMemberLeftEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_PartyMemberLeft{PartyMemberLeft: &pb.PartyMemberLeftEvent{PartyId: e.PartyID, UserId: e.UserID}}
	case EventPartyDisbanded:
		var e PartyDisbandedEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_PartyDisbanded{PartyDisbanded: &pb.PartyDisbandedEvent{PartyId: e.PartyID}}
	case EventPartyDeclined:
		var e PartyDeclinedEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_PartyDeclined{PartyDeclined: &pb.PartyDeclinedEvent{PartyId: e.PartyID, ByUserId: e.ByUserID}}
	case EventPartyLeaderChanged:
		var e PartyLeaderChangedEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_PartyLeaderChanged{PartyLeaderChanged: &pb.PartyLeaderChangedEvent{PartyId: e.PartyID, NewLeaderId: e.NewLeaderID}}
	case EventPartyChatRecv:
		var e PartyChatReceivedEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_PartyChatRecv{PartyChatRecv: &pb.PartyChatReceivedEvent{SenderId: e.SenderID, Message: e.Message, Ts: e.Timestamp}}
	case EventDirectChatRecv:
		var e DirectChatReceivedEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_DirectChatRecv{DirectChatRecv: &pb.DirectChatReceivedEvent{SenderId: e.SenderID, Message: e.Message, Ts: e.Timestamp}}
	case EventMatchReadyCheck:
		var e MatchReadyCheckEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_MatchReadyCheck{MatchReadyCheck: &pb.MatchReadyCheckEvent{MatchToken: e.MatchToken, TimeoutSec: int32(e.TimeoutSec)}}
	case EventPartyStateUpd:
		var e PartyStateUpdatedEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_PartyStateUpdated{PartyStateUpdated: &pb.PartyStateUpdatedEvent{PartyId: e.PartyID, ActivityState: e.ActivityState}}
	case EventSessionResumed:
		var e SessionResumedEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_SessionResumed{
			SessionResumed: &pb.SessionResumedEvent{
				UserId:       e.UserID,
				ConnectionId: e.ConnectionID,
				Status:       e.Status,
				PartyId:      e.PartyID,
			},
		}
	case EventPresenceStatusUpdated:
		var e PresenceStatusUpdatedEvent
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_PresenceStatusUpdated{
			PresenceStatusUpdated: &pb.PresenceStatusUpdatedEvent{
				UserId: e.UserID,
				Status: e.Status,
			},
		}

	case EventError:
		var e map[string]string
		json.Unmarshal(raw, &e)
		pbMsg.Payload = &pb.ServerMessage_Error{Error: &pb.ErrorEvent{Message: e["message"]}}

	case EventNotificationCreated:
		var item notification.Notification
		if err := json.Unmarshal(raw, &item); err != nil {
			return err
		}

		pbMsg.Payload = &pb.ServerMessage_NotificationCreated{
			NotificationCreated: toProtoNotification(item),
		}

	case EventNotificationListResult:
		var event NotificationListResultEvent
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}

		items := make([]*pb.NotificationEvent, 0, len(event.Items))
		for _, item := range event.Items {
			items = append(items, toProtoNotification(item))
		}

		pbMsg.Payload = &pb.ServerMessage_NotificationListResult{
			NotificationListResult: &pb.NotificationListResultEvent{
				Items: items,
			},
		}

	case EventNotificationUnreadResult:
		var event NotificationUnreadResultEvent
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}

		pbMsg.Payload = &pb.ServerMessage_NotificationUnreadResult{
			NotificationUnreadResult: &pb.NotificationUnreadResultEvent{
				Count: event.Count,
			},
		}

	case EventNotificationMarkedRead:
		var item notification.Notification
		if err := json.Unmarshal(raw, &item); err != nil {
			return err
		}

		pbMsg.Payload = &pb.ServerMessage_NotificationMarkedRead{
			NotificationMarkedRead: toProtoNotification(item),
		}

	case EventNotificationAllMarkedRead:
		var event NotificationAllReadResultEvent
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}

		pbMsg.Payload = &pb.ServerMessage_NotificationAllMarkedRead{
			NotificationAllMarkedRead: &pb.NotificationAllReadResultEvent{
				UpdatedCount: event.UpdatedCount,
			},
		}
	}

	return nil
}

// NewOutgoing — timestamp auto-set
func NewOutgoingWithTime(eventType string, payload any) OutgoingMessage {
	return OutgoingMessage{
		Type:      eventType,
		Payload:   payload,
		Timestamp: time.Now().UnixMilli(),
	}
}

func toProtoNotification(
	item notification.Notification,
) *pb.NotificationEvent {
	result := &pb.NotificationEvent{
		Id:        item.ID,
		UserId:    item.UserID,
		Type:      string(item.Type),
		Title:     item.Title,
		Message:   item.Message,
		DataJson:  string(item.Data),
		IsRead:    item.IsRead,
		CreatedAt: item.CreatedAt.UnixMilli(),
	}

	if item.SourceID != nil {
		result.SourceId = *item.SourceID
	}

	if item.ReadAt != nil {
		result.ReadAt = item.ReadAt.UnixMilli()
	}

	return result
}
