# speccheck

`speccheck` — инструмент командной строки на Go для проверки соответствия между:
- OpenAPI v3 спецификацией,
- реализацией HTTP-эндпоинтов в Go-коде.

Он помогает обнаружить:
- **незадокументированные эндпоинты** (есть в коде, но нет в OpenAPI),
- **нереализованные эндпоинты** (есть в OpenAPI, но нет в коде).

---

## Установка

### Требования

- Go 1.21 или выше

### Установка из исходников

```bash
go install github.com/andrewovchinnikov/speccheck/cmd/speccheck@latest
```

Или клонируйте репозиторий и соберите вручную:

```bash
git clone https://github.com/andrewovchinnikov/speccheck.git
cd speccheck
go build -o speccheck ./cmd/speccheck
```

---

## Использование

### 1. Извлечение HTTP-роутов из Go-кода (extract)

Анализирует `.go`-файлы и находит зарегистрированные HTTP-пути.

**Поддерживаемые фреймворки:**
- `net/http` (http.HandleFunc, mux.HandleFunc)
- `github.com/go-chi/chi/v5` (планируется)
- `github.com/gin-gonic/gin` (планируется)
- `github.com/gofiber/fiber/v2` (планируется)

**Пример использования:**

```bash
# Извлечь роуты из текущей директории
./speccheck extract

# Извлечь роуты из указанной директории
./speccheck extract ./internal

# Указать путь к выходному файлу
./speccheck extract --path ./cmd --output my-routes.json

# Подробный вывод
./speccheck extract --verbose
```

**Флаги:**
- `--path, -p` — путь к директории с Go кодом (по умолчанию: `.`)
- `--output, -o` — путь к выходному JSON файлу (по умолчанию: `routes.json`)
- `--verbose, -v` — подробный вывод найденных роутов

**Результат:**

Команда создаёт файл `routes.json` (или указанный файл) со следующей структурой:

```json
{
  "routes": [
    {
      "path": "/api/v1/users",
      "method": "GET",
      "framework": "net/http",
      "file": "internal/handlers/users.go",
      "line": 42
    }
  ]
}
```

### 2. Проверка соответствия спецификации и кода (verify)

Сравнивает OpenAPI спецификацию и код.

**Поддерживается:**
- OpenAPI v3 (YAML/JSON)
- Опциональная проверка работоспособности эндпоинтов в запущенном API

**Пример использования:**

```bash
# Базовая проверка (только сравнение spec и code)
./speccheck verify \
  --spec openapi.yaml \
  --routes routes.json

# С проверкой работоспособности в запущенном API
./speccheck verify \
  --spec openapi.yaml \
  --routes routes.json \
  --target http://localhost:8080

# С заголовками авторизации
./speccheck verify \
  --spec openapi.yaml \
  --routes routes.json \
  --target http://localhost:8080 \
  --header "Authorization: Bearer token" \
  --header "X-API-Key: secret"

# Подробный вывод
./speccheck verify \
  --spec openapi.yaml \
  --routes routes.json \
  --verbose
```

**Флаги:**
- `--spec, -s` — путь к OpenAPI спецификации (обязательно)
- `--routes, -r` — путь к файлу routes.json (по умолчанию: `routes.json`)
- `--target, -t` — URL запущенного API (опционально, для проверки работоспособности)
- `--header, -H` — HTTP заголовок в формате "Key: Value" (можно указать несколько раз)
- `--verbose, -v` — подробный вывод

**Результат:**

Команда выводит отчёт о несоответствиях:

```
=== Результаты проверки ===

✓ Роуты в спецификации и коде (5):
  GET /api/v1/users
  POST /api/v1/users
  ...

⚠ Роуты только в спецификации (2):
  GET /api/v1/health
  DELETE /api/v1/users/{id}

⚠ Роуты только в коде (1):
  GET /debug/pprof (internal/handlers/debug.go:15)

✗ Роуты с несоответствиями (0):

---
Всего роутов: 8
```

---

## Интеграция с CI

### Пример для GitLab CI

```yaml
speccheck:
  stage: test
  image: golang:1.21
  script:
    - go install github.com/andrewovchinnikov/speccheck/cmd/speccheck@latest
    - speccheck extract --path ./internal
    - speccheck verify --spec openapi.yaml --routes routes.json
  only:
    - merge_requests
    - main
```

### Пример для GitHub Actions

```yaml
name: speccheck

on: [push, pull_request]

jobs:
  check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v3
      - uses: actions/setup-go@v4
        with:
          go-version: '1.21'
      - name: Install speccheck
        run: go install github.com/andrewovchinnikov/speccheck/cmd/speccheck@latest
      - name: Extract routes
        run: speccheck extract --path ./internal
      - name: Verify
        run: speccheck verify --spec openapi.yaml --routes routes.json
```

---

## Ограничения

- Поддерживается только **OpenAPI v3**
- Не обрабатываются **динамически сгенерированные пути** (например, `fmt.Sprintf("/api/v%d/users", version)`)
- Авторизация — только через глобальные заголовки (нет поддержки auth-hook)
- Проверяется только **структурное соответствие**, не бизнес-логика
- Не поддерживается `multipart/form-data`, `application/x-www-form-urlencoded` (только JSON и простые параметры)

---

## Примеры

### Пример 1: Простая проверка

```bash
# 1. Извлечь роуты из кода
./speccheck extract --path ./cmd/api

# 2. Проверить соответствие
./speccheck verify \
  --spec api/openapi.yaml \
  --routes routes.json
```

### Пример 2: С проверкой работоспособности API

```bash
# Запускаем API
docker-compose up -d api
sleep 5

# Проверяем соответствие и работоспособность
./speccheck verify \
  --spec openapi.yaml \
  --routes routes.json \
  --target http://localhost:8080
```

### Пример 3: В CI/CD пайплайне

```bash
#!/bin/bash
set -e

# Извлекаем роуты
./speccheck extract --path ./internal --output routes.json

# Проверяем соответствие
./speccheck verify \
  --spec openapi.yaml \
  --routes routes.json

# Если есть несоответствия, выходим с ошибкой
if [ $? -ne 0 ]; then
  echo "Обнаружены несоответствия между спецификацией и кодом!"
  exit 1
fi
```

---

## Зависимости

- `github.com/spf13/cobra` — CLI
- `github.com/getkin/kin-openapi` — парсинг OpenAPI v3
- `github.com/xeipuuv/gojsonschema` — валидация JSON

Все зависимости — pure Go, без CGO.

---

## Лицензия

Этот проект распространяется под лицензией **MIT License**.

Вы можете:
- ✅ Использовать проект в коммерческих и некоммерческих целях
- ✅ Распространять проект
- ✅ Изменять и модифицировать проект
- ✅ Использовать в личных, образовательных и коммерческих проектах
- ✅ Продавать проекты, использующие этот код

**Требования:**
- Включить копию лицензии MIT
- Указать авторство оригинального кода

Полный текст лицензии: [LICENSE](LICENSE) или https://opensource.org/licenses/MIT

---

## Автор

Ovchinnikov Andrey (Овичнников Андрей)

---

## Вклад в проект

Вклад приветствуется! Пожалуйста, создавайте issue или pull request.
