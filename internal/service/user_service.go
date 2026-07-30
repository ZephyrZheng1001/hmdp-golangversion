package service

import (
	"context"
	"gin_study/internal/dto"
	"gin_study/internal/model"
	"gin_study/internal/utils"

	"github.com/bytedance/gopkg/util/logger"
	"gorm.io/gorm"
)

type UserService struct {
	db    *gorm.DB
	cache *utils.CacheUtil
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

	logger.Debug("发送短信验证码成功，验证码:" + code)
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
