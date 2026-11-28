package model

// Fact represents one numeric or textual XBRL fact.
type Fact struct {
	ID             int64   `gorm:"primaryKey;autoIncrement" json:"id"`
	FilingID       int64   `gorm:"not null;index:idx_facts_filing;uniqueIndex:idx_fact_identity,priority:1" json:"filingId"`
	ConceptID      int32   `gorm:"not null;index:idx_facts_concept,priority:1;uniqueIndex:idx_fact_identity,priority:2" json:"conceptId"`
	PeriodID       int32   `gorm:"not null;index:idx_facts_concept,priority:2;uniqueIndex:idx_fact_identity,priority:3" json:"periodId"`
	DimensionSetID *int32  `gorm:"uniqueIndex:idx_fact_identity,priority:4" json:"dimensionSetId,omitempty"`
	UnitID         *int32  `json:"unitId,omitempty"`
	ValueNumeric   *string `gorm:"type:numeric(28,4)" json:"valueNumeric,omitempty"`
	ValueText      *string `gorm:"type:text" json:"valueText,omitempty"`

	Filing       Filing        `gorm:"foreignKey:FilingID;references:ID" json:"filing,omitempty"`
	Concept      Concept       `gorm:"foreignKey:ConceptID;references:ID" json:"concept,omitempty"`
	Period       Period        `gorm:"foreignKey:PeriodID;references:ID" json:"period,omitempty"`
	DimensionSet *DimensionSet `gorm:"foreignKey:DimensionSetID;references:ID" json:"dimensionSet,omitempty"`
	Unit         *Unit         `gorm:"foreignKey:UnitID;references:ID" json:"unit,omitempty"`
	Category string `gorm:"size:30;not null" json:"category"`
}

func (Fact) TableName() string { return "facts" }
