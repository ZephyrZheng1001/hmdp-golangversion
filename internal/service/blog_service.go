package service

import (
	"context"
	"gin_study/internal/dto"
	"gin_study/internal/model"
	"gin_study/internal/utils"
	"strconv"
	"time"

	"github.com/go-redis/redis/v8"
	"gorm.io/gorm"
)

type BlogService struct {
	db  *gorm.DB
	rdb *redis.Client
}

// Create 保存探店笔记到数据库，并基于推模式推送到所有粉丝的收件箱。
func (s *BlogService) Create(ctx context.Context, blog *model.Blog) error {
	if err := s.db.WithContext(ctx).Create(blog).Error; err != nil {
		return err
	}
	// 未绑定作者时无需推送
	if blog.UserID == nil {
		return nil
	}
	// 查询该作者的所有粉丝：follow_user_id 为被关注者，user_id 为粉丝
	var followers []model.Follow
	if err := s.db.WithContext(ctx).
		Where("follow_user_id = ?", *blog.UserID).
		Find(&followers).Error; err != nil {
		return err
	}
	// 推模式：将笔记 id 推送到每个粉丝的收件箱（ZSet，score 为时间戳）
	score := float64(time.Now().UnixMilli())
	member := strconv.FormatInt(blog.ID, 10)
	for _, f := range followers {
		key := utils.FeedKeyPrefix + strconv.FormatUint(f.UserID, 10)
		if err := s.rdb.ZAdd(ctx, key, &redis.Z{Score: score, Member: member}).Err(); err != nil {
			return err
		}
	}
	return nil
}

// Like 点赞/取消点赞。
// Redis 侧用 Lua 脚本原子完成「判断-切换」，避免并发下的计数错误；
// MySQL 的 liked 直接对齐为 Redis ZSet 的实际人数，历史漂移也会被自愈。
func (s *BlogService) Like(ctx context.Context, blogId, userid int64) error {
	key := utils.BlogLikedKeyPrefix + strconv.FormatInt(blogId, 10)
	member := strconv.FormatInt(userid, 10)

	script := `
if redis.call("zscore", KEYS[1], ARGV[1]) then
	redis.call("zrem", KEYS[1], ARGV[1])
else
	redis.call("zadd", KEYS[1], ARGV[2], ARGV[1])
end
return redis.call("zcard", KEYS[1])
`
	count, err := s.rdb.Eval(ctx, script, []string{key}, member, time.Now().UnixMilli()).Int64()
	if err != nil {
		return err
	}

	return s.db.WithContext(ctx).
		Model(&model.Blog{}).
		Where("id = ?", blogId).
		UpdateColumn("liked", count).Error
}

func (s *BlogService) ByUser(ctx context.Context, userID int64, current int) ([]model.Blog, error) {
	blogs := make([]model.Blog, 0)
	err := s.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Offset((current - 1) * utils.MaxPageSize).
		Limit(utils.MaxPageSize).
		Find(&blogs).Error
	if err != nil {
		return nil, err
	}
	if len(blogs) > 0 {
		var user model.User
		if err := s.db.WithContext(ctx).First(&user, userID).Error; err != nil {
			return nil, err
		}
		for i := range blogs {
			blogs[i].Name = user.NickName
			blogs[i].Icon = user.Icon
		}
	}
	return blogs, nil
}

func (s *BlogService) ById(ctx context.Context, blogId, userId int64) (*model.Blog, error) {
	var blog model.Blog
	err := s.db.WithContext(ctx).First(&blog, blogId).Error
	if err != nil {
		return nil, err
	}
	if blog.UserID != nil {
		var user model.User
		if err := s.db.WithContext(ctx).First(&user, *blog.UserID).Error; err != nil {
			return nil, err
		}
		blog.Name = user.NickName
		blog.Icon = user.Icon
	}
	if userId > 0 {
		likeKey := utils.BlogLikedKeyPrefix + strconv.FormatInt(blogId, 10)
		score, err := s.rdb.ZScore(ctx, likeKey, strconv.FormatInt(userId, 10)).Result()
		if err == nil {
			isLike := score > 0
			blog.IsLike = &isLike
		}
	}
	return &blog, nil
}

func (s *BlogService) Hot(ctx context.Context, current int, userId int64) ([]model.Blog, error) {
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
		if blogs[i].UserID != nil {
			var user model.User
			if err := s.db.WithContext(ctx).First(&user, *blogs[i].UserID).Error; err != nil {
				return nil, err
			}
			blogs[i].Name = user.NickName
			blogs[i].Icon = user.Icon
		}
		if userId > 0 {
			likeKey := utils.BlogLikedKeyPrefix + strconv.FormatInt(blogs[i].ID, 10)
			score, err := s.rdb.ZScore(ctx, likeKey, strconv.FormatInt(userId, 10)).Result()
			if err == nil {
				blogs[i].IsLike = new(score > 0)
			}
		}
	}
	return blogs, nil
}

// LikedUsers 获取点赞了指定博客的 Top5 用户（按点赞时间倒序）
func (s *BlogService) LikedUsers(ctx context.Context, blogId int64) ([]dto.UserDTO, error) {
	likeKey := utils.BlogLikedKeyPrefix + strconv.FormatInt(blogId, 10)
	// ZRevRangeWithScores 按 score 从高到低取前 5 个
	members, err := s.rdb.ZRevRangeWithScores(ctx, likeKey, 0, 4).Result()
	if err != nil {
		return nil, err
	}
	users := make([]dto.UserDTO, 0)
	for _, m := range members {
		uid, _ := strconv.ParseInt(m.Member.(string), 10, 64)
		var user model.User
		if err := s.db.WithContext(ctx).Where("id = ?", uid).First(&user).Error; err != nil {
			continue
		}
		nickName := ""
		if user.NickName != nil {
			nickName = *user.NickName
		}
		icon := ""
		if user.Icon != nil {
			icon = *user.Icon
		}
		users = append(users, dto.UserDTO{
			ID:       uid,
			NickName: nickName,
			Icon:     icon,
		})
	}
	return users, nil
}

// Feed 查询当前用户的收件箱（关注的人发布的探店笔记）。
// 收件箱使用 ZSet 存储，score 为时间戳，因此天然按时间倒序排列。
// 滚动分页：上一页返回 minTime，下一页用 lastId=minTime 继续查询（仅依赖 lastId，无需 offset）。
func (s *BlogService) Feed(ctx context.Context, userId int64, lastId int64) (*dto.ScrollResult, error) {
	key := utils.FeedKeyPrefix + strconv.FormatInt(userId, 10)

	// 首次查询 lastId 为 0，以当前时间戳（闭区间）作为 score 上界；
	// 后续查询用开区间 "(" 严格排除上一页的最小时间戳，避免重复读到边界笔记。
	max := strconv.FormatInt(lastId, 10)
	if lastId <= 0 {
		max = strconv.FormatInt(time.Now().UnixMilli(), 10)
	} else {
		max = "(" + max
	}

	// ZREVRANGEBYSCORE：按 score（时间戳）从高到低，取前 MaxPageSize 条
	members, err := s.rdb.ZRevRangeByScoreWithScores(ctx, key, &redis.ZRangeBy{
		Min:    "0",
		Max:    max,
		Offset: 0,
		Count:  int64(utils.MaxPageSize),
	}).Result()
	if err != nil {
		return nil, err
	}

	result := &dto.ScrollResult{List: make([]model.Blog, 0), MinTime: 0}
	if len(members) == 0 {
		return result, nil
	}

	// 解析博客 id；结果按 score 降序，最后一条的 score 即本页最小时间戳
	ids := make([]int64, 0, len(members))
	var minTime int64
	for _, m := range members {
		id, err := strconv.ParseInt(m.Member.(string), 10, 64)
		if err == nil {
			ids = append(ids, id)
		}
		minTime = int64(m.Score)
	}
	if len(ids) == 0 {
		return result, nil
	}

	// 批量查询博客，并保持收件箱中的顺序
	var blogs []model.Blog
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&blogs).Error; err != nil {
		return nil, err
	}
	blogMap := make(map[int64]model.Blog, len(blogs))
	for _, b := range blogs {
		blogMap[b.ID] = b
	}
	ordered := make([]model.Blog, 0, len(ids))
	for _, id := range ids {
		if b, ok := blogMap[id]; ok {
			ordered = append(ordered, b)
		}
	}

	// 补充作者信息与点赞状态
	for i := range ordered {
		if ordered[i].UserID != nil {
			var user model.User
			if err := s.db.WithContext(ctx).First(&user, *ordered[i].UserID).Error; err == nil {
				ordered[i].Name = user.NickName
				ordered[i].Icon = user.Icon
			}
		}
		likeKey := utils.BlogLikedKeyPrefix + strconv.FormatInt(ordered[i].ID, 10)
		if score, err := s.rdb.ZScore(ctx, likeKey, strconv.FormatInt(userId, 10)).Result(); err == nil {
			isLike := score > 0
			ordered[i].IsLike = &isLike
		}
	}

	result.List = ordered
	result.MinTime = minTime
	return result, nil
}
