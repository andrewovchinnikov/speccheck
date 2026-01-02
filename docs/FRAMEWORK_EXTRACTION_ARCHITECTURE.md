# Архитектура поддержки разных фреймворков в extractor

## Текущее состояние

**Поддерживается:**
- ✅ `net/http` — `http.HandleFunc()`, `mux.HandleFunc()`
  - Определение методов из `switch r.Method` в handler функциях
  - Создание отдельного роута для каждого метода
- ✅ Chi — `r.Get()`, `r.Post()`, `r.Put()`, `r.Delete()`, `r.Patch()`, `r.Head()`, `r.Options()`
  - Поддержка вложенных роутов через `r.Route()`
  - Параметры пути: `{id}` (уже в OpenAPI формате)
- ✅ Gin — `r.GET()`, `r.POST()`, `r.PUT()`, `r.DELETE()`, `r.PATCH()`, `r.HEAD()`, `r.OPTIONS()`
  - Поддержка групп через `r.Group()`
  - Автоматическое преобразование формата путей: `:id` → `{id}`

**Не поддерживается (можно добавить):**
- ⚠️ Fiber — `app.Get()`, `app.Post()`, `app.Group()` (закомментирован в registry.go)
- ⚠️ Echo — `e.GET()`, `e.POST()` (закомментирован в registry.go)

## Предлагаемая архитектура

### Подход: Плагинная система с регистрацией экстракторов

**Идея:** Каждый фреймворк имеет свой экстрактор, который регистрируется в системе.

### Структура

```
internal/extractor/
├── extractor.go          # Основная логика, использует frameworks.ExtractFromCall()
├── writer.go            # Сохранение/загрузка роутов
└── frameworks/          # Экстракторы для разных фреймворков
    ├── interface.go     # Интерфейс FrameworkExtractor
    ├── registry.go      # Регистрация и вызов экстракторов
    ├── common.go        # Общие утилиты (IsDynamicPath, CombinePaths, FindFunctionByName)
    ├── constants.go     # Константы для всех фреймворков
    ├── nested.go        # Общая логика для вложенных роутов
    ├── nethttp.go       # Экстрактор для net/http
    ├── chi.go           # Экстрактор для Chi
    └── gin.go           # Экстрактор для Gin
```

## Интерфейс FrameworkExtractor

```go
// FrameworkExtractor интерфейс для извлечения роутов из разных фреймворков
type FrameworkExtractor interface {
    // Name возвращает имя фреймворка
    Name() string
    
    // CanExtract проверяет, может ли экстрактор обработать этот вызов
    CanExtract(call *ast.CallExpr, fset *token.FileSet) bool
    
    // ExtractRoutes извлекает роуты из вызова функции
    // allNodes используется для поиска функций и анализа вложенных структур
    ExtractRoutes(call *ast.CallExpr, fset *token.FileSet, filePath string, allNodes map[string]*ast.File) []models.Route
}
```

## Реализация для каждого фреймворка

### 1. net/http (уже реализован, нужно рефакторить)

**Паттерны:**
```go
http.HandleFunc("/path", handler)
mux.HandleFunc("/path", handler)
```

**Особенности:**
- Методы определяются из `switch r.Method` в handler
- Один handler может обрабатывать несколько методов

### 2. Chi

**Паттерны:**
```go
r := chi.NewRouter()
r.Get("/users", handler)
r.Post("/users", handler)
r.Route("/users", func(r chi.Router) {
    r.Get("/", handler)
    r.Get("/{id}", handler)
})
```

**Особенности:**
- Методы указаны явно в названии функции (`Get`, `Post`)
- Поддержка вложенных роутов через `Route()`
- Параметры пути: `{id}`

**Реализация:**
```go
type ChiExtractor struct{}

func (e *ChiExtractor) Name() string {
    return "chi"
}

func (e *ChiExtractor) CanExtract(call *ast.CallExpr, fset *token.FileSet) bool {
    if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
        // Проверяем методы: Get, Post, Put, Delete, Patch, Head, Options
        methodNames := []string{"Get", "Post", "Put", "Delete", "Patch", "Head", "Options", "Route"}
        for _, name := range methodNames {
            if sel.Sel.Name == name {
                // Проверяем, что это вызов на chi.Router
                if ident, ok := sel.X.(*ast.Ident); ok {
                    // Проверяем тип переменной (нужен анализ типов)
                    return true // Упрощенно
                }
            }
        }
    }
    return false
}

func (e *ChiExtractor) ExtractRoutes(call *ast.CallExpr, fset *token.FileSet, filePath string, allNodes map[string]*ast.File) []models.Route {
    var routes []models.Route
    
    sel := call.Fun.(*ast.SelectorExpr)
    methodName := sel.Sel.Name
    
    // Определяем HTTP метод из имени функции
    httpMethod := chiMethodToHTTP(methodName)
    if httpMethod == "" {
        return routes
    }
    
    // Извлекаем путь
    if len(call.Args) > 0 {
        if pathLit, ok := call.Args[0].(*ast.BasicLit); ok && pathLit.Kind == token.STRING {
            path := strings.Trim(pathLit.Value, `"`)
            
            routes = append(routes, models.Route{
                Path:      path,
                Method:    httpMethod,
                Framework: "chi",
                File:      filePath,
                Line:      fset.Position(call.Pos()).Line,
            })
        }
    }
    
    // Обработка Route() для вложенных роутов
    if methodName == "Route" {
        // Анализируем функцию-колбэк для извлечения вложенных роутов
        routes = append(routes, e.extractNestedRoutes(call, fset, filePath, allNodes)...)
    }
    
    return routes
}
```

### 3. Gin

**Паттерны:**
```go
r := gin.Default()
r.GET("/users", handler)
r.POST("/users", handler)
r.Group("/api/v1", func(g *gin.RouterGroup) {
    g.GET("/users", handler)
})
```

**Особенности:**
- Методы в верхнем регистре: `GET`, `POST`
- Поддержка групп через `Group()`
- Параметры пути: `:id` (двоеточие)

**Реализация:**
```go
type GinExtractor struct{}

func (e *GinExtractor) Name() string {
    return "gin"
}

func (e *GinExtractor) CanExtract(call *ast.CallExpr, fset *token.FileSet) bool {
    if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
        methodNames := []string{"GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS", "Group", "Any"}
        for _, name := range methodNames {
            if sel.Sel.Name == name {
                // Проверяем, что это вызов на gin.Engine или gin.RouterGroup
                return true
            }
        }
    }
    return false
}

func (e *GinExtractor) ExtractRoutes(call *ast.CallExpr, fset *token.FileSet, filePath string, allNodes map[string]*ast.File) []models.Route {
    var routes []models.Route
    
    sel := call.Fun.(*ast.SelectorExpr)
    methodName := sel.Sel.Name
    
    // Определяем HTTP метод
    httpMethod := ginMethodToHTTP(methodName)
    
    // Извлекаем путь
    if len(call.Args) > 0 {
        if pathLit, ok := call.Args[0].(*ast.BasicLit); ok && pathLit.Kind == token.STRING {
            path := strings.Trim(pathLit.Value, `"`)
            // Преобразуем Gin формат :id в {id}
            path = convertGinPathToOpenAPI(path)
            
            routes = append(routes, models.Route{
                Path:      path,
                Method:    httpMethod,
                Framework: "gin",
                File:      filePath,
                Line:      fset.Position(call.Pos()).Line,
            })
        }
    }
    
    // Обработка Group()
    if methodName == "Group" {
        routes = append(routes, e.extractGroupRoutes(call, fset, filePath, allNodes)...)
    }
    
    return routes
}

// convertGinPathToOpenAPI преобразует Gin формат :id в OpenAPI формат {id}
func convertGinPathToOpenAPI(path string) string {
    // Заменяем :id на {id}
    return strings.ReplaceAll(path, ":", "{")
}
```

### 4. Fiber

**Паттерны:**
```go
app := fiber.New()
app.Get("/users", handler)
app.Post("/users", handler)
app.Group("/api/v1", func(g fiber.Router) {
    g.Get("/users", handler)
})
```

**Особенности:**
- Похож на Gin, но методы в CamelCase: `Get`, `Post`
- Параметры пути: `:id`

**Реализация:**
```go
type FiberExtractor struct{}

func (e *FiberExtractor) Name() string {
    return "fiber"
}

func (e *FiberExtractor) CanExtract(call *ast.CallExpr, fset *token.FileSet) bool {
    if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
        methodNames := []string{"Get", "Post", "Put", "Delete", "Patch", "Head", "Options", "Group", "All"}
        for _, name := range methodNames {
            if sel.Sel.Name == name {
                return true
            }
        }
    }
    return false
}

func (e *FiberExtractor) ExtractRoutes(call *ast.CallExpr, fset *token.FileSet, filePath string, allNodes map[string]*ast.File) []models.Route {
    // Аналогично Gin, но методы в CamelCase
}
```

### 5. Echo

**Паттерны:**
```go
e := echo.New()
e.GET("/users", handler)
e.POST("/users", handler)
g := e.Group("/api/v1")
g.GET("/users", handler)
```

**Особенности:**
- Похож на Gin
- Параметры пути: `:id`

## Регистрация экстракторов

```go
// extractors хранит зарегистрированные экстракторы
var extractors []FrameworkExtractor

// RegisterExtractor регистрирует экстрактор фреймворка
func RegisterExtractor(extractor FrameworkExtractor) {
    if extractor == nil {
        return
    }
    extractors = append(extractors, extractor)
}

// init регистрирует все экстракторы
func init() {
    RegisterExtractor(&NetHTTPExtractor{})
    RegisterExtractor(&ChiExtractor{})
    RegisterExtractor(&GinExtractor{})
    // Можно добавить другие экстракторы:
    // RegisterExtractor(&FiberExtractor{})
    // RegisterExtractor(&EchoExtractor{})
}

// ExtractFromCall пытается извлечь роуты из вызова функции
func ExtractFromCall(call *ast.CallExpr, fset *token.FileSet, filePath string, allNodes map[string]*ast.File) []models.Route {
    for _, extractor := range extractors {
        if extractor.CanExtract(call, fset) {
            routes := extractor.ExtractRoutes(call, fset, filePath, allNodes)
            if len(routes) > 0 {
                return routes
            }
        }
    }
    return nil
}
```

## Интеграция в основной extractor

Основной `extractor.go` использует систему экстракторов:

```go
ast.Inspect(node, func(n ast.Node) bool {
    switch x := n.(type) {
    case *ast.CallExpr:
        // Пытаемся извлечь роуты через зарегистрированные экстракторы фреймворков
        fileRoutes := frameworks.ExtractFromCall(x, fset, filePath, allNodes)
        if len(fileRoutes) > 0 {
            routes = append(routes, fileRoutes...)
        } else {
            // Fallback на старый метод для обратной совместимости
            // ...
        }
    }
    return true
})
```

## Обработка сложных случаев

### 1. Вложенные роуты (Route, Group)

**Реализовано:** Общая функция `extractNestedRoutesFromCallback()` в `nested.go`

**Использование:**
- Chi: `extractNestedRoutes()` использует общую функцию для обработки `Route()`
- Gin: `extractGroupRoutes()` использует общую функцию для обработки `Group()`

**Особенности:**
- Автоматическое объединение базового и вложенного пути через `CombinePaths()`
- Нормализация формата путей через `normalizePathForFramework()`
- Проверка динамических путей через `IsDynamicPath()`

### 2. Определение типа переменной

**Проблема:** Нужно знать, что переменная `r` это `chi.Router`, а не `gin.Engine`.

**Решение:**
```go
// Анализируем объявление переменной
func getVariableType(varName string, fileNode *ast.File) string {
    ast.Inspect(fileNode, func(n ast.Node) bool {
        if assign, ok := n.(*ast.AssignStmt); ok {
            for i, lhs := range assign.Lhs {
                if ident, ok := lhs.(*ast.Ident); ok && ident.Name == varName {
                    if rhs := assign.Rhs[i]; rhs != nil {
                        if call, ok := rhs.(*ast.CallExpr); ok {
                            if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
                                return sel.X.(*ast.Ident).Name + "." + sel.Sel.Name
                            }
                        }
                    }
                }
            }
        }
        return true
    })
    return ""
}
```

### 3. Нормализация путей

**Реализовано:** Функция `normalizePathForFramework()` в `nested.go`

**Текущая реализация:**
- Gin: `:id` → `{id}` (через `convertGinPathToOpenAPI()`)
- Chi: `{id}` (уже в правильном формате, без изменений)
- net/http: без параметров в пути

**Пример:**
```go
// Gin путь: /users/:id
// После нормализации: /users/{id}
```

## Преимущества архитектуры

1. ✅ **Расширяемость** — легко добавить новый фреймворк
2. ✅ **Модульность** — каждый экстрактор изолирован
3. ✅ **Тестируемость** — можно тестировать каждый экстрактор отдельно
4. ✅ **Читаемость** — код для каждого фреймворка в отдельном файле

## Реализованные этапы

### ✅ Этап 1: Рефакторинг текущего кода

1. ✅ Создан интерфейс `FrameworkExtractor`
2. ✅ Логика `net/http` вынесена в отдельный экстрактор
3. ✅ Экстракторы регистрируются через `RegisterExtractor()`
4. ✅ Создан файл `constants.go` со всеми константами
5. ✅ Создан файл `common.go` с общими утилитами
6. ✅ Создан файл `nested.go` с общей логикой для вложенных роутов

### ✅ Этап 2: Добавление Chi

1. ✅ Создан `frameworks/chi.go`
2. ✅ Реализованы `CanExtract()` и `ExtractRoutes()`
3. ✅ Обработаны вложенные роуты через `Route()`
4. ✅ Поддержка всех методов: Get, Post, Put, Delete, Patch, Head, Options

### ✅ Этап 3: Добавление Gin

1. ✅ Создан `frameworks/gin.go`
2. ✅ Реализована поддержка `GET`, `POST`, `PUT`, `DELETE`, `PATCH`, `HEAD`, `OPTIONS`
3. ✅ Реализована поддержка `Group()` для вложенных роутов
4. ✅ Преобразование формата путей `:id` → `{id}`

## Потенциальные улучшения

### ⚠️ Этап 4: Добавление Fiber (опционально)

1. Создать `frameworks/fiber.go`
2. Аналогично Gin, но методы в CamelCase (`Get`, `Post`)

### ⚠️ Этап 5: Добавление Echo (опционально)

1. Создать `frameworks/echo.go`
2. Аналогично Gin

## Пример использования

```go
// В frameworks/registry.go
func init() {
    RegisterExtractor(&NetHTTPExtractor{})
    RegisterExtractor(&ChiExtractor{})
    RegisterExtractor(&GinExtractor{})
}

// В extractor.go
fileRoutes := frameworks.ExtractFromCall(x, fset, filePath, allNodes)
```

## Вывод

Реализованная архитектура:
- ✅ Легко добавлять поддержку новых фреймворков (создать файл + регистрация)
- ✅ Изолирует код для каждого фреймворка (каждый экстрактор в отдельном файле)
- ✅ Сохраняет обратную совместимость (старый код net/http продолжает работать)
- ✅ Позволяет тестировать каждый экстрактор отдельно
- ✅ Использует общие утилиты для устранения дублирования кода
- ✅ Все константы вынесены в отдельный файл

