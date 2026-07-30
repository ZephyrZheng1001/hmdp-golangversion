package model

import "time"

type UserInfo struct {
	UserID     int64      `gorm:"primaryKey;column:user_id" json:"userId"`
	City       *string    `json:"city,omitempty"`
	Introduce  *string    `json:"introduce,omitempty"`
	Fans       *int       `json:"fans,omitempty"`
	Followee   *int       `json:"followee,omitempty"`
	Gender     *bool      `json:"gender,omitempty"`
	Birthday   *time.Time `gorm:"type:date" json:"birthday,omitempty"`
	Credits    *int       `json:"credits,omitempty"`
	Level      *bool      `json:"level,omitempty"`
	CreateTime *time.Time `gorm:"autoCreateTime" json:"createTime,omitempty"`
	UpdateTime *time.Time `gorm:"autoUpdateTime" json:"updateTime,omitempty"`
}

func (UserInfo) TableName() string { return "tb_user_info" }
