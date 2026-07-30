package model

import "time"

type ShopType struct {
	ID         int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	Name       *string    `json:"name,omitempty"`
	Icon       *string    `json:"icon,omitempty"`
	Sort       *int       `json:"sort,omitempty"`
	CreateTime *time.Time `json:"-"`
	UpdateTime *time.Time `json:"-"`
}

func (ShopType) TableName() string { return "tb_shop_type" }
