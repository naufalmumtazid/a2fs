package model

// JSONMap represents JSON data stored in a PostgreSQL jsonb column.
type JSONMap map[string]any

func (JSONMap) GormDataType() string { return "jsonb" }
