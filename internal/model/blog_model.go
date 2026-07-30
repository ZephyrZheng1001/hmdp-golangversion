package model

import "time"

func (Blog) TableName() string { return "tb_blog" }

type Blog struct {
	ID         int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	ShopID     *int64     `json:"shopId,omitempty"`
	UserID     *int64     `json:"userId,omitempty"`
	Icon       *string    `gorm:"-" json:"icon,omitempty"`
	Name       *string    `gorm:"-" json:"name,omitempty"`
	IsLike     *bool      `gorm:"-" json:"isLike,omitempty"`
	Title      *string    `json:"title,omitempty"`
	Images     *string    `json:"images,omitempty"`
	Content    *string    `json:"content,omitempty"`
	Liked      *int       `gorm:"default:0" json:"liked,omitempty"`
	Comments   *int       `json:"comments,omitempty"`
	CreateTime *time.Time `gorm:"autoCreateTime" json:"createTime,omitempty"`
	UpdateTime *time.Time `gorm:"autoUpdateTime" json:"updateTime,omitempty"`
}
