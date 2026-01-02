package openapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/xeipuuv/gojsonschema"
)

// Ошибки валидации
var (
	ErrNoResponseSchema  = errors.New("схема ответа не найдена")
	ErrInvalidJSON       = errors.New("некорректный JSON")
	ErrSpecNotLoaded     = errors.New("спецификация не загружена")
	ErrEmptySchema       = errors.New("схема пуста")
	ErrPathNotFound      = errors.New("путь не найден в спецификации")
	ErrUnsupportedMethod = errors.New("неподдерживаемый метод")
	ErrOperationNotFound = errors.New("операция не найдена в спецификации")
)

// Константы
const (
	statusCodeNoContent = 204
	contentTypeJSON     = "application/json"
)

// ValidateResponse валидирует ответ API против схемы из OpenAPI
func ValidateResponse(ctx context.Context, doc *openapi3.T, method, path string, statusCode int, body []byte, contentType string) ([]string, error) {
	// Проверка контекста
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	if doc == nil || doc.Paths == nil {
		return nil, ErrSpecNotLoaded
	}

	// Находим путь в спецификации
	pathItem := doc.Paths.Find(path)
	if pathItem == nil {
		return nil, errors.Join(ErrPathNotFound, fmt.Errorf("путь: %s", path))
	}

	// Находим операцию по методу
	var operation *openapi3.Operation
	switch strings.ToUpper(method) {
	case httpMethodGET:
		operation = pathItem.Get
	case httpMethodPOST:
		operation = pathItem.Post
	case httpMethodPUT:
		operation = pathItem.Put
	case httpMethodDELETE:
		operation = pathItem.Delete
	case httpMethodPATCH:
		operation = pathItem.Patch
	case httpMethodHEAD:
		operation = pathItem.Head
	case httpMethodOPTIONS:
		operation = pathItem.Options
	default:
		return nil, errors.Join(ErrUnsupportedMethod, fmt.Errorf("метод: %s", method))
	}

	if operation == nil {
		return nil, errors.Join(ErrOperationNotFound, fmt.Errorf("метод: %s, путь: %s", method, path))
	}

	// Находим ответ по статус-коду
	if operation.Responses == nil {
		return []string{"ответы не описаны в спецификации"}, nil
	}

	responsesMap := operation.Responses.Map()
	statusCodeStr := fmt.Sprintf("%d", statusCode)
	response, ok := responsesMap[statusCodeStr]
	if !ok {
		// Пытаемся найти default ответ
		response, ok = responsesMap["default"]
		if !ok {
			return []string{fmt.Sprintf("статус-код %d не описан в спецификации (ожидается один из: %s)", statusCode, getExpectedStatusCodes(responsesMap))}, nil
		}
	}

	if response == nil || response.Value == nil {
		return nil, ErrNoResponseSchema
	}

	var validationErrs []string

	// Проверяем статус-код
	expectedStatusCodes := getExpectedStatusCodes(responsesMap)
	if !strings.Contains(expectedStatusCodes, statusCodeStr) {
		validationErrs = append(validationErrs, fmt.Sprintf("неправильный статус-код: получен %d, ожидается один из: %s", statusCode, expectedStatusCodes))
	}

	// Если статус-код 204 No Content, не должно быть тела
	if statusCode == statusCodeNoContent {
		if len(body) > 0 {
			validationErrs = append(validationErrs, "статус-код 204 No Content не должен содержать тело ответа")
		}
		return validationErrs, nil
	}

	// Если нет контента, пропускаем валидацию тела
	if len(response.Value.Content) == 0 {
		return validationErrs, nil
	}

	// Проверяем Content-Type
	if !strings.Contains(contentType, contentTypeJSON) {
		// Если не JSON, пропускаем валидацию структуры
		return validationErrs, nil
	}

	// Находим схему для application/json
	mediaType, ok := response.Value.Content[contentTypeJSON]
	if !ok {
		// Пытаемся найти любой JSON-тип
		for ct, mt := range response.Value.Content {
			if strings.Contains(ct, "json") {
				mediaType = mt
				break
			}
		}
		if mediaType == nil {
			return validationErrs, nil
		}
	}

	if mediaType.Schema == nil {
		return validationErrs, nil
	}

	// Валидируем JSON против схемы
	schemaErrs := validateJSONSchema(mediaType.Schema, body, doc)
	validationErrs = append(validationErrs, schemaErrs...)

	return validationErrs, nil
}

// validateJSONSchema валидирует JSON тело против схемы OpenAPI
func validateJSONSchema(schema *openapi3.SchemaRef, body []byte, doc *openapi3.T) []string {
	if len(body) == 0 {
		return nil
	}

	// Проверяем, что это валидный JSON
	var jsonData interface{}
	if err := json.Unmarshal(body, &jsonData); err != nil {
		return []string{fmt.Sprintf("некорректный JSON: %v", err)}
	}

	// Преобразуем OpenAPI схему в JSON Schema
	jsonSchema, err := convertOpenAPISchemaToJSONSchema(schema, doc)
	if err != nil {
		return []string{fmt.Sprintf("не удалось преобразовать схему: %v", err)}
	}

	// Валидируем
	schemaLoader := gojsonschema.NewGoLoader(jsonSchema)
	documentLoader := gojsonschema.NewBytesLoader(body)

	result, err := gojsonschema.Validate(schemaLoader, documentLoader)
	if err != nil {
		return []string{fmt.Sprintf("ошибка валидации: %v", err)}
	}

	if result.Valid() {
		return nil
	}

	var validationErrors []string
	for _, desc := range result.Errors() {
		validationErrors = append(validationErrors, fmt.Sprintf("схема: %s", desc.String()))
	}

	return validationErrors
}

// convertOpenAPISchemaToJSONSchema преобразует OpenAPI схему в JSON Schema
func convertOpenAPISchemaToJSONSchema(schemaRef *openapi3.SchemaRef, doc *openapi3.T) (map[string]interface{}, error) {
	if schemaRef == nil || schemaRef.Value == nil {
		return nil, ErrEmptySchema
	}

	schema := schemaRef.Value

	// Базовый JSON Schema
	jsonSchema := map[string]interface{}{
		"$schema": "http://json-schema.org/draft-07/schema#",
	}

	// Преобразуем тип
	if schema.Type != nil {
		if len(schema.Type.Slice()) == 1 {
			jsonSchema["type"] = schema.Type.Slice()[0]
		} else if len(schema.Type.Slice()) > 1 {
			jsonSchema["type"] = schema.Type.Slice()
		}
	}

	// Преобразуем свойства для объектов
	if schema.Properties != nil {
		properties := make(map[string]interface{})
		required := []string{}

		for name, propRef := range schema.Properties {
			if propRef.Value != nil {
				propSchema, err := convertOpenAPISchemaToJSONSchema(propRef, doc)
				if err == nil {
					properties[name] = propSchema
				}
			}
			if schema.Required != nil {
				for _, req := range schema.Required {
					if req == name {
						required = append(required, name)
						break
					}
				}
			}
		}

		if len(properties) > 0 {
			jsonSchema["properties"] = properties
		}
		if len(required) > 0 {
			jsonSchema["required"] = required
		}
	}

	// Преобразуем items для массивов
	if schema.Items != nil {
		itemsSchema, err := convertOpenAPISchemaToJSONSchema(schema.Items, doc)
		if err == nil {
			jsonSchema["items"] = itemsSchema
		}
	}

	// Обрабатываем $ref
	if schemaRef.Ref != "" {
		// Разрешаем ссылку
		if doc.Components != nil && doc.Components.Schemas != nil {
			refName := strings.TrimPrefix(schemaRef.Ref, "#/components/schemas/")
			if refSchema, ok := doc.Components.Schemas[refName]; ok {
				return convertOpenAPISchemaToJSONSchema(refSchema, doc)
			}
		}
	}

	return jsonSchema, nil
}

// getExpectedStatusCodes возвращает список ожидаемых статус-кодов
func getExpectedStatusCodes(responses map[string]*openapi3.ResponseRef) string {
	var codes []string
	for code := range responses {
		codes = append(codes, code)
	}
	return strings.Join(codes, ", ")
}
