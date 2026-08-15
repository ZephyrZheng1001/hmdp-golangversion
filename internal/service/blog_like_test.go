package service

import (
	"context"
	"testing"

	"gin_study/internal/config"

	"github.com/go-redis/redis/v8"
)

// likeScript 与 BlogService.Like 中的 Lua 脚本保持一致。
const likeScript = `
if redis.call("zscore", KEYS[1], ARGV[1]) then
	redis.call("zrem", KEYS[1], ARGV[1])
else
	redis.call("zadd", KEYS[1], ARGV[2], ARGV[1])
end
return redis.call("zcard", KEYS[1])
`

// TestLikeScriptToggle 集成测试：验证点赞切换 Lua 脚本在真实 Redis 上的行为。
// Redis 不可用时自动跳过。
func TestLikeScriptToggle(t *testing.T) {
	cfg := config.Load()
	rdb := redis.NewClient(cfg.RedisOptions())
	defer rdb.Close()

	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("Redis 不可用，跳过集成测试: %v", err)
	}

	key := "blog:liked:test:verify"
	rdb.Del(ctx, key)

	// 第一次：未点赞 → 点赞，返回人数 1
	n1, err := rdb.Eval(ctx, likeScript, []string{key}, "user1", 1700000000000).Int64()
	if err != nil {
		t.Fatalf("首次点赞执行失败: %v", err)
	}
	if n1 != 1 {
		t.Fatalf("首次点赞后人数 = %d, 期望 1", n1)
	}

	// 第二次：已点赞 → 取消点赞，返回人数 0
	n2, err := rdb.Eval(ctx, likeScript, []string{key}, "user1", 1700000000000).Int64()
	if err != nil {
		t.Fatalf("取消点赞执行失败: %v", err)
	}
	if n2 != 0 {
		t.Fatalf("取消点赞后人数 = %d, 期望 0", n2)
	}

	rdb.Del(ctx, key)
}
