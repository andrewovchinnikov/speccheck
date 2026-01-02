package models

// ComparisonResult содержит результаты сравнения спецификации, кода и живого API
type ComparisonResult struct {
	SpecOnly   []Route        `json:"spec_only"`  // Роуты только в OpenAPI спецификации
	CodeOnly   []Route        `json:"code_only"`  // Роуты только в коде
	LiveOnly   []Route        `json:"live_only"`  // Роуты только в живом API
	AllMatch   []Route        `json:"all_match"`  // Роуты присутствуют во всех трёх источниках
	Mismatches []MismatchInfo `json:"mismatches"` // Роуты с несоответствиями
}

// MismatchInfo содержит информацию о несоответствии роута
type MismatchInfo struct {
	Route          Route    `json:"route"`           // Роут
	InSpec         bool     `json:"in_spec"`         // Присутствует в спецификации
	InCode         bool     `json:"in_code"`         // Присутствует в коде
	InLive         bool     `json:"in_live"`         // Присутствует в живом API
	Reason         string   `json:"reason"`          // Причина несоответствия
	ValidationErrs []string `json:"validation_errs"` // Ошибки валидации формата ответа
}

// RouteKey используется для сравнения роутов
type RouteKey struct {
	Method string // HTTP метод
	Path   string // Путь роута
}
