package utils

import (
	"context"
	"time"

	"github.com/go-redis/redis/v8"
)

type RedisIdWorker struct {
	redis *redis.Client
}

func NewRedisIdWorker(rdb *redis.Client) *RedisIdWorker {
	return &RedisIdWorker{redis: rdb}
}

func (r *RedisIdWorker) NextID(ctx context.Context, keyPrefix string) int64 {
	// 1.生成时间戳
	timestamp := int64(time.Now().Sub(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)).Seconds())
	// 2.生成序列号
	date := time.Now().Format("2006:01:02")
	nextIdPrefix := "icr:" + keyPrefix + ":" + date
	count, _ := r.redis.Incr(ctx, nextIdPrefix).Result()
	// 3.拼接并返回
	return timestamp<<COUNTBIT | count
}
