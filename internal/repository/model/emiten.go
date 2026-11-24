package model

type Emiten struct {
	Code string  `gorm:"column:code;primaryKey;type:text"`
	Name *string `gorm:"column:name;type:text"`
}

func (Emiten) TableName() string { return "emiten" }
