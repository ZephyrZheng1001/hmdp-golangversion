package utils

import (
	"context"
	"crypto/md5"
	"encoding/binary"
	"math"

	"github.com/go-redis/redis/v8"
)

type BloomFilter struct {
	redis   *redis.Client
	key     string
	hashNum int
	size    uint
	salt    string
}

// NewBloomFilter 创建布隆过滤器
// size: 预计元素数量
// falsePositiveRate: 期望的误判率（如 0.01 表示 1%
func NewBloomFilter(rdb *redis.Client, key string, size uint, falsePositiveRate float64) *BloomFilter {
	// 计算最优参数
	hashNum := int(math.Ceil(math.Log(1/falsePositiveRate) / math.Log(2)))
	bitSize := uint(math.Ceil(float64(size) * math.Log(1/falsePositiveRate) / math.Pow(math.Log(2), 2)))

	return &BloomFilter{
		redis:   rdb,
		key:     key,
		hashNum: hashNum,
		size:    bitSize,
		salt:    "bloom_filter_salt",
	}
}

// hash 计算多个哈希值
func (bf *BloomFilter) hash(data []byte) []uint {
	hashes := make([]uint, bf.hashNum)
	for i := 0; i < bf.hashNum; i++ {
		// 使用 MD5 生成多个哈希值
		h := md5.Sum(append(data, []byte(bf.salt+string(rune(i)))...))
		hashes[i] = uint(binary.BigEndian.Uint64(h[:]) % uint64(bf.size))
	}
	return hashes
}

// Add 向布隆过滤器添加元素
func (bf *BloomFilter) Add(ctx context.Context, value string) error {
	hashes := bf.hash([]byte(value))
	pipeline := bf.redis.TxPipeline()
	for _, h := range hashes {
		pipeline.SetBit(ctx, bf.key, int64(h), 1)
	}
	_, err := pipeline.Exec(ctx)
	return err
}

// Contains 检查元素是否存在（可能有一定误判率）
func (bf *BloomFilter) Contains(ctx context.Context, value string) (bool, error) {
	hashes := bf.hash([]byte(value))
	for _, h := range hashes {
		exists, err := bf.redis.GetBit(ctx, bf.key, int64(h)).Result()
		if err != nil {
			return false, err
		}
		if exists == 0 {
			return false, nil // 肯定不存在
		}
	}
	return true, nil // 可能存在（有一定误判率）
}

// Delete 删除元素（布隆过滤器不支持真正的删除，此方法仅用于重置）
func (bf *BloomFilter) Delete(ctx context.Context) error {
	return bf.redis.Del(ctx, bf.key).Err()
}

// Clear 清空布隆过滤器
func (bf *BloomFilter) Clear(ctx context.Context) error {
	return bf.Delete(ctx)
}
