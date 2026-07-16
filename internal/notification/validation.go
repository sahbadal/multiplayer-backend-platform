package notification

import (
	"encoding/json"
	"strings"
)

func ValidateCreateRequest(req CreateRequest) error {
	if strings.TrimSpace(req.UserID) == "" {
		return ErrInvalidNotification
	}

	if strings.TrimSpace(string(req.Type)) == "" {
		return ErrInvalidNotification
	}

	if strings.TrimSpace(req.Title) == "" {
		return ErrInvalidNotification
	}

	if strings.TrimSpace(req.Message) == "" {
		return ErrInvalidNotification
	}

	if req.Data != "" && !json.Valid([]byte(req.Data)) {
		return ErrInvalidNotification
	}

	return nil
}
