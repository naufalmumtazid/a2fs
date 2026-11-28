package model

// Namespace represents an XBRL taxonomy namespace URI.
type Namespace struct {
	ID  int32  `gorm:"primaryKey;autoIncrement" json:"id"`
	URI string `gorm:"column:uri;size:255;not null;uniqueIndex" json:"uri"`
}

func (Namespace) TableName() string { return "namespaces" }
