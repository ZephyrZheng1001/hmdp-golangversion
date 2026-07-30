package service

import (
	"context"
	"encoding/json"
	"errors"
	"gin_study/internal/model"
	"gin_study/internal/utils"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/gopkg/util/logger"
	"gorm.io/gorm"
)

type ShopService struct {
	db    *gorm.DB
	cache *utils.CacheUtil
}

const shopLogicalExpire = 30 * time.Minute

// queryShopAndCache 缓存未命中时，查询数据库并用逻辑过期方式写入缓存
func (s *ShopService) queryShopAndCache(ctx context.Context, id int64) (*model.Shop, error) {
	cacheKey := utils.CacheShopKeyPrefix + strconv.FormatInt(id, 10)

	var shop model.Shop
	err := s.db.WithContext(ctx).First(&shop, id).Error

	// 数据库中没找到，缓存空值防穿透
	if err == gorm.ErrRecordNotFound {
		_ = s.cache.Set(ctx, cacheKey, "null", utils.CacheNullTTL)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	// 用逻辑过期方式写入缓存
	_ = s.cache.SetWithLogicalExpire(ctx, cacheKey, shop, shopLogicalExpire)

	// 添加到布隆过滤器
	bf := utils.NewBloomFilter(s.cache.Client(), utils.BloomFilterShopKey, 1000000, 0.0001)
	_ = bf.Add(ctx, strconv.FormatInt(id, 10))

	return &shop, nil
}

func (s *ShopService) ByID(ctx context.Context, id int64) (*model.Shop, error) {
	// 1. 布隆过滤器检查
	bf := utils.NewBloomFilter(s.cache.Client(), utils.BloomFilterShopKey, 1000000, 0.0001)
	exists, err := bf.Contains(ctx, strconv.FormatInt(id, 10))
	if err == nil && !exists {
		return nil, nil
	}

	cacheKey := utils.CacheShopKeyPrefix + strconv.FormatInt(id, 10)

	// 2. 查询缓存
	cacheData, err := s.cache.Get(ctx, cacheKey)
	if err != nil {
		return nil, err
	}

	// 3. 缓存未命中，查数据库并写入缓存
	if cacheData == "" {
		return s.queryShopAndCache(ctx, id)
	}

	// 4. 空值防穿透
	if cacheData == "null" {
		return nil, nil
	}

	// 5. 反序列化逻辑过期格式
	var redisData utils.RedisData
	if err := json.Unmarshal([]byte(cacheData), &redisData); err != nil {
		// 兼容旧格式（直接存 shop 对象）
		var shop model.Shop
		if err2 := json.Unmarshal([]byte(cacheData), &shop); err2 == nil {
			return &shop, nil
		}
		return nil, err
	}

	// 6. 从 RedisData 中提取 Shop
	dataBytes, _ := json.Marshal(redisData.Data)
	var shop model.Shop
	if err := json.Unmarshal(dataBytes, &shop); err != nil {
		return nil, err
	}

	// 7. 判断是否过期 → 互斥锁 + 异步刷新
	if time.Now().After(redisData.ExpireTime) {
		lockKey := utils.LockShopKeyPrefix + strconv.FormatInt(id, 10)
		locked, _ := s.cache.TryLock(ctx, lockKey, utils.LockShopTTL)
		if locked {
			go func() {
				bgCtx := context.Background()
				var shop model.Shop
				if err := s.db.WithContext(bgCtx).First(&shop, id).Error; err != nil {
					s.cache.Unlock(bgCtx, lockKey)
					return
				}
				_ = s.cache.SetWithLogicalExpire(bgCtx, cacheKey, shop, shopLogicalExpire)
				_ = s.cache.Unlock(bgCtx, lockKey)
			}()
		}
		return &shop, nil
	}

	return &shop, nil
}

func (s *ShopService) Create(ctx context.Context, shop *model.Shop) error {
	return s.db.WithContext(ctx).Create(shop).Error
}

func (s *ShopService) Update(ctx context.Context, shop *model.Shop) error {
	result := s.db.WithContext(ctx).
		Model(&model.Shop{}).
		Where("id = ?", shop.ID).
		Updates(shop)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("未找到要更新的记录")
	}
	// 删除缓存
	cacheKey := utils.CacheShopKeyPrefix + strconv.FormatInt(shop.ID, 10)
	if err := s.cache.Del(ctx, cacheKey); err != nil {
		logger.Warnf("删除店铺缓存失败, id=%d, err=%v", shop.ID, err)
	}
	return nil
}

func (s *ShopService) ByType(ctx context.Context, typeID int64, current int) ([]model.Shop, error) {
	shops := make([]model.Shop, 0)
	err := s.db.WithContext(ctx).
		Where("type_id = ?", typeID).
		Offset((current - 1) * utils.DefaultPageSize).
		Limit(utils.DefaultPageSize).
		Find(&shops).Error
	return shops, err
}

func (s *ShopService) ByName(ctx context.Context, name string, current int) ([]model.Shop, error) {
	query := s.db.WithContext(ctx).Model(&model.Shop{})
	if strings.TrimSpace(name) != "" {
		query = query.Where("name LIKE ?", "%"+name+"%")
	}
	shops := make([]model.Shop, 0)
	err := query.Offset((current - 1) * utils.MaxPageSize).Limit(utils.MaxPageSize).Find(&shops).Error
	return shops, err
}
