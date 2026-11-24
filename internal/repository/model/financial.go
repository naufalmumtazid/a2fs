package model

import "time"

type Financial struct {
	EmitenCode string    `gorm:"column:emiten_code;primaryKey;type:text"`
	FiscalYear int       `gorm:"column:fiscal_year;primaryKey"`
	Quarter    string    `gorm:"column:quarter;primaryKey;type:text"`
	PeriodEnd  time.Time `gorm:"column:period_end;type:date;not null"`
	MetricCode string    `gorm:"column:metric_code;primaryKey;type:text"`
	Value      *string   `gorm:"column:value;type:numeric"`
	Unit       *string   `gorm:"column:unit;type:text"`
	FilingID   *uint64   `gorm:"column:filing_id"`

	Emiten    Emiten `gorm:"foreignKey:EmitenCode;references:Code"`
	Metric    Metric `gorm:"foreignKey:MetricCode;references:Code"`
	FilingRef Filing `gorm:"foreignKey:FilingID;references:ID"`
}

func (Financial) TableName() string { return "financials" }
