package profile

import "errors"

var (
	ErrUsernameTaken        = errors.New("username already taken")
	ErrUsernameAlreadySet   = errors.New("username already set")
	ErrInvalidAvatar        = errors.New("invalid avatar data")
	ErrRewardAlreadyGranted = errors.New("reward already granted")
)
