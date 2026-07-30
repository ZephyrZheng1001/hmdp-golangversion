package model

import "time"

func (Shop) TableName() string { return "tb_shop" }

type Shop struct {
	ID         int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	Name       *string    `json:"name,omitempty"`
	TypeID     *int64     `json:"typeId,omitempty"`
	Images     *string    `json:"images,omitempty"`
	Area       *string    `json:"area,omitempty"`
	Address    *string    `json:"address,omitempty"`
	X          *float64   `json:"x,omitempty"`
	Y          *float64   `json:"y,omitempty"`
	AvgPrice   *int64     `json:"avgPrice,omitempty"`
	Sold       *int       `json:"sold,omitempty"`
	Comments   *int       `json:"comments,omitempty"`
	Score      *int       `json:"score,omitempty"`
	OpenHours  *string    `json:"openHours,omitempty"`
	CreateTime *time.Time `gorm:"autoCreateTime" json:"createTime,omitempty"`
	UpdateTime *time.Time `gorm:"autoUpdateTime" json:"updateTime,omitempty"`
	Distance   *float64   `gorm:"-" json:"distance,omitempty"`
}
