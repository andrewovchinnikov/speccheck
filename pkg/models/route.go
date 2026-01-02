package models

// Route представляет HTTP-роут, найденный в коде или спецификации
type Route struct {
	Path      string `json:"path"`                // Путь роута
	Method    string `json:"method"`             // HTTP метод
	Framework string `json:"framework,omitempty"` // Фреймворк (net/http, chi, gin, fiber)
	File      string `json:"file,omitempty"`     // Файл, где найден роут
	Line      int    `json:"line,omitempty"`     // Номер строки
}

// RoutesFile представляет структуру файла routes.json
type RoutesFile struct {
	Routes []Route `json:"routes"` // Список роутов
}

