# Поддержка разных фреймворков - Резюме реализации

## Текущее состояние

### 1. Плагинная архитектура

**Структура:**
```
internal/extractor/frameworks/
├── interface.go    # Интерфейс FrameworkExtractor
├── registry.go     # Регистрация экстракторов
├── common.go       # Общие утилиты (IsDynamicPath, CombinePaths, FindFunctionByName)
├── constants.go    # Константы для всех фреймворков
├── nested.go       # Общая логика для вложенных роутов
├── nethttp.go      # Экстрактор для net/http
├── chi.go          # Экстрактор для Chi
└── gin.go          # Экстрактор для Gin
```

### 2. Интерфейс FrameworkExtractor

```go
type FrameworkExtractor interface {
    Name() string
    CanExtract(call *ast.CallExpr, fset *token.FileSet) bool
    ExtractRoutes(call *ast.CallExpr, fset *token.FileSet, filePath string, allNodes map[string]*ast.File) []models.Route
}
```

### 3. Реализованные экстракторы

#### ✅ net/http
- Поддержка `http.HandleFunc()` и `mux.HandleFunc()`
- Определение методов из `switch r.Method`
- Создание отдельного роута для каждого метода

#### ✅ Chi
- Поддержка методов: `Get()`, `Post()`, `Put()`, `Delete()`, `Patch()`, `Head()`, `Options()`
- Поддержка вложенных роутов через `Route()`
- Параметры пути: `{id}` (уже в OpenAPI формате)

#### ✅ Gin
- Поддержка методов: `GET()`, `POST()`, `PUT()`, `DELETE()`, `PATCH()`, `HEAD()`, `OPTIONS()`
- Поддержка групп через `Group()`
- Преобразование формата путей: `:id` → `{id}`

### 4. Регистрация экстракторов

```go
func init() {
    RegisterExtractor(&NetHTTPExtractor{})
    RegisterExtractor(&ChiExtractor{})
    RegisterExtractor(&GinExtractor{})
    // Можно добавить другие экстракторы:
    // RegisterExtractor(&FiberExtractor{})
    // RegisterExtractor(&EchoExtractor{})
}
```

### 5. Интеграция в основной extractor

Основной `extractor.go` использует систему экстракторов:

```go
// Пытаемся извлечь роуты через зарегистрированные экстракторы фреймворков
fileRoutes := frameworks.ExtractFromCall(x, fset, filePath, allNodes)
```

### 6. Общие утилиты

В `common.go` вынесены общие функции:
- `IsDynamicPath()` — проверка динамических путей
- `CombinePaths()` — объединение базового и вложенного пути
- `FindFunctionByName()` — поиск функции по имени в AST

В `nested.go` реализована общая логика для вложенных роутов:
- `extractNestedRoutesFromCallback()` — извлечение роутов из функций-колбэков
- `normalizePathForFramework()` — нормализация путей для разных фреймворков

## Как это работает

1. **Обход AST** — основной extractor находит все вызовы функций
2. **Проверка экстракторов** — каждый экстрактор проверяет, может ли он обработать вызов
3. **Извлечение роутов** — первый подходящий экстрактор извлекает роуты
4. **Результат** — все роуты объединяются и возвращаются

## Преимущества

1. ✅ **Расширяемость** — легко добавить новый фреймворк
2. ✅ **Модульность** — код для каждого фреймворка изолирован
3. ✅ **Обратная совместимость** — старый код net/http продолжает работать
4. ✅ **Тестируемость** — каждый экстрактор можно тестировать отдельно

## Как добавить новый фреймворк

1. Создать новый файл в `frameworks/` (например, `fiber.go`)
2. Реализовать интерфейс `FrameworkExtractor`
3. Зарегистрировать в `registry.go`:
   ```go
   RegisterExtractor(&FiberExtractor{})
   ```

## Примеры использования

### Chi
```go
r := chi.NewRouter()
r.Get("/users", handler)        // → GET /users
r.Post("/users", handler)       // → POST /users
r.Route("/users", func(r chi.Router) {
    r.Get("/{id}", handler)      // → GET /users/{id}
})
```

### Gin
```go
r := gin.Default()
r.GET("/users", handler)         // → GET /users
r.POST("/users", handler)        // → POST /users
r.Group("/api/v1", func(g *gin.RouterGroup) {
    g.GET("/users/:id", handler) // → GET /api/v1/users/{id}
})
```

## Текущий статус

- ✅ Архитектура реализована и работает
- ✅ net/http полностью поддерживается
- ✅ Chi полностью поддерживается (включая вложенные роуты через `Route()`)
- ✅ Gin полностью поддерживается (включая группы через `Group()`)
- ⚠️ Fiber и Echo можно добавить аналогично (закомментированы в registry.go)

## Особенности реализации

### Общие константы
Все константы вынесены в `constants.go`:
- HTTP методы (GET, POST, PUT, DELETE, и т.д.)
- Имена фреймворков
- Имена методов для каждого фреймворка
- Минимальное количество аргументов

### Обработка вложенных роутов
Общая функция `extractNestedRoutesFromCallback()` используется для:
- Chi: `Route()` с вложенными роутами
- Gin: `Group()` с вложенными роутами

### Нормализация путей
Автоматическое преобразование форматов:
- Gin: `:id` → `{id}` (OpenAPI формат)
- Chi: `{id}` (уже в правильном формате)

## Следующие шаги (опционально)

1. Добавить Fiber экстрактор (аналогично Gin)
2. Добавить Echo экстрактор (аналогично Gin)
3. Добавить тесты для каждого экстрактора
4. Улучшить определение типов переменных (для более точного определения фреймворка)

