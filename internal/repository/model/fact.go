package model

import "time"

type Fact struct {
	ID          uint64     `gorm:"column:id;primaryKey;autoIncrement"`
	FilingID    uint64     `gorm:"column:filing_id;not null;index:idx_fact_filing_concept,priority:1"`
	Concept     string     `gorm:"column:concept;type:text;not null;index:idx_fact_filing_concept,priority:2;index:idx_fact_concept_period,priority:1"`
	PeriodStart *time.Time `gorm:"column:period_start;type:date"`
	PeriodEnd   time.Time  `gorm:"column:period_end;type:date;not null;index:idx_fact_concept_period,priority:2"`
	Unit        *string    `gorm:"column:unit;type:text"`
	Value       string     `gorm:"column:value;type:numeric;not null"`
	Decimals    *int       `gorm:"column:decimals"`
	Dimensions  JSONMap    `gorm:"column:dimensions;type:jsonb;not null;default:'{}';serializer:json;index:idx_fact_dims_gin,type:gin"`

	Filing Filing `gorm:"foreignKey:FilingID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

func (Fact) TableName() string { return "fact" }
