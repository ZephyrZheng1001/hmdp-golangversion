package model

import "time"

type SeckillVoucher struct {
	VoucherID  int64      `gorm:"primaryKey;column:voucher_id" json:"voucherId"`
	Stock      *int       `json:"stock,omitempty"`
	CreateTime *time.Time `gorm:"autoCreateTime" json:"createTime,omitempty"`
	BeginTime  *time.Time `json:"beginTime,omitempty"`
	EndTime    *time.Time `json:"endTime,omitempty"`
	UpdateTime *time.Time `gorm:"autoUpdateTime" json:"updateTime,omitempty"`
}

func (SeckillVoucher) TableName() string { return "tb_seckill_voucher" }
