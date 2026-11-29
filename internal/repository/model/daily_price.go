package model

import "time"

// DailyPrice stores one OHLCV candle for an entity.
type DailyPrice struct {
	EntityID  int32     `gorm:"primaryKey;autoIncrement:false" json:"entity_id"`
	TradeDate time.Time `gorm:"primaryKey;type:date" json:"trade_date"`
	Open      float64   `gorm:"type:numeric(18,4);not null" json:"open"`
	High      float64   `gorm:"type:numeric(18,4);not null" json:"high"`
	Low       float64   `gorm:"type:numeric(18,4);not null" json:"low"`
	Close     float64   `gorm:"type:numeric(18,4);not null" json:"close"`
	AdjClose  *float64  `gorm:"type:numeric(18,4)" json:"adj_close,omitempty"`
	Volume    int64     `gorm:"not null" json:"volume"`
}

func (DailyPrice) TableName() string { return "daily_prices" }
