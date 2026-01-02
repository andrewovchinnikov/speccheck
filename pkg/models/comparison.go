package models

// ComparisonResult содержит результаты сравнения спецификации, кода и живого API
type ComparisonResult struct {
	SpecOnly   []Route `json:"spec_only"`  // Роуты только в OpenAPI спецификации
	CodeOnly   []Route `json:"code_only"`  // Роуты только в коде
	LiveOnly   []Route `json:"live_only"`  // Роуты только в живом API
	AllMatch   []Route `json:"all_match"`  // Роуты присутствуют во всех трёх источниках
	Mismatches []Route `json:"mismatches"` // Роуты с несоответствиями
}

// RouteKey используется для сравнения роутов
type RouteKey struct {
	Method string // HTTP метод
	Path   string // Путь роута
}
