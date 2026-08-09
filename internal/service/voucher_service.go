package service

import (
	"context"
	"errors"
	"fmt"
	"gin_study/internal/model"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// LockHolder 持有锁的信息和对应的 Watch Dog
type LockHolder struct {
	lockKey   string
	lockId    string
	expireMs  int64
	stopChan  chan struct{}
	isRunning bool
}

type VoucherService struct {
	db    *gorm.DB
	rdb   *redis.Client
	locks sync.Map // map[string]*LockHolder，key 是 lockKey
}

type lockKeyType struct{}

// WithLockID 入口处生成唯一ID
func WithLockID(ctx context.Context) context.Context {
	id := uuid.New().String()
	return context.WithValue(ctx, lockKeyType{}, id)
}

// GetLockID 返回上下文对应的唯一id
func GetLockID(ctx context.Context) string {
	id := ctx.Value(lockKeyType{}).(string)
	return id
}

// tryAcquireLock 尝试获取可重入锁
// 返回 (true, nil) 表示获取成功
// 返回 (false, nil) 表示锁被其他线程持有
// 返回 (false, err) 表示执行出错
func (s *VoucherService) tryAcquireLock(ctx context.Context, lockKey, lockId string, expireMs int64) (bool, error) {
	script := `
if redis.call("hexists", KEYS[1], ARGV[1]) == 1 then
	redis.call("hincrby", KEYS[1], ARGV[1], 1)
	redis.call("pexpire", KEYS[1], ARGV[2])
	return 1
end

local fields = redis.call("hkeys", KEYS[1])
if #fields > 0 then
	return 0
end

redis.call("hset", KEYS[1], ARGV[1], 1)
redis.call("pexpire", KEYS[1], ARGV[2])
return 1
`
	result, err := s.rdb.Eval(ctx, script, []string{lockKey}, lockId, expireMs).Result()
	if err != nil {
		return false, err
	}
	return result.(int64) == 1, nil
}

// renewExpiration 重新续费锁时长
func (s *VoucherService) renewExpiration(ctx context.Context, lockKey, lockID string, expireMs int64) (bool, error) {
	script := `
        if redis.call("HEXISTS", KEYS[1], ARGV[1]) == 1 then
            redis.call("PEXPIRE", KEYS[1], ARGV[2])
            return 1
        end
        return 0
    `

	result, err := s.rdb.Eval(ctx, script, []string{lockKey}, lockID, expireMs).Result()
	if err != nil {
		return false, err
	}
	return result.(int64) == 1, nil
}

// AcquireReentrantLockWithRetry 获取可重入锁（阻塞等待，带超时）
// 使用Redis发布订阅模式，锁被释放时收到通知，避免忙等待
func (s *VoucherService) AcquireReentrantLockWithRetry(ctx context.Context, userID, voucherID int64, waitTimeout time.Duration) (string, error) {
	lockKey := fmt.Sprintf("seckill:order:user:%d:voucher:%d", userID, voucherID)
	lockId := GetLockID(ctx)
	expireMs := int64(30000) // 30秒过期
	deadline := time.Now().Add(waitTimeout)

	for {
		// 1. 尝试获取锁
		success, err := s.tryAcquireLock(ctx, lockKey, lockId, expireMs)
		if err != nil {
			return "", err
		}
		if success {
			s.startWatchDog(lockKey, lockId, expireMs)
			return lockId, nil
		}

		// 2. 检查是否超时
		if time.Now().After(deadline) {
			return "", errors.New("获取锁超时")
		}

		// 3. 订阅锁释放信号
		pubsub := s.rdb.Subscribe(ctx, lockKey+":unlock")
		ch := pubsub.Channel()

		// 4. 等待信号、超时或context取消
		select {
		case <-ch:
			// 收到释放信号，关闭订阅后继续下一轮尝试
			pubsub.Close()
		case <-time.After(time.Until(deadline)):
			pubsub.Close()
			return "", errors.New("获取锁超时")
		case <-ctx.Done():
			pubsub.Close()
			return "", ctx.Err()
		}
	}
}

// startWatchDog 启动看门狗（每个锁独立）
// 使用 background context 续期，避免被请求 context 取消影响
func (s *VoucherService) startWatchDog(lockKey, lockID string, expireMs int64) {
	// 检查是否已有该锁的 Watch Dog
	if _, loaded := s.locks.Load(lockKey); loaded {
		return // 该锁的 Watch Dog 已存在
	}

	holder := &LockHolder{
		lockKey:  lockKey,
		lockId:   lockID,
		expireMs: expireMs,
		stopChan: make(chan struct{}),
	}

	// 尝试存储，如果已存在则放弃
	actual, loaded := s.locks.LoadOrStore(lockKey, holder)
	if loaded {
		// 已有其他 goroutine 创建了
		return
	}
	holder = actual.(*LockHolder)
	holder.isRunning = true

	// 计算续期间隔：过期时间的 1/3
	renewInterval := time.Duration(expireMs/3) * time.Millisecond

	go func() {
		ticker := time.NewTicker(renewInterval)
		defer ticker.Stop()
		defer s.locks.Delete(lockKey) // 退出时清理

		for {
			select {
			case <-ticker.C:
				// 使用 background context，避免被请求 context 影响
				ok, err := s.renewExpiration(context.Background(), lockKey, lockID, expireMs)
				if err != nil {
					fmt.Printf("[WatchDog] 续期错误 | key=%s | err=%v\n", lockKey, err)
					return
				}
				if !ok {
					fmt.Printf("[WatchDog] 续期停止，锁已不存在 | key=%s\n", lockKey)
					return
				}
				fmt.Printf("[WatchDog] 续期成功 | key=%s\n", lockKey)
			case <-holder.stopChan:
				fmt.Printf("[WatchDog] 收到停止信号 | key=%s\n", lockKey)
				return
			}
		}
	}()
}

// stopWatchDog 停止指定锁的看门狗
func (s *VoucherService) stopWatchDog(lockKey string) {
	if val, ok := s.locks.Load(lockKey); ok {
		holder := val.(*LockHolder)
		if holder.isRunning {
			close(holder.stopChan)
			holder.isRunning = false
		}
		s.locks.Delete(lockKey)
	}
}

// ReleaseUserLock 释放Redis分布式锁（Lua脚本保证原子性）
// 只有锁的持有者才能释放自己的锁，防止误删
// 当锁完全释放（重入次数归零）时，通过发布订阅通知等待的线程
func (s *VoucherService) ReleaseUserLock(ctx context.Context, userID, voucherID int64, lockValue string) error {
	lockKey := fmt.Sprintf("seckill:order:user:%d:voucher:%d", userID, voucherID)
	// Lua脚本：原子判断并删除，完全释放时发送通知
	// 返回 1: 重入减少但未完全释放
	// 返回 2: 完全释放并发送通知
	// 返回 0: 锁不存在或不是持有者
	script := `
if redis.call("hexists", KEYS[1], ARGV[1]) == 1 then
    local count = redis.call("hincrby", KEYS[1], ARGV[1], -1)
    if count <= 0 then
        redis.call("hdel", KEYS[1], ARGV[1])
        redis.call("publish", KEYS[2], "unlock")
        return 2
    end
    return 1
end
return 0
`

	result, err := s.rdb.Eval(ctx, script, []string{lockKey, lockKey + ":unlock"}, lockValue).Result()
	if err != nil {
		return err
	}
	if result.(int64) == 0 {
		return errors.New("释放锁失败，可能锁已过期或已被释放")
	}
	if result.(int64) == 2 {
		s.stopWatchDog(lockKey)
	}

	// 锁完全释放后，停止对应的 Watch Dog
	// 注意：Lua脚本中count<=0时才删除并publish，所以这里需要判断是否完全释放
	// 由于Lua返回1表示成功，但无法知道是重入减少还是完全释放
	// 我们通过检查Redis中是否还存在该锁来判断
	exists, _ := s.rdb.HExists(ctx, lockKey, lockValue).Result()
	if !exists {
		s.stopWatchDog(lockKey)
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
	// 获取Redis分布式锁（可重入，带阻塞等待）
	lockValue, err := s.AcquireReentrantLockWithRetry(ctx, userID, voucherID, 10*time.Second)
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

	// 查询秒杀券信息（普通查询，无需 FOR UPDATE）
	var seckill model.SeckillVoucher
	if err := s.db.WithContext(ctx).First(&seckill, "voucher_id = ?", voucherID).Error; err != nil {
		return 0, err
	}

	// 判断秒杀时间
	now := time.Now()
	if now.Before(*seckill.BeginTime) {
		return 0, errors.New("秒杀尚未开始")
	}
	if now.After(*seckill.EndTime) {
		return 0, errors.New("秒杀已经结束")
	}

	// 事务：一人一单校验 + 原子扣库存 + 创建订单
	// 此时已持有Redis锁，同一用户的请求串行，一人一单天然满足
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
