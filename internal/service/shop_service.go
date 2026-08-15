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

	"github.com/go-redis/redis/v8"
	"gorm.io/gorm"
)

type ShopService struct {
	db    *gorm.DB
	cache *utils.CacheUtil
}

const (
	shopLogicalExpire   = 30 * time.Minute
	shopGeoRadiusMeters = 5000 // 附近商铺查询半径（米）
)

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

// invalidateShopGeo 删除指定类型的商铺 GEO 缓存，下次查询时会重新预热最新数据
func (s *ShopService) invalidateShopGeo(ctx context.Context, typeID *int64) {
	if typeID == nil {
		return
	}
	key := utils.ShopGeoKeyPrefix + strconv.FormatInt(*typeID, 10)
	if err := s.cache.Del(ctx, key); err != nil {
		utils.Log.Warn("删除商铺GEO缓存失败", "typeId", *typeID, "err", err)
	}
}

func (s *ShopService) Create(ctx context.Context, shop *model.Shop) error {
	if err := s.db.WithContext(ctx).Create(shop).Error; err != nil {
		return err
	}
	s.invalidateShopGeo(ctx, shop.TypeID)
	return nil
}

func (s *ShopService) Update(ctx context.Context, shop *model.Shop) error {
	// 先查旧类型，处理「换类型」场景下的 GEO 失效
	var old model.Shop
	oldTypeID := shop.TypeID
	if err := s.db.WithContext(ctx).Select("type_id").First(&old, shop.ID).Error; err == nil {
		oldTypeID = old.TypeID
	}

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
	// 删除店铺详情缓存
	cacheKey := utils.CacheShopKeyPrefix + strconv.FormatInt(shop.ID, 10)
	if err := s.cache.Del(ctx, cacheKey); err != nil {
		utils.Log.Warn("删除店铺缓存失败", "shopId", shop.ID, "err", err)
	}
	// GEO 缓存失效：旧类型必清，类型变更时新类型也要清
	s.invalidateShopGeo(ctx, oldTypeID)
	if shop.TypeID != nil && (oldTypeID == nil || *oldTypeID != *shop.TypeID) {
		s.invalidateShopGeo(ctx, shop.TypeID)
	}
	return nil
}

// loadShopGeo 将指定类型商铺的经纬度预热进 Redis GEO。
// key = shop:geo:{typeId}，member = shopId（区分不同商铺），坐标 = (经度 x, 纬度 y)。
func (s *ShopService) loadShopGeo(ctx context.Context, typeID int64) error {
	key := utils.ShopGeoKeyPrefix + strconv.FormatInt(typeID, 10)

	// 已加载则跳过
	exists, err := s.cache.Exists(ctx, key)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	var shops []model.Shop
	if err := s.db.WithContext(ctx).Where("type_id = ?", typeID).Find(&shops).Error; err != nil {
		return err
	}

	locations := make([]*redis.GeoLocation, 0, len(shops))
	for _, shop := range shops {
		if shop.X == nil || shop.Y == nil {
			continue
		}
		locations = append(locations, &redis.GeoLocation{
			Name:      strconv.FormatInt(shop.ID, 10),
			Longitude: *shop.X,
			Latitude:  *shop.Y,
		})
	}
	if len(locations) == 0 {
		return nil
	}
	return s.cache.Client().GeoAdd(ctx, key, locations...).Err()
}

// ByType 按类型分页查询商铺。
// 传入 x、y 时，基于 Redis GEO 按距离升序查询附近商铺；否则走普通数据库分页。
func (s *ShopService) ByType(ctx context.Context, typeID int64, current int, x, y *float64) ([]model.Shop, error) {
	// 未传坐标 → 普通数据库分页
	if x == nil || y == nil {
		shops := make([]model.Shop, 0)
		err := s.db.WithContext(ctx).
			Where("type_id = ?", typeID).
			Offset((current - 1) * utils.DefaultPageSize).
			Limit(utils.DefaultPageSize).
			Find(&shops).Error
		return shops, err
	}

	// 1. 查询前先把该类型商铺的 geo 信息预热进 Redis
	if err := s.loadShopGeo(ctx, typeID); err != nil {
		return nil, err
	}

	// 2. 计算分页区间
	from := (current - 1) * utils.DefaultPageSize
	end := current * utils.DefaultPageSize

	// 3. GEO 查询：以 (x,y) 为圆心、5km 为半径，按距离升序取前 end 个
	key := utils.ShopGeoKeyPrefix + strconv.FormatInt(typeID, 10)
	locations, err := s.cache.Client().GeoRadius(ctx, key, *x, *y, &redis.GeoRadiusQuery{
		Radius:   shopGeoRadiusMeters,
		Unit:     "m",
		WithDist: true,
		Sort:     "ASC",
		Count:    end,
	}).Result()
	if err != nil {
		return nil, err
	}
	if len(locations) <= from {
		return make([]model.Shop, 0), nil
	}
	locations = locations[from:]

	// 4. 解析 shopId 与距离
	ids := make([]int64, 0, len(locations))
	distMap := make(map[int64]float64, len(locations))
	for _, loc := range locations {
		id, err := strconv.ParseInt(loc.Name, 10, 64)
		if err != nil {
			continue
		}
		ids = append(ids, id)
		distMap[id] = loc.Dist
	}

	// 5. 按 id 批量查询商铺，并保持距离升序
	var shops []model.Shop
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&shops).Error; err != nil {
		return nil, err
	}
	shopMap := make(map[int64]model.Shop, len(shops))
	for _, shop := range shops {
		shopMap[shop.ID] = shop
	}
	ordered := make([]model.Shop, 0, len(ids))
	for _, id := range ids {
		shop, ok := shopMap[id]
		if !ok {
			continue
		}
		d := distMap[id]
		shop.Distance = &d
		ordered = append(ordered, shop)
	}
	return ordered, nil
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
