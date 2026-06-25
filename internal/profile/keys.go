package profile

import "fmt"

const (
	KeyPrefixProfile = "profile:%s"
)

func profileCacheKey(userID string) string {
	return fmt.Sprintf(KeyPrefixProfile, userID)
}
