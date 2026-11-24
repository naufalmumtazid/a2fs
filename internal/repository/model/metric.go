package model

type RoleTemplate struct {
	RoleCode string `gorm:"column:role_code;primaryKey;type:text"`
	Template string `gorm:"column:template;type:text;not null"`
}

func (RoleTemplate) TableName() string { return "role_template" }

type Metric struct {
	Code   string  `gorm:"column:code;primaryKey;type:text"`
	NameID *string `gorm:"column:name_id;type:text"`
	NameEN *string `gorm:"column:name_en;type:text"`
	Kind   string  `gorm:"column:kind;type:text;not null;check:kind IN ('flow','stock')"`
}

func (Metric) TableName() string { return "metric" }

type MetricComponent struct {
	MetricCode string `gorm:"column:metric_code;primaryKey;type:text"`
	Concept    string `gorm:"column:concept;primaryKey;type:text"`

	Metric Metric `gorm:"foreignKey:MetricCode;references:Code"`
}

func (MetricComponent) TableName() string { return "metric_component" }
