package notification

import (
	"errors"
	"testing"
)

func TestValidateCreateRequest(t *testing.T) {
	tests := []struct {
		name    string
		req     CreateRequest
		wantErr bool
	}{
		{
			name: "valid notification",
			req: CreateRequest{
				UserID:   "user-1",
				Type:     TypePartyInvite,
				Title:    "Party Invite",
				Message:  "You received a party invite",
				Data:     `{"partyId":"party-1"}`,
				SourceID: "party-1",
			},
			wantErr: false,
		},
		{
			name: "valid empty data",
			req: CreateRequest{
				UserID:  "user-1",
				Type:    TypeSystem,
				Title:   "System Message",
				Message: "Server maintenance",
			},
			wantErr: false,
		},
		{
			name: "missing user id",
			req: CreateRequest{
				Type:    TypePartyInvite,
				Title:   "Party Invite",
				Message: "You received a party invite",
			},
			wantErr: true,
		},
		{
			name: "missing notification type",
			req: CreateRequest{
				UserID:  "user-1",
				Title:   "Party Invite",
				Message: "You received a party invite",
			},
			wantErr: true,
		},
		{
			name: "missing title",
			req: CreateRequest{
				UserID:  "user-1",
				Type:    TypePartyInvite,
				Message: "You received a party invite",
			},
			wantErr: true,
		},
		{
			name: "missing message",
			req: CreateRequest{
				UserID: "user-1",
				Type:   TypePartyInvite,
				Title:  "Party Invite",
			},
			wantErr: true,
		},
		{
			name: "invalid data json",
			req: CreateRequest{
				UserID:  "user-1",
				Type:    TypePartyInvite,
				Title:   "Party Invite",
				Message: "You received a party invite",
				Data:    `{bad-json}`,
			},
			wantErr: true,
		},
		{
			name: "whitespace fields rejected",
			req: CreateRequest{
				UserID:  " ",
				Type:    Type(" "),
				Title:   " ",
				Message: " ",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateCreateRequest(tt.req)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected validation error, got nil")
				}

				if !errors.Is(err, ErrInvalidNotification) {
					t.Fatalf(
						"expected ErrInvalidNotification, got %v",
						err,
					)
				}

				return
			}

			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}
