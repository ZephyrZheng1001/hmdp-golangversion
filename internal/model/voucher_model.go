package model

import "time"

type Voucher struct {
	ID          int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	ShopID      *int64     `json:"shopId,omitempty"`
	Title       *string    `json:"title,omitempty"`
	SubTitle    *string    `json:"subTitle,omitempty"`
	Rules       *string    `json:"rules,omitempty"`
	PayValue    *int64     `json:"payValue,omitempty"`
	ActualValue *int64     `json:"actualValue,omitempty"`
	Type        *int       `gorm:"default:0" json:"type,omitempty"`
	Status      *int       `gorm:"default:1" json:"status,omitempty"`
	Stock       *int       `gorm:"->;-:migration" json:"stock,omitempty"`
	BeginTime   *time.Time `gorm:"->;-:migration" json:"beginTime,omitempty"`
	EndTime     *time.Time `gorm:"->;-:migration" json:"endTime,omitempty"`
	CreateTime  *time.Time `gorm:"autoCreateTime" json:"createTime,omitempty"`
	UpdateTime  *time.Time `gorm:"autoUpdateTime" json:"updateTime,omitempty"`
}

func (Voucher) TableName() string { return "tb_voucher" }
