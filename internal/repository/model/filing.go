package model

import "time"

// Filing represents one entity filing for a fiscal period/report type.
type Filing struct {
	ID         int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	EntityID   int32     `gorm:"not null;uniqueIndex:idx_filing_identity,priority:1" json:"entityId"`
	FiscalYear int16     `gorm:"not null;uniqueIndex:idx_filing_identity,priority:2" json:"fiscalYear"`
	ReportType string    `gorm:"size:5;not null;check:report_type IN ('Q1','Q2','Q3','Q4');uniqueIndex:idx_filing_identity,priority:3" json:"reportType"`
	PeriodEnd  time.Time `gorm:"type:date;not null" json:"periodEnd"`

	Entity Entity `gorm:"foreignKey:EntityID;references:ID" json:"entity,omitempty"`
}

func (Filing) TableName() string { return "filings" }
