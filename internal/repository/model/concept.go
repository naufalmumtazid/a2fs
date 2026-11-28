package model

// Concept represents a taxonomy concept in a namespace.
type Concept struct {
	ID          int32  `gorm:"primaryKey;autoIncrement" json:"id"`
	NamespaceID int32  `gorm:"not null;uniqueIndex:idx_concept_namespace_name,priority:1" json:"namespaceId"`
	Name        string `gorm:"size:255;not null;uniqueIndex:idx_concept_namespace_name,priority:2" json:"name"`

	Namespace Namespace `gorm:"foreignKey:NamespaceID;references:ID" json:"namespace,omitempty"`
}

func (Concept) TableName() string { return "concepts" }
