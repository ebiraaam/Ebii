package store

import "time"

func (u User) IsExpired() bool {
	return u.ExpiresAt != nil && !u.ExpiresAt.After(time.Now())
}
