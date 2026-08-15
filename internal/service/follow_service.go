package service

import (
	"context"
	"errors"
	"gin_study/internal/model"
	"gin_study/internal/utils"
	"strconv"
	"time"

	"github.com/go-redis/redis/v8"
	"gorm.io/gorm"
)

type FollowService struct {
	db  *gorm.DB
	rdb *redis.Client
}

// Follow 关注：不允许关注自己，已存在关注关系时幂等返回（防重复记录）
func (s *FollowService) Follow(ctx context.Context, currentUserId int64, followedUserId uint64) error {
	if uint64(currentUserId) == followedUserId {
		return errors.New("不能关注自己")
	}
	follow := model.Follow{
		UserID:       uint64(currentUserId),
		FollowUserID: followedUserId,
	}
	return s.db.WithContext(ctx).
		Where("user_id = ? AND follow_user_id = ?", follow.UserID, followedUserId).
		FirstOrCreate(&follow).Error
}

// UnFollow 取关：删除关注记录，并把被取关用户的笔记从当前用户的收件箱移除
func (s *FollowService) UnFollow(ctx context.Context, currentUserId int64, followedUserId uint64) error {
	if err := s.db.WithContext(ctx).
		Where("user_id = ? AND follow_user_id = ?", currentUserId, followedUserId).
		Delete(&model.Follow{}).Error; err != nil {
		return err
	}

	// 查询被取关用户的全部笔记 id
	var blogIDs []int64
	if err := s.db.WithContext(ctx).
		Model(&model.Blog{}).
		Where("user_id = ?", followedUserId).
		Pluck("id", &blogIDs).Error; err != nil {
		return err
	}
	if len(blogIDs) == 0 {
		return nil
	}

	// 从收件箱 ZSet 中移除这些笔记，保持 feed 与关注关系一致
	key := utils.FeedKeyPrefix + strconv.FormatInt(currentUserId, 10)
	members := make([]interface{}, 0, len(blogIDs))
	for _, id := range blogIDs {
		members = append(members, strconv.FormatInt(id, 10))
	}
	return s.rdb.ZRem(ctx, key, members...).Err()
}

// FollowOrNot 检查是否已关注
func (s *FollowService) FollowOrNot(ctx context.Context, currentUserId int64, followedUserId uint64) (bool, error) {
	var follow model.Follow
	err := s.db.WithContext(ctx).
		Where("user_id = ? AND follow_user_id = ?", currentUserId, followedUserId).
		First(&follow).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *FollowService) Common(ctx context.Context, userId, currentUserId int64) ([]model.User, error) {
	userKey := "follow:common:" + strconv.FormatInt(userId, 10)
	currentUserKey := "follow:common:" + strconv.FormatInt(currentUserId, 10)

	// 查询 currentUserId 的关注列表
	var follows []model.Follow
	if err := s.db.WithContext(ctx).Where("user_id = ?", currentUserId).Find(&follows).Error; err != nil {
		return nil, err
	}
	for _, f := range follows {
		s.rdb.SAdd(ctx, currentUserKey, strconv.FormatUint(f.FollowUserID, 10))
	}
	// 设置 TTL + 事务结束后清理
	s.rdb.Expire(ctx, currentUserKey, 10*time.Minute)
	defer s.rdb.Del(ctx, currentUserKey)

	// 查询 userId 的关注列表
	follows = follows[:0]
	if err := s.db.WithContext(ctx).Where("user_id = ?", userId).Find(&follows).Error; err != nil {
		return nil, err
	}
	for _, f := range follows {
		s.rdb.SAdd(ctx, userKey, strconv.FormatUint(f.FollowUserID, 10))
	}
	s.rdb.Expire(ctx, userKey, 10*time.Minute)
	defer s.rdb.Del(ctx, userKey)

	// 交集
	result, err := s.rdb.SInter(ctx, userKey, currentUserKey).Result()
	if err != nil {
		return nil, err
	}

	// 批量查询用户（避免 N+1）
	users := make([]model.User, 0, len(result))
	if len(result) > 0 {
		if err := s.db.WithContext(ctx).Where("id IN ?", result).Find(&users).Error; err != nil {
			return nil, err
		}
	}
	return users, nil
}
