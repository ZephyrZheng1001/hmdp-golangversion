package service

import (
	"context"
	"fmt"
	"gin_study/internal/model"
	"gin_study/internal/utils"
	"strconv"
	"sync"

	"github.com/go-redis/redis/v8"
	"gorm.io/gorm"
)

type Services struct {
	User     *UserService
	Shop     *ShopService
	ShopType *ShopTypeService
	Voucher  *VoucherService
	Blog     *BlogService
	Follow   *FollowService
	Cache    *utils.CacheUtil
}

func New(db *gorm.DB, rdb *redis.Client) *Services {
	cache := utils.NewCacheUtil(rdb)
	return &Services{
		User:     &UserService{db: db, cache: cache},
		Shop:     &ShopService{db: db, cache: cache},
		ShopType: &ShopTypeService{db: db, cache: cache},
		Voucher:  &VoucherService{db: db, rdb: rdb, locks: sync.Map{}},
		Blog:     &BlogService{db: db, rdb: rdb},
		Follow:   &FollowService{db: db, rdb: rdb},
		Cache:    cache,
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

	utils.Log.Info("布隆过滤器初始化完成", "shopCount", len(ids))
	return nil
}

// InitSecKillVoucher2Redis 初始化秒杀券库存进redis中
func InitSecKillVoucher2Redis(ctx context.Context, db *gorm.DB, rdb *redis.Client) error {
	var vouchers []model.SeckillVoucher
	if err := db.WithContext(ctx).Find(&vouchers).Error; err != nil {
		return err
	}

	for _, v := range vouchers {
		if v.Stock == nil || *v.Stock <= 0 {
			continue
		}
		stockKey := fmt.Sprintf(utils.SeckillStockKeyPrefix+"%d", v.VoucherID)
		if err := rdb.Set(ctx, stockKey, *v.Stock, 0).Err(); err != nil {
			return err
		}
	}
	utils.Log.Info("预热秒杀券信息成功", "voucherCount", len(vouchers))
	return nil
}
