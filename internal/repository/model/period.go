package model

import "time"

// Period represents an instant or duration time period.
type Period struct {
	ID         int32      `gorm:"primaryKey;autoIncrement" json:"id"`
	PeriodType string     `gorm:"size:10;not null;check:period_type IN ('instant','duration')" json:"periodType"`
	StartDate  *time.Time `gorm:"type:date" json:"startDate,omitempty"`
	EndDate    time.Time  `gorm:"type:date;not null" json:"endDate"`
}

func (Period) TableName() string { return "periods" }
