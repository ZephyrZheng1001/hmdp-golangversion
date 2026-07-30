package utils

import "time"

// RedisData wraps cached data with its logical expiration time.
type RedisData struct {
	ExpireTime time.Time `json:"expireTime"`
	Data       any       `json:"data"`
}
