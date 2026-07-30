package service

import (
	"context"
	"gin_study/internal/model"
	"gin_study/internal/utils"
	"strconv"

	"github.com/bytedance/gopkg/util/logger"
	"github.com/go-redis/redis/v8"
	"gorm.io/gorm"
)

type Services struct {
	User     *UserService
	Shop     *ShopService
	ShopType *ShopTypeService
	Voucher  *VoucherService
	Blog     *BlogService
	Cache    *utils.CacheUtil
	IDWorker *utils.RedisIdWorker
}

func New(db *gorm.DB, rdb *redis.Client) *Services {
	cache := utils.NewCacheUtil(rdb)
	idWorker := utils.NewRedisIdWorker(rdb)
	return &Services{
		User:     &UserService{db: db, cache: cache},
		Shop:     &ShopService{db: db, cache: cache},
		ShopType: &ShopTypeService{db: db, cache: cache},
		Voucher:  &VoucherService{db: db, idWorker: idWorker, rdb: rdb},
		Blog:     &BlogService{db: db},
		Cache:    cache,
		IDWorker: idWorker,
	}
}

// InitBloomFilter 初始化布隆过滤器
func InitBloomFilter(ctx context.Context, db *gorm.DB, cache *utils.CacheUtil) error {
	bf := utils.NewBloomFilter(cache.Client(), utils.BloomFilterShopKey, 1000000, 0.0001)

	var ids []int64
	err := db.Model(&model.Shop{}).Pluck("id", &ids).Error
	if err != nil {
		return err
	}

	for _, id := range ids {
		err := bf.Add(ctx, strconv.FormatInt(id, 10))
		if err != nil {
			return err
		}
	}

	logger.Infof("布隆过滤器初始化完成，共添加 %d 个店铺ID", len(ids))
	return nil
}
