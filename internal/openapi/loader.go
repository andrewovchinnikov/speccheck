package openapi

import (
	"context"
	"errors"

	"github.com/andrewovchinnikov/speccheck/pkg/models"
	"github.com/getkin/kin-openapi/openapi3"
)

// Ошибки загрузки OpenAPI спецификации
var (
	ErrLoadFailed     = errors.New("не удалось загрузить OpenAPI спецификацию")
	ErrValidateFailed = errors.New("некорректная OpenAPI спецификация")
)

// Константы HTTP методов
const (
	httpMethodGET     = "GET"
	httpMethodPOST    = "POST"
	httpMethodPUT     = "PUT"
	httpMethodDELETE  = "DELETE"
	httpMethodPATCH   = "PATCH"
	httpMethodHEAD    = "HEAD"
	httpMethodOPTIONS = "OPTIONS"
)

// LoadSpec загружает и парсит OpenAPI v3 спецификацию
func LoadSpec(ctx context.Context, specPath string) (*openapi3.T, error) {
	// Проверка контекста
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true

	doc, err := loader.LoadFromFile(specPath)
	if err != nil {
		return nil, errors.Join(ErrLoadFailed, err)
	}

	if err := doc.Validate(loader.Context); err != nil {
		return nil, errors.Join(ErrValidateFailed, err)
	}

	return doc, nil
}

// ExtractRoutes извлекает роуты из OpenAPI спецификации
func ExtractRoutes(ctx context.Context, doc *openapi3.T) ([]models.Route, error) {
	// Проверка контекста
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	var routes []models.Route

	if doc.Paths == nil {
		return routes, nil
	}

	for path, pathItem := range doc.Paths.Map() {
		if pathItem == nil {
			continue
		}

		// Извлекаем методы из path item
		operations := map[string]*openapi3.Operation{
			httpMethodGET:     pathItem.Get,
			httpMethodPOST:    pathItem.Post,
			httpMethodPUT:     pathItem.Put,
			httpMethodDELETE:  pathItem.Delete,
			httpMethodPATCH:   pathItem.Patch,
			httpMethodHEAD:    pathItem.Head,
			httpMethodOPTIONS: pathItem.Options,
		}

		for method, op := range operations {
			if op != nil {
				routes = append(routes, models.Route{
					Path:   path,
					Method: method,
				})
			}
		}
	}

	return routes, nil
}
