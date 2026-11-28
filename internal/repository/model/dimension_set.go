package model

// DimensionSet represents a raw combination of XBRL dimensions.
type DimensionSet struct {
	ID  int32  `gorm:"primaryKey;autoIncrement" json:"id"`
	Raw string `gorm:"type:text;not null;uniqueIndex" json:"raw"`
}

func (DimensionSet) TableName() string { return "dimension_sets" }
