package matchmaker

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/matchmaker"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// JoinTicketVerifier checks a player's join ticket. Implemented by
// middleware.S2STokenService.
type JoinTicketVerifier interface {
	VerifyJoinTicket(raw string) (matchID, userID string, err error)
}

// WithTicketVerifier enables the VerifyJoinTicket RPC.
func (g *GRPCServer) WithTicketVerifier(v JoinTicketVerifier) *GRPCServer {
	g.tickets = v
	return g
}

// VerifyJoinTicket lets a game server check a connecting player.
//
// The game server authenticates with its own S2S token (same as EndMatch), so
// it can only check tickets for its own match. A ticket is accepted when it is
// valid and unexpired, belongs to this match, the match is still active, and
// the player is on the match roster. Reconnecting with the same ticket works
// until it expires (JOIN_TICKET_TTL).
func (g *GRPCServer) VerifyJoinTicket(ctx context.Context, req *pb.VerifyJoinTicketRequest) (*pb.VerifyJoinTicketResponse, error) {
	if g.tickets == nil {
		return nil, status.Error(codes.Unimplemented, "join ticket verification is not configured")
	}

	serverMatchID, ok := middleware.GetS2SMatchID(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "match_id missing from s2s token")
	}

	if req.JoinTicket == "" {
		return nil, status.Error(codes.InvalidArgument, "join_ticket is required")
	}

	matchID, userID, err := g.tickets.VerifyJoinTicket(req.JoinTicket)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "invalid or expired join ticket")
	}

	if matchID != serverMatchID {
		slog.WarnContext(ctx, "join ticket for another match",
			"serverMatchID", serverMatchID, "ticketMatchID", matchID, "userID", userID)
		return nil, status.Error(codes.PermissionDenied, "join ticket is for another match")
	}

	server, err := g.svc.GetActiveGameServer(ctx, matchID)
	if err != nil {
		if errors.Is(err, ErrActiveGameServerNotFound) {
			return nil, status.Error(codes.FailedPrecondition, "match is not active")
		}
		slog.ErrorContext(ctx, "load active match for ticket check failed", "matchID", matchID, "err", err)
		return nil, status.Error(codes.Internal, "failed to check join ticket")
	}

	if !slices.Contains(server.Players, userID) {
		return nil, status.Error(codes.PermissionDenied, "player is not in this match")
	}

	return &pb.VerifyJoinTicketResponse{
		UserId:  userID,
		MatchId: matchID,
	}, nil
}
