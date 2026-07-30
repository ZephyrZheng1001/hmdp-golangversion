package service

import (
	"context"
	"gin_study/internal/model"
	"gin_study/internal/utils"

	"gorm.io/gorm"
)

type BlogService struct {
	db *gorm.DB
}

func (s *BlogService) Create(ctx context.Context, blog *model.Blog) error {
	return s.db.WithContext(ctx).Create(blog).Error
}

func (s *BlogService) Like(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).
		Model(&model.Blog{}).
		Where("id = ?", id).
		UpdateColumn("liked", gorm.Expr("liked + 1")).Error
}

func (s *BlogService) ByUser(ctx context.Context, userID int64, current int) ([]model.Blog, error) {
	blogs := make([]model.Blog, 0)
	err := s.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Offset((current - 1) * utils.MaxPageSize).
		Limit(utils.MaxPageSize).
		Find(&blogs).Error
	return blogs, err
}

func (s *BlogService) Hot(ctx context.Context, current int) ([]model.Blog, error) {
	blogs := make([]model.Blog, 0)
	err := s.db.WithContext(ctx).
		Order("liked DESC").
		Offset((current - 1) * utils.MaxPageSize).
		Limit(utils.MaxPageSize).
		Find(&blogs).Error
	if err != nil {
		return nil, err
	}

	for i := range blogs {
		if blogs[i].UserID == nil {
			continue
		}
		var user model.User
		if err := s.db.WithContext(ctx).First(&user, *blogs[i].UserID).Error; err != nil {
			return nil, err
		}
		blogs[i].Name = user.NickName
		blogs[i].Icon = user.Icon
	}
	return blogs, nil
}
