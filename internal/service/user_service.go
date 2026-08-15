package service

import (
	"context"
	"gin_study/internal/dto"
	"gin_study/internal/model"
	"gin_study/internal/utils"
	"strconv"
	"time"

	"gorm.io/gorm"
)

type UserService struct {
	db    *gorm.DB
	cache *utils.CacheUtil
}

func (s *UserService) ById(ctx context.Context, userId int64) (*model.User, error) {
	var user model.User
	err := s.db.WithContext(ctx).First(&user, "id = ?", userId).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *UserService) Info(ctx context.Context, userID int64) (*model.UserInfo, error) {
	var info model.UserInfo
	err := s.db.WithContext(ctx).First(&info, "user_id = ?", userID).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	info.CreateTime = nil
	info.UpdateTime = nil
	return &info, nil
}

// SendCode 生成验证码并保存到 Redis
func (s *UserService) SendCode(ctx context.Context, phone string) (dto.Result, error) {
	if utils.IsPhoneInvalid(phone) {
		return dto.Fail("手机号格式错误"), nil
	}

	code := utils.GenerateCode()
	err := s.cache.Set(ctx, utils.LoginCodeKeyPrefix+phone, code, utils.LoginCodeTTL)
	if err != nil {
		return dto.Fail("保存验证码失败"), err
	}

	utils.Log.Debug("发送短信验证码成功", "code", code)
	return dto.OK(), nil
}

// Login 用户登录
func (s *UserService) Login(ctx context.Context, loginForm dto.LoginFormDTO) (dto.Result, error) {
	if utils.IsPhoneInvalid(loginForm.Phone) {
		return dto.Fail("手机号格式错误"), nil
	}

	cacheCode, err := s.cache.Get(ctx, utils.LoginCodeKeyPrefix+loginForm.Phone)
	if err != nil {
		return dto.Fail("获取验证码失败"), err
	}
	if cacheCode == "" {
		return dto.Fail("验证码已过期"), nil
	}
	if cacheCode != loginForm.Code {
		return dto.Fail("验证码错误"), nil
	}

	var user model.User
	err = s.db.WithContext(ctx).Where("phone = ?", loginForm.Phone).First(&user).Error
	if err == gorm.ErrRecordNotFound {
		user.Phone = &loginForm.Phone
		err = s.db.WithContext(ctx).Create(&user).Error
		if err != nil {
			return dto.Fail("创建用户失败"), err
		}
	} else if err != nil {
		return dto.Fail("查询用户失败"), err
	}

	token, err := utils.RandomUUID()
	if err != nil {
		return dto.Fail("生成token失败"), err
	}

	tokenKey := utils.LoginUserKeyPrefix + token

	icon := ""
	if user.Icon != nil {
		icon = *user.Icon
	}
	nickname := ""
	if user.NickName != nil {
		nickname = *user.NickName
	}

	err = s.cache.HMSet(ctx, tokenKey, map[string]any{
		"id":       user.ID,
		"icon":     icon,
		"nickname": nickname,
	})
	if err != nil {
		return dto.Fail("保存用户信息失败"), err
	}

	err = s.cache.Expire(ctx, tokenKey, utils.LoginUserTTL)
	if err != nil {
		return dto.Fail("设置过期时间失败"), err
	}
	return dto.OKWithData(token), nil
}

// Logout 用户登出，删除 Redis 中的登录 token
func (s *UserService) Logout(ctx context.Context, token string) error {
	tokenKey := utils.LoginUserKeyPrefix + token
	return s.cache.Del(ctx, tokenKey)
}

// signKey 构造签到 key：sign:{userId}:{yyyyMM}
func signKey(userId int64, now time.Time) string {
	return utils.UserSignKeyPrefix + strconv.FormatInt(userId, 10) + ":" + now.Format("200601")
}

// Sign 用户签到：使用 Bitmap，把「今天是本月第几天」对应的 bit 位置 1。
func (s *UserService) Sign(ctx context.Context, userId int64) error {
	now := time.Now()
	key := signKey(userId, now)
	// offset 从 0 开始：1 号对应第 0 位，今天是本月第几天就对应第几天-1 位
	offset := int64(now.Day() - 1)
	return s.cache.SetBit(ctx, key, offset, 1)
}

// SignCount 统计本月截至今天为止的连续签到天数（从今天往前数）。
func (s *UserService) SignCount(ctx context.Context, userId int64) (int, error) {
	now := time.Now()
	key := signKey(userId, now)
	dayOfMonth := now.Day()

	// BITFIELD 把本月前 dayOfMonth 位的签到记录读成一个无符号整数。
	// 第 1 天是最高位，今天是第 dayOfMonth-1 位（最低位）。
	values, err := s.cache.BitField(ctx, key, "GET", "u"+strconv.Itoa(dayOfMonth), 0)
	if err != nil {
		return 0, err
	}
	if len(values) == 0 {
		return 0, nil
	}

	num := uint64(values[0])
	if num == 0 {
		return 0, nil
	}

	// 从最低位（今天）开始往前数连续为 1 的天数
	count := 0
	for num != 0 {
		if num&1 == 0 {
			break
		}
		count++
		num >>= 1
	}
	return count, nil
}
