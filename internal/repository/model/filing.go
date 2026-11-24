package model

import "time"

type Filing struct {
	ID           uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	EmitenCode   string    `gorm:"column:emiten_code;type:text;not null;uniqueIndex:uq_filing_emiten_year_quarter,priority:1"`
	FiscalYear   int       `gorm:"column:fiscal_year;not null;uniqueIndex:uq_filing_emiten_year_quarter,priority:2"`
	Quarter      string    `gorm:"column:quarter;type:text;not null;check:quarter IN ('Q1','Q2','Q3','FY');uniqueIndex:uq_filing_emiten_year_quarter,priority:3"`
	PeriodEnd    time.Time `gorm:"column:period_end;type:date;not null"`
	Template     string    `gorm:"column:template;type:text;not null;default:unknown"`
	Roles        []string  `gorm:"column:roles;type:text[]"`
	SourceURL    *string   `gorm:"column:source_url;type:text"`
	SourceSHA256 *string   `gorm:"column:source_sha256;type:text"`
	LoadedAt     time.Time `gorm:"column:loaded_at;type:timestamptz;not null;default:CURRENT_TIMESTAMP"`

	Emiten Emiten `gorm:"foreignKey:EmitenCode;references:Code"`
}

func (Filing) TableName() string { return "filing" }
