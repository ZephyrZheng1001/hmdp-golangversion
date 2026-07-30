package model

import "time"

type User struct {
	ID         int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	Phone      *string    `json:"phone,omitempty"`
	Password   *string    `json:"password,omitempty"`
	NickName   *string    `json:"nickName,omitempty"`
	Icon       *string    `json:"icon,omitempty"`
	CreateTime *time.Time `gorm:"autoCreateTime" json:"createTime,omitempty"`
	UpdateTime *time.Time `gorm:"autoUpdateTime" json:"updateTime,omitempty"`
}

func (User) TableName() string { return "tb_user" }
