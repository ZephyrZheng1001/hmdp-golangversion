package service

import (
	"context"
	"errors"
	"fmt"
	"gin_study/internal/model"
	"gin_study/internal/utils"
	"strconv"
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
					utils.Log.Warn("watchdog 续期错误", "key", lockKey, "err", err)
					return
				}
				if !ok {
					utils.Log.Warn("watchdog 续期停止，锁已不存在", "key", lockKey)
					return
				}
				utils.Log.Debug("watchdog 续期成功", "key", lockKey)
			case <-holder.stopChan:
				utils.Log.Debug("watchdog 收到停止信号", "key", lockKey)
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

// AsyncSecKillVoucher 异步秒杀：Redis Lua原子脚本预扣库存 + 异步下单
// 返回 0=成功（已放入异步队列）, 1=库存不足, 2=重复下单
func (s *VoucherService) AsyncSecKillVoucher(ctx context.Context, userID int64, voucherID int64) (int64, error) {
	// 1. 执行Lua脚本：原子判断库存、一人一单、扣库存、记录用户
	script := `
local stockKey = KEYS[1]
local orderSetKey = KEYS[2]
local userId = ARGV[1]
local voucherId = ARGV[2]

-- 判断库存
local stock = redis.call("get", stockKey)
if stock == false or tonumber(stock) <= 0 then
    return 1
end

-- 判断用户是否已下单
local exists = redis.call("sismember", orderSetKey, userId)
if exists == 1 then
    return 2
end

-- 扣减库存
redis.call("decr", stockKey)

-- 将用户存入已下单集合
redis.call("sadd", orderSetKey, userId)

return 0
`
	stockKey := fmt.Sprintf(utils.SeckillStockKeyPrefix+"%d", voucherID)
	orderSetKey := fmt.Sprintf("seckill:order:set:%d", voucherID)

	result, err := s.rdb.Eval(ctx, script, []string{stockKey, orderSetKey}, userID, voucherID).Result()
	if err != nil {
		return 0, err
	}

	code := result.(int64)
	if code == 1 {
		return 0, errors.New("库存不足")
	}
	if code == 2 {
		return 0, errors.New("不能重复下单")
	}

	// 2. 生成订单ID，放入异步队列（Redis Stream）
	orderID := utils.GenerateOrderID(userID)
	streamKey := "stream:orders"
	msg := map[string]interface{}{
		"orderId":   orderID,
		"userId":    userID,
		"voucherId": voucherID,
	}
	if err := s.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: streamKey,
		Values: msg,
	}).Err(); err != nil {
		// 队列写入失败，回滚Redis库存和下单记录
		s.rdb.Incr(ctx, stockKey)
		s.rdb.SRem(ctx, orderSetKey, userID)
		return 0, fmt.Errorf("异步队列写入失败: %w", err)
	}

	return orderID, nil
}

// StartAsyncOrderConsumer 启动异步订单消费者（后台协程）
func (s *VoucherService) StartAsyncOrderConsumer(ctx context.Context) {
	go s.consumeOrderStream(ctx)
}

func (s *VoucherService) consumeOrderStream(ctx context.Context) {
	streamKey := "stream:orders"
	groupName := "order-consumers"
	consumerName := "consumer-" + uuid.New().String()

	// 创建消费者组（如果不存在）
	_ = s.rdb.XGroupCreateMkStream(ctx, streamKey, groupName, "0").Err()

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		// 读取消息（阻塞5秒）
		streams, err := s.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    groupName,
			Consumer: consumerName,
			Streams:  []string{streamKey, ">"},
			Count:    10,
			Block:    5 * time.Second,
		}).Result()
		if err != nil {
			if err != redis.Nil {
				utils.Log.Warn("异步消费者读取Stream失败", "err", err)
			}
			continue
		}

		for _, stream := range streams {
			for _, msg := range stream.Messages {
				orderIDStr := msg.Values["orderId"].(string)
				userID, _ := strconv.ParseInt(msg.Values["userId"].(string), 10, 64)
				voucherID, _ := strconv.ParseInt(msg.Values["voucherId"].(string), 10, 64)
				orderID, _ := strconv.ParseInt(orderIDStr, 10, 64)

				// 同步写入数据库
				if err := s.createOrderInDB(ctx, orderID, userID, voucherID); err != nil {
					utils.Log.Warn("异步消费者创建订单失败", "orderId", orderIDStr, "err", err)
					// 可以选择重试或放入死信队列
					continue
				}

				// 确认消息
				s.rdb.XAck(ctx, streamKey, groupName, msg.ID)
				utils.Log.Info("异步消费者订单创建成功", "orderId", orderIDStr)
			}
		}
	}
}

func (s *VoucherService) createOrderInDB(ctx context.Context, orderID, userID, voucherID int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 扣减DB库存
		result := tx.Model(&model.SeckillVoucher{}).
			Where("voucher_id = ? AND stock > 0", voucherID).
			UpdateColumn("stock", gorm.Expr("stock - 1"))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("DB库存不足")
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
			utils.Log.Warn("释放分布式锁失败", "err", releaseErr)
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
	orderID := utils.GenerateOrderID(userID)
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
