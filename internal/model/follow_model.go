package model

import "time"

type Follow struct {
	ID           int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID       uint64    `gorm:"uniqueIndex:uk_user_follow" json:"userId"`
	FollowUserID uint64    `gorm:"uniqueIndex:uk_user_follow" json:"followUserId"`
	CreateTime   time.Time `gorm:"autoCreateTime" json:"createTime,omitempty"`
}

func (Follow) TableName() string { return "tb_follow" }
