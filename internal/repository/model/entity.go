package model

// Entity represents a company that files XBRL reports.
type Entity struct {
	ID   int32  `gorm:"primaryKey;autoIncrement" json:"id"`
	Code string `gorm:"size:10;not null;uniqueIndex" json:"code"`
	Name string `gorm:"size:255;not null" json:"name"`
}

func (Entity) TableName() string { return "entities" }
