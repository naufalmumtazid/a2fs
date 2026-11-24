package model

type Concept struct {
	Name string `gorm:"column:name;primaryKey;type:text"`
}

func (Concept) TableName() string { return "concept" }

type ConceptLabel struct {
	Concept string  `gorm:"column:concept;primaryKey;type:text"`
	Lang    string  `gorm:"column:lang;primaryKey;type:text"`
	Label   *string `gorm:"column:label;type:text"`

	ConceptRef Concept `gorm:"foreignKey:Concept;references:Name"`
}

func (ConceptLabel) TableName() string { return "concept_label" }
