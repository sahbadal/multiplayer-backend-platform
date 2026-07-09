package profile

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

var usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_]{3,20}$`)

func ValidateUsername(username string) error {
	username = strings.TrimSpace(username)

	if username == "" {
		return errors.New("username is required")
	}

	if !usernameRegex.MatchString(username) {
		return errors.New("username must be 3-20 characters and contain only letters, numbers or underscore")
	}

	return nil
}

func ValidateAvatarData(raw string) error {
	raw = strings.TrimSpace(raw)

	if raw == "" {
		return errors.New("avatar_data is required")
	}

	if !json.Valid([]byte(raw)) {
		return ErrInvalidAvatar
	}

	return nil
}
