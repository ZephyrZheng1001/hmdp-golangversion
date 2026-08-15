package service

import (
	"context"
	"gin_study/internal/model"
	"gin_study/internal/utils"

	"gorm.io/gorm"
)

type ShopTypeService struct {
	db    *gorm.DB
	cache *utils.CacheUtil
}

func (s *ShopTypeService) List(ctx context.Context) ([]model.ShopType, error) {
	// 先查缓存
	var types []model.ShopType
	found, err := s.cache.GetJSON(ctx, utils.CacheShopTypeKeyPrefix, &types)
	if found && err == nil {
		return types, nil
	}

	// 查数据库
	types = make([]model.ShopType, 0)
	err = s.db.WithContext(ctx).Order("sort ASC").Find(&types).Error
	if err != nil {
		return nil, err
	}

	// 写入缓存
	_ = s.cache.SetJSON(ctx, utils.CacheShopTypeKeyPrefix, types, utils.CacheShopTypeTTL)
	return types, nil
}
