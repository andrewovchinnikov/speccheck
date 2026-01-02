# Что такое AST и как он используется в speccheck

## Что такое AST?

**AST (Abstract Syntax Tree)** — это абстрактное синтаксическое дерево, представление структуры исходного кода в виде дерева.

### Простое объяснение

Когда вы пишете код:
```go
http.HandleFunc("/users", handler)
```

Компилятор Go (и инструменты анализа) преобразуют этот текст в структурированное дерево, где каждый элемент кода становится узлом дерева.

### Визуализация

```
Вызов функции: http.HandleFunc("/users", handler)
│
├── Функция: HandleFunc
│   ├── Пакет: http
│   └── Имя: HandleFunc
│
└── Аргументы
    ├── Аргумент 1: "/users" (строка)
    └── Аргумент 2: handler (идентификатор)
```

## Зачем нужен AST в speccheck?

### Проблема

Нужно найти в коде все места, где регистрируются HTTP роуты:
- `http.HandleFunc("/path", handler)`
- `r.Get("/path", handler)`
- `r.POST("/path", handler)`

### Решение через AST

Вместо поиска по тексту (регулярные выражения), мы анализируем структуру кода:
1. Парсим Go файлы в AST
2. Обходим дерево и ищем нужные узлы
3. Извлекаем информацию (путь, метод, handler)

## Как это работает в speccheck

### 1. Парсинг файла в AST

```go
import (
    "go/ast"
    "go/parser"
    "go/token"
)

fset := token.NewFileSet()
node, err := parser.ParseFile(fset, "file.go", nil, parser.ParseComments)
// node - это AST дерево
```

### 2. Обход дерева

```go
ast.Inspect(node, func(n ast.Node) bool {
    // n - это узел дерева
    // Может быть: вызов функции, объявление переменной, и т.д.
    
    switch x := n.(type) {
    case *ast.CallExpr:  // Вызов функции
        // Проверяем, это ли http.HandleFunc?
        if isHandleFunc(x) {
            // Извлекаем путь и handler
        }
    }
    
    return true  // Продолжаем обход
})
```

### 3. Извлечение информации

**Пример кода:**
```go
http.HandleFunc("/api/v1/users", handlers.UsersHandler)
```

**AST представление:**
```go
CallExpr {
    Fun: SelectorExpr {
        X: Ident { Name: "http" }
        Sel: Ident { Name: "HandleFunc" }
    }
    Args: [
        BasicLit { Value: "\"/api/v1/users\"" }  // Путь
        Ident { Name: "handlers.UsersHandler" }  // Handler
    ]
}
```

**Извлечение:**
```go
if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
    if sel.Sel.Name == "HandleFunc" {
        // Извлекаем путь из первого аргумента
        if pathLit, ok := call.Args[0].(*ast.BasicLit); ok {
            path := strings.Trim(pathLit.Value, `"`)
            // path = "/api/v1/users"
        }
    }
}
```

## Типы узлов AST в Go

### Основные типы, используемые в speccheck:

1. **`*ast.CallExpr`** — вызов функции
   ```go
   http.HandleFunc("/path", handler)
   ```

2. **`*ast.SelectorExpr`** — выбор поля/метода
   ```go
   http.HandleFunc
   // X = "http", Sel = "HandleFunc"
   ```

3. **`*ast.Ident`** — идентификатор (имя переменной, функции)
   ```go
   handler
   ```

4. **`*ast.BasicLit`** — литерал (строка, число)
   ```go
   "/path"
   ```

5. **`*ast.FuncLit`** — функция-литерал (анонимная функция)
   ```go
   func() { ... }
   ```

6. **`*ast.FuncDecl`** — объявление функции
   ```go
   func UsersHandler(w http.ResponseWriter, r *http.Request) { ... }
   ```

7. **`*ast.SwitchStmt`** — switch statement
   ```go
   switch r.Method {
   case http.MethodGet:
       // ...
   }
   ```

## Примеры использования в speccheck

### Пример 1: Извлечение пути из http.HandleFunc

**Код:**
```go
http.HandleFunc("/api/v1/users", handlers.UsersHandler)
```

**Анализ AST:**
```go
ast.Inspect(node, func(n ast.Node) bool {
    if call, ok := n.(*ast.CallExpr); ok {
        // Проверяем, что это http.HandleFunc
        if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
            if sel.Sel.Name == "HandleFunc" {
                // Извлекаем путь (первый аргумент)
                if pathLit, ok := call.Args[0].(*ast.BasicLit); ok {
                    path := strings.Trim(pathLit.Value, `"`)
                    // path = "/api/v1/users"
                }
            }
        }
    }
    return true
})
```

### Пример 2: Определение методов из switch r.Method

**Код:**
```go
func UsersHandler(w http.ResponseWriter, r *http.Request) {
    switch r.Method {
    case http.MethodGet:
        // обработка GET
    case http.MethodPost:
        // обработка POST
    }
}
```

**Анализ AST:**
```go
ast.Inspect(handlerFunc.Body, func(n ast.Node) bool {
    if stmt, ok := n.(*ast.SwitchStmt); ok {
        // Проверяем, что это switch по r.Method
        if sel, ok := stmt.Tag.(*ast.SelectorExpr); ok {
            if sel.Sel.Name == "Method" {
                // Извлекаем методы из case'ов
                for _, caseClause := range stmt.Body.List {
                    // caseClause.List содержит выражения case
                    // Ищем http.MethodGet, http.MethodPost и т.д.
                }
            }
        }
    }
    return true
})
```

### Пример 3: Обработка вложенных роутов (Chi Route)

**Код:**
```go
r.Route("/api/v1", func(r chi.Router) {
    r.Get("/users", handler)
    r.Post("/users", handler)
})
```

**Анализ AST:**
```go
if call.Fun.(*ast.SelectorExpr).Sel.Name == "Route" {
    // Второй аргумент - это функция-литерал
    if funcLit, ok := call.Args[1].(*ast.FuncLit); ok {
        // Обходим тело функции
        ast.Inspect(funcLit.Body, func(n ast.Node) bool {
            if nestedCall, ok := n.(*ast.CallExpr); ok {
                // Ищем вызовы r.Get(), r.Post() внутри
            }
            return true
        })
    }
}
```

## Преимущества использования AST

### ✅ 1. Точность

**Проблема с регулярными выражениями:**
```regex
http\.HandleFunc\(.*\)
```
- Может найти комментарии: `// http.HandleFunc(...)`
- Не понимает контекст
- Может пропустить многострочные вызовы

**Решение через AST:**
- Понимает структуру кода
- Игнорирует комментарии
- Корректно обрабатывает многострочные вызовы

### ✅ 2. Анализ структуры

AST позволяет:
- Найти определение функции по имени
- Проанализировать тело функции
- Понять связи между элементами кода

### ✅ 3. Безопасность

- Не зависит от форматирования кода
- Работает с любым стилем написания
- Понимает синтаксис Go

## Ограничения AST

### ⚠️ 1. Только статический анализ

AST не может:
- Выполнить код
- Узнать значения переменных в runtime
- Проанализировать динамически сгенерированные пути

**Пример:**
```go
path := "/api/v" + strconv.Itoa(version) + "/users"
http.HandleFunc(path, handler)
```
AST видит переменную `path`, но не знает её значение.

### ⚠️ 2. Не анализирует импорты

AST не проверяет, откуда импортирован пакет:
```go
import "net/http"
import http "github.com/custom/http"  // Другой пакет!
```

Нужна дополнительная проверка через анализ импортов.

### ⚠️ 3. Не понимает типы

AST не знает типы переменных:
```go
var r interface{} = chi.NewRouter()
r.Get("/users", handler)  // AST не знает, что r это chi.Router
```

Нужен дополнительный анализ типов (type checking).

## Как speccheck использует AST

### Процесс извлечения роутов:

1. **Парсинг файлов:**
   ```go
   node, _ := parser.ParseFile(fset, filePath, nil, 0)
   ```

2. **Обход AST:**
   ```go
   ast.Inspect(node, func(n ast.Node) bool {
       // Анализ узлов
   })
   ```

3. **Поиск вызовов функций:**
   ```go
   if call, ok := n.(*ast.CallExpr); ok {
       // Проверяем через экстракторы фреймворков
       routes := frameworks.ExtractFromCall(call, ...)
   }
   ```

4. **Извлечение информации:**
   - Путь из строкового литерала
   - Метод из имени функции или switch
   - Handler из идентификатора
   - Файл и строка из позиции в AST

## Итог

**AST** — это структурированное представление кода, которое позволяет:
- ✅ Точно анализировать структуру кода
- ✅ Извлекать информацию о роутах
- ✅ Понимать связи между элементами
- ✅ Работать независимо от форматирования

В speccheck AST используется для статического анализа Go кода с целью автоматического извлечения информации о зарегистрированных HTTP роутах из различных фреймворков.

