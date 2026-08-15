package utils

import (
	"fmt"
	"math/rand"
	"sync/atomic"
	"time"
)

var orderSequence int64

func GenerateCode() string {
	// 生成0-999999之间的随机整数
	code := rand.Intn(1000000)

	// 格式化为6位字符串，不足部分前面补0
	return fmt.Sprintf("%06d", code)
}

func RandomUUID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", value[0:4], value[4:6], value[6:8], value[8:10], value[10:16]), nil
}

// GenerateOrderID 生成唯一订单ID（时间戳+全局序列号+用户ID后4位）
func GenerateOrderID(userID int64) int64 {
	now := time.Now().UnixMilli()
	seq := atomic.AddInt64(&orderSequence, 1) % 10000
	userSuffix := userID % 10000
	return now*100000000 + seq*10000 + userSuffix
}
