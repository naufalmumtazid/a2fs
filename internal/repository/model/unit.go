package model

// Unit represents a unit of measurement used by facts.
type Unit struct {
	ID   int32  `gorm:"primaryKey;autoIncrement" json:"id"`
	Code string `gorm:"size:50;not null;uniqueIndex" json:"code"`
}

func (Unit) TableName() string { return "units" }
