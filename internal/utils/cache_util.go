package utils

import (
	"context"
	"encoding/json"
	"time"

	"github.com/go-redis/redis/v8"
)

var _ = redis.Nil // ensure import

// CacheUtil 基于 Redis 的缓存工具类，封装了逻辑过期、互斥锁、基础 KV 等常用操作。
type CacheUtil struct {
	client *redis.Client
}

func NewCacheUtil(client *redis.Client) *CacheUtil {
	return &CacheUtil{client: client}
}

// Client 返回底层 redis.Client，供需要直接操作 Redis 的场景使用（如布隆过滤器等）。
func (c *CacheUtil) Client() *redis.Client {
	return c.client
}

// ============================ 基础 KV 操作 ============================

// Set 写入字符串缓存并设置物理 TTL。
func (c *CacheUtil) Set(ctx context.Context, key string, value string, ttl time.Duration) error {
	return c.client.Set(ctx, key, value, ttl).Err()
}

// SetJSON 将对象序列化为 JSON 后写入缓存，并设置物理 TTL。
func (c *CacheUtil) SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, key, string(data), ttl).Err()
}

// Get 读取字符串缓存，若 key 不存在返回空字符串。
func (c *CacheUtil) Get(ctx context.Context, key string) (string, error) {
	val, err := c.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return "", nil
	}
	return val, err
}

// GetJSON 读取 JSON 缓存并反序列化到目标对象，若 key 不存在返回 false。
func (c *CacheUtil) GetJSON(ctx context.Context, key string, dest any) (bool, error) {
	val, err := c.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal([]byte(val), dest); err != nil {
		return false, err
	}
	return true, nil
}

// Del 删除一个或多个 key。
func (c *CacheUtil) Del(ctx context.Context, keys ...string) error {
	return c.client.Del(ctx, keys...).Err()
}

// Exists 判断 key 是否存在。
func (c *CacheUtil) Exists(ctx context.Context, key string) (bool, error) {
	n, err := c.client.Exists(ctx, key).Result()
	return n > 0, err
}

// Expire 设置 key 的过期时间。
func (c *CacheUtil) Expire(ctx context.Context, key string, ttl time.Duration) error {
	return c.client.Expire(ctx, key, ttl).Err()
}

// ============================ 互斥锁 ============================

// TryLock 尝试获取分布式锁。成功返回 true，失败返回 false。
func (c *CacheUtil) TryLock(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	return c.client.SetNX(ctx, key, "1", ttl).Result()
}

// Unlock 释放分布式锁。
func (c *CacheUtil) Unlock(ctx context.Context, key string) error {
	return c.client.Del(ctx, key).Err()
}

// ============================ 逻辑过期缓存 ============================

// SetWithLogicalExpire 以逻辑过期方式写入缓存。
// 数据会被包装为 RedisData{ExpireTime, Data} 格式，不设置物理 TTL。
func (c *CacheUtil) SetWithLogicalExpire(ctx context.Context, key string, data any, logicalTTL time.Duration) error {
	rd := RedisData{
		ExpireTime: time.Now().Add(logicalTTL),
		Data:       data,
	}
	jsonData, err := json.Marshal(rd)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, key, string(jsonData), 0).Err()
}

// GetWithLogicalExpire 读取逻辑过期缓存。
// 返回: 反序列化后的数据、是否命中缓存、错误。
// 若缓存命中但逻辑过期，会自动异步刷新（需要传入 loader 函数）。
// 若未命中，返回 nil, false, nil。
func (c *CacheUtil) GetWithLogicalExpire(
	ctx context.Context,
	key string,
	dest any,
	lockKey string,
	lockTTL time.Duration,
	logicalTTL time.Duration,
	loader func(ctx context.Context) (any, error),
) (bool, error) {
	// 1. 查询缓存
	cacheData, err := c.client.Get(ctx, key).Result()
	if err == redis.Nil || len(cacheData) == 0 {
		return false, nil // 缓存未命中
	}
	if err != nil {
		return false, err
	}

	// 2. 反序列化 RedisData
	var rd RedisData
	if err := json.Unmarshal([]byte(cacheData), &rd); err != nil {
		return false, err
	}

	// 3. 从 RedisData.Data 中提取目标对象（any → JSON → dest）
	dataBytes, err := json.Marshal(rd.Data)
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(dataBytes, dest); err != nil {
		return false, err
	}

	// 4. 判断是否逻辑过期
	if time.Now().Before(rd.ExpireTime) {
		return true, nil // 未过期，直接返回
	}

	// 5. 逻辑过期，尝试获取互斥锁进行异步刷新
	locked, err := c.TryLock(ctx, lockKey, lockTTL)
	if err != nil {
		// 获取锁失败也返回旧数据
		return true, nil
	}
	if locked {
		// 获取锁成功，异步刷新
		go func() {
			bgCtx := context.Background()
			newData, err := loader(bgCtx)
			if err != nil {
				return
			}
			_ = c.SetWithLogicalExpire(bgCtx, key, newData, logicalTTL)
			_ = c.Unlock(bgCtx, lockKey)
		}()
	}

	return true, nil // 返回旧数据
}

// ============================ Hash 操作 ============================

// HMSet 批量写入 Hash 字段。
func (c *CacheUtil) HMSet(ctx context.Context, key string, values map[string]any) error {
	return c.client.HMSet(ctx, key, values).Err()
}

// HGetAll 获取 Hash 所有字段。
func (c *CacheUtil) HGetAll(ctx context.Context, key string) (map[string]string, error) {
	return c.client.HGetAll(ctx, key).Result()
}

// ============================ ZSet 操作 ============================

// ZAdd 添加元素到有序集合，score 用于排序。
func (c *CacheUtil) ZAdd(ctx context.Context, key string, member string, score float64) error {
	return c.client.ZAdd(ctx, key, &redis.Z{Score: score, Member: member}).Err()
}

// ZRem 从有序集合中移除元素。
func (c *CacheUtil) ZRem(ctx context.Context, key string, member string) error {
	return c.client.ZRem(ctx, key, member).Err()
}

// ZScore 获取元素的 score，返回 nil 表示不存在。
func (c *CacheUtil) ZScore(ctx context.Context, key string, member string) (float64, error) {
	score, err := c.client.ZScore(ctx, key, member).Result()
	if err == redis.Nil {
		return 0, nil
	}
	return score, err
}

// ZRevRangeWithScores 按 score 从高到低获取指定区间的元素。
func (c *CacheUtil) ZRevRangeWithScores(ctx context.Context, key string, start, stop int64) ([]redis.Z, error) {
	return c.client.ZRevRangeWithScores(ctx, key, start, stop).Result()
}

// ============================ Bitmap 操作 ============================

// SetBit 设置位图中指定位的值。
func (c *CacheUtil) SetBit(ctx context.Context, key string, offset int64, value int) error {
	return c.client.SetBit(ctx, key, offset, value).Err()
}

// BitField 执行 BITFIELD 命令，返回各子命令的结果。
func (c *CacheUtil) BitField(ctx context.Context, key string, args ...interface{}) ([]int64, error) {
	return c.client.BitField(ctx, key, args...).Result()
}
