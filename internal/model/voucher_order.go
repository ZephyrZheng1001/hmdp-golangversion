package model

import "time"

type VoucherOrder struct {
	ID         int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID     int64      `json:"userId"`
	VoucherID  int64      `json:"voucherId"`
	PayType    int        `gorm:"default:1" json:"payType"`
	Status     int        `gorm:"default:1" json:"status"`
	CreateTime time.Time  `gorm:"autoCreateTime" json:"createTime,omitempty"`
	PayTime    *time.Time `json:"payTime,omitempty"`
	UseTime    *time.Time `json:"useTime,omitempty"`
	RefundTime *time.Time `json:"refundTime,omitempty"`
	UpdateTime time.Time  `gorm:"autoUpdateTime" json:"updateTime,omitempty"`
}

func (VoucherOrder) TableName() string { return "tb_voucher_order" }
