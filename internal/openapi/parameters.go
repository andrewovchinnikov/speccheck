package openapi

import (
	"context"
	"fmt"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// Константы для тестовых значений параметров
const (
	defaultStringParam = "test"
	defaultIntParam    = "1"
	defaultIDParam     = "1"
)

// PathParameterInfo содержит информацию о параметре пути
type PathParameterInfo struct {
	Name    string
	Example string
	Type    string
}

// ExtractPathParameters извлекает параметры пути из OpenAPI спецификации
func ExtractPathParameters(ctx context.Context, doc *openapi3.T, method, path string) ([]PathParameterInfo, error) {
	// Проверка контекста
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	if doc == nil || doc.Paths == nil {
		return nil, nil
	}

	// Находим путь в спецификации
	pathItem := doc.Paths.Find(path)
	if pathItem == nil {
		return nil, nil
	}

	// Находим операцию по методу
	var operation *openapi3.Operation
	methodUpper := strings.ToUpper(method)
	switch methodUpper {
	case "GET":
		operation = pathItem.Get
	case "POST":
		operation = pathItem.Post
	case "PUT":
		operation = pathItem.Put
	case "DELETE":
		operation = pathItem.Delete
	case "PATCH":
		operation = pathItem.Patch
	case "HEAD":
		operation = pathItem.Head
	case "OPTIONS":
		operation = pathItem.Options
	default:
		return nil, nil
	}

	if operation == nil {
		return nil, nil
	}

	var params []PathParameterInfo

	// Извлекаем параметры пути из операции
	if operation.Parameters != nil {
		for _, paramRef := range operation.Parameters {
			if paramRef == nil || paramRef.Value == nil {
				continue
			}
			param := paramRef.Value
			if param.In == "path" {
				paramInfo := PathParameterInfo{
					Name: param.Name,
				}

				// Определяем тип
				if param.Schema != nil && param.Schema.Value != nil {
					if param.Schema.Value.Type != nil {
						types := param.Schema.Value.Type.Slice()
						if len(types) > 0 {
							paramInfo.Type = types[0]
						}
					}
				}

				// Ищем пример (приоритет: example -> schema.example -> schema.default -> default)
				if param.Example != nil {
					// Приоритет 1: example на уровне параметра
					paramInfo.Example = fmt.Sprintf("%v", param.Example)
				} else if param.Schema != nil && param.Schema.Value != nil {
					// Приоритет 2: schema.example
					if param.Schema.Value.Example != nil {
						paramInfo.Example = fmt.Sprintf("%v", param.Schema.Value.Example)
					} else if param.Schema.Value.Default != nil {
						// Приоритет 3: schema.default
						paramInfo.Example = fmt.Sprintf("%v", param.Schema.Value.Default)
					}
				}

				// Если примера нет, используем значение по умолчанию
				if paramInfo.Example == "" {
					paramInfo.Example = getDefaultParamValue(paramInfo.Name, paramInfo.Type)
				}

				params = append(params, paramInfo)
			}
		}
	}

	// Также проверяем параметры на уровне pathItem
	if pathItem.Parameters != nil {
		for _, paramRef := range pathItem.Parameters {
			if paramRef == nil || paramRef.Value == nil {
				continue
			}
			param := paramRef.Value
			if param.In == "path" {
				// Проверяем, не добавлен ли уже этот параметр
				alreadyAdded := false
				for _, existingParam := range params {
					if existingParam.Name == param.Name {
						alreadyAdded = true
						break
					}
				}
				if !alreadyAdded {
					paramInfo := PathParameterInfo{
						Name: param.Name,
					}

					if param.Schema != nil && param.Schema.Value != nil {
						if param.Schema.Value.Type != nil {
							types := param.Schema.Value.Type.Slice()
							if len(types) > 0 {
								paramInfo.Type = types[0]
							}
						}
					}

					// Ищем пример (приоритет: example -> schema.example -> schema.default -> default)
					if param.Example != nil {
						// Приоритет 1: example на уровне параметра
						paramInfo.Example = fmt.Sprintf("%v", param.Example)
					} else if param.Schema != nil && param.Schema.Value != nil {
						// Приоритет 2: schema.example
						if param.Schema.Value.Example != nil {
							paramInfo.Example = fmt.Sprintf("%v", param.Schema.Value.Example)
						} else if param.Schema.Value.Default != nil {
							// Приоритет 3: schema.default
							paramInfo.Example = fmt.Sprintf("%v", param.Schema.Value.Default)
						}
					}

					// Если примера нет, используем значение по умолчанию
					if paramInfo.Example == "" {
						paramInfo.Example = getDefaultParamValue(paramInfo.Name, paramInfo.Type)
					}

					params = append(params, paramInfo)
				}
			}
		}
	}

	return params, nil
}

// getDefaultParamValue возвращает значение по умолчанию для параметра
func getDefaultParamValue(name, paramType string) string {
	// Если имя параметра содержит "id", используем ID значение
	nameLower := strings.ToLower(name)
	if strings.Contains(nameLower, "id") {
		return defaultIDParam
	}

	// В зависимости от типа
	switch paramType {
	case "integer", "number":
		return defaultIntParam
	case "string":
		return defaultStringParam
	default:
		// По умолчанию строка
		return defaultStringParam
	}
}

// ReplacePathParameters заменяет параметры в пути на конкретные значения
func ReplacePathParameters(path string, params []PathParameterInfo) string {
	result := path

	for _, param := range params {
		// Заменяем {paramName} на значение
		placeholder := fmt.Sprintf("{%s}", param.Name)
		result = strings.ReplaceAll(result, placeholder, param.Example)
	}

	return result
}
