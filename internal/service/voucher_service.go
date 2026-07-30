package service

import (
	"context"
	"errors"
	"fmt"
	"gin_study/internal/model"
	"gin_study/internal/utils"
	"time"

	"github.com/go-redis/redis/v8"
	"gorm.io/gorm"
)

type VoucherService struct {
	db       *gorm.DB
	idWorker *utils.RedisIdWorker
	rdb      *redis.Client
}

// AcquireUserLock 获取用户级Redis分布式锁（SET NX PX）
// 同一用户抢同一券时，只有一个请求能获取锁，其他请求快速失败
// 返回lockValue用于释放锁时验证，防止误删其他请求的锁
func (s *VoucherService) AcquireUserLock(ctx context.Context, userID, voucherID int64) (string, error) {
	lockKey := fmt.Sprintf("seckill:order:user:%d:voucher:%d", userID, voucherID)
	// 用ID Worker生成唯一value，保证释放锁时的原子性验证
	lockValue := fmt.Sprintf("%d", s.idWorker.NextID(ctx, "lock"))
	// SET key value NX PX 10000: 不存在则设置，过期时间10秒
	ok, err := s.rdb.SetNX(ctx, lockKey, lockValue, 10*time.Second).Result()
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("操作过于频繁，请稍后再试")
	}
	return lockValue, nil
}

// ReleaseUserLock 释放Redis分布式锁（Lua脚本保证原子性）
// 只有锁的持有者才能释放自己的锁，防止误删
func (s *VoucherService) ReleaseUserLock(ctx context.Context, userID, voucherID int64, lockValue string) error {
	lockKey := fmt.Sprintf("seckill:order:user:%d:voucher:%d", userID, voucherID)
	// Lua脚本：原子判断并删除
	script := `
if redis.call('get', KEYS[1]) == ARGV[1] then
	return redis.call('del', KEYS[1])
else
	return 0
end
`
	result, err := s.rdb.Eval(ctx, script, []string{lockKey}, lockValue).Result()
	if err != nil {
		return err
	}
	if result.(int64) == 0 {
		return errors.New("释放锁失败，可能锁已过期或已被释放")
	}
	return nil
}

func (s *VoucherService) Create(ctx context.Context, voucher *model.Voucher) error {
	return s.db.WithContext(ctx).Create(voucher).Error
}

func (s *VoucherService) CreateSeckill(ctx context.Context, voucher *model.Voucher) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(voucher).Error; err != nil {
			return err
		}
		seckill := model.SeckillVoucher{
			VoucherID: voucher.ID,
			Stock:     voucher.Stock,
			BeginTime: voucher.BeginTime,
			EndTime:   voucher.EndTime,
		}
		return tx.Create(&seckill).Error
	})
}

func (s *VoucherService) ByShop(ctx context.Context, shopID int64) ([]model.Voucher, error) {
	vouchers := make([]model.Voucher, 0)
	err := s.db.WithContext(ctx).
		Table("tb_voucher AS v").
		Select("v.id, v.shop_id, v.title, v.sub_title, v.rules, v.pay_value, v.actual_value, v.type, sv.stock, sv.begin_time, sv.end_time").
		Joins("LEFT JOIN tb_seckill_voucher AS sv ON v.id = sv.voucher_id").
		Where("v.shop_id = ? AND v.status = 1", shopID).
		Scan(&vouchers).Error
	return vouchers, err
}

// SeckillVoucher 执行秒杀：Redis分布式锁 + 一人一单 + 原子扣库存 + 创建订单
func (s *VoucherService) SeckillVoucher(ctx context.Context, userID int64, voucherID int64) (int64, error) {
	// ① 获取Redis分布式锁（SET NX PX）
	lockValue, err := s.AcquireUserLock(ctx, userID, voucherID)
	if err != nil {
		return 0, err
	}
	defer func() {
		// 释放锁（Lua脚本保证原子性）
		if releaseErr := s.ReleaseUserLock(ctx, userID, voucherID, lockValue); releaseErr != nil {
			// 释放失败只记录日志，不影响业务结果（锁会自动过期）
			fmt.Printf("释放分布式锁失败: %v\n", releaseErr)
		}
	}()

	// ② 查询秒杀券信息（普通查询，无需 FOR UPDATE）
	var seckill model.SeckillVoucher
	if err := s.db.WithContext(ctx).First(&seckill, "voucher_id = ?", voucherID).Error; err != nil {
		return 0, err
	}

	// ③ 判断秒杀时间
	now := time.Now()
	if now.Before(*seckill.BeginTime) {
		return 0, errors.New("秒杀尚未开始")
	}
	if now.After(*seckill.EndTime) {
		return 0, errors.New("秒杀已经结束")
	}

	// ④ 事务：一人一单校验 + 原子扣库存 + 创建订单
	//    此时已持有Redis锁，同一用户的请求串行，一人一单天然满足
	var orderID int64
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 一人一单校验（在用户锁内，不会有并发问题）
		var count int64
		tx.Model(&model.VoucherOrder{}).
			Where("user_id = ? AND voucher_id = ?", userID, voucherID).
			Count(&count)
		if count > 0 {
			return errors.New("不能重复下单")
		}

		// 原子扣减库存（stock > 0 防止超卖）
		result := tx.Model(&model.SeckillVoucher{}).
			Where("voucher_id = ? AND stock > 0", voucherID).
			UpdateColumn("stock", gorm.Expr("stock - 1"))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("库存不足")
		}

		// 创建订单
		orderID = s.idWorker.NextID(ctx, "order")
		order := model.VoucherOrder{
			ID:        orderID,
			UserID:    userID,
			VoucherID: voucherID,
			PayType:   1,
			Status:    1,
		}
		return tx.Create(&order).Error
	})

	return orderID, err
}