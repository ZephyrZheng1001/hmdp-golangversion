package utils

import "time"

const (
	LoginCodeKeyPrefix     = "login:code:"
	LoginCodeTTL           = 2 * time.Minute
	LoginUserKeyPrefix     = "login:token:"
	LoginUserTTL           = 30 * time.Minute
	CacheNullTTL           = 2 * time.Minute
	CacheShopTTL           = 30 * time.Minute
	CacheShopKeyPrefix     = "cache:shop:"
	LockShopKeyPrefix      = "lock:shop:"
	LockShopTTL            = 10 * time.Second
	CacheShopTypeKeyPrefix = "cache:shop:types"
	CacheShopTypeTTL       = 30 * time.Minute
	SeckillStockKeyPrefix  = "seckill:stock:"
	BlogLikedKeyPrefix     = "blog:liked:"
	FeedKeyPrefix          = "feed:"
	ShopGeoKeyPrefix       = "shop:geo:"
	UserSignKeyPrefix      = "sign:"
	// BloomFilterShopKey 布隆过滤器
	BloomFilterShopKey = "bloom:shop:ids"
	// 唯一ID左移位数
	COUNTBIT = 32
)
