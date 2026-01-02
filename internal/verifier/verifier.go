package verifier

import (
	"context"
	"errors"
	"strings"

	"github.com/andrewovchinnikov/speccheck/internal/extractor"
	"github.com/andrewovchinnikov/speccheck/internal/http"
	"github.com/andrewovchinnikov/speccheck/internal/openapi"
	"github.com/andrewovchinnikov/speccheck/pkg/models"
)

// Ошибки верификатора
var (
	ErrLoadSpecFailed    = errors.New("не удалось загрузить спецификацию")
	ErrExtractSpecFailed = errors.New("не удалось извлечь роуты из спецификации")
	ErrLoadCodeFailed    = errors.New("не удалось загрузить роуты из кода")
	ErrTestLiveFailed    = errors.New("не удалось протестировать живое API")
)

// Verifier проверяет соответствие между спецификацией, кодом и живым API
type Verifier struct {
	specRoutes []models.Route
	codeRoutes []models.Route
	liveRoutes []models.Route
}

// NewVerifier создаёт новый верификатор
func NewVerifier(ctx context.Context, specPath, routesPath, targetURL string, headers map[string]string) (*Verifier, error) {
	// Загружаем OpenAPI спецификацию
	doc, err := openapi.LoadSpec(ctx, specPath)
	if err != nil {
		return nil, errors.Join(ErrLoadSpecFailed, err)
	}

	specRoutes, err := openapi.ExtractRoutes(ctx, doc)
	if err != nil {
		return nil, errors.Join(ErrExtractSpecFailed, err)
	}

	// Загружаем роуты из кода
	codeRoutes, err := extractor.ReadRoutes(ctx, routesPath)
	if err != nil {
		return nil, errors.Join(ErrLoadCodeFailed, err)
	}

	// Тестируем живое API
	httpClient := http.NewClient(targetURL, headers)

	// Тестируем все роуты из спецификации и кода
	// ВАЖНО: тестируются только известные роуты (из spec или code).
	// Роуты, которые существуют только в живом API, но отсутствуют в spec и code,
	// не будут обнаружены, так как мы не знаем, какие пути тестировать.
	testRoutes := append(specRoutes, codeRoutes...)
	liveRoutes, err := http.ExtractLiveRoutes(ctx, httpClient, testRoutes)
	if err != nil {
		return nil, errors.Join(ErrTestLiveFailed, err)
	}

	return &Verifier{
		specRoutes: specRoutes,
		codeRoutes: codeRoutes,
		liveRoutes: liveRoutes,
	}, nil
}

// Verify сравнивает роуты из спецификации, кода и живого API
func (v *Verifier) Verify() *models.ComparisonResult {
	if v == nil {
		return &models.ComparisonResult{}
	}

	result := &models.ComparisonResult{}

	// Создаём карты для эффективного поиска
	specMap := makeRouteMap(v.specRoutes)
	codeMap := makeRouteMap(v.codeRoutes)
	liveMap := makeRouteMap(v.liveRoutes)

	// Находим все уникальные ключи
	allKeys := make(map[models.RouteKey]bool)
	for k := range specMap {
		allKeys[k] = true
	}
	for k := range codeMap {
		allKeys[k] = true
	}
	for k := range liveMap {
		allKeys[k] = true
	}

	// Классифицируем роуты
	for key := range allKeys {
		inSpec := specMap[key]
		inCode := codeMap[key]
		inLive := liveMap[key]

		route := getRoute(key, v.specRoutes, v.codeRoutes, v.liveRoutes)

		if inSpec && inCode && inLive {
			// Роут существует во всех трёх источниках
			result.AllMatch = append(result.AllMatch, route)
		} else if inSpec && !inCode && !inLive {
			// Роут только в спецификации
			result.SpecOnly = append(result.SpecOnly, route)
		} else if !inSpec && inCode && !inLive {
			// Роут только в коде
			result.CodeOnly = append(result.CodeOnly, route)
		} else if !inSpec && !inCode && inLive {
			// Роут только в живом API
			// ВАЖНО: это может произойти только если роут был протестирован
			// (есть в spec или code), но отсутствует в другом источнике.
			// Роуты, которые существуют только в API и не были протестированы,
			// не попадут в эту категорию из-за ограничений текущей реализации.
			result.LiveOnly = append(result.LiveOnly, route)
		} else {
			// Частичные совпадения - считаем несоответствиями
			result.Mismatches = append(result.Mismatches, route)
		}
	}

	return result
}

// makeRouteMap создаёт карту роутов для быстрого поиска
func makeRouteMap(routes []models.Route) map[models.RouteKey]bool {
	m := make(map[models.RouteKey]bool)
	for _, route := range routes {
		key := models.RouteKey{
			Method: route.Method,
			Path:   normalizePath(route.Path),
		}
		m[key] = true
	}
	return m
}

// getRoute получает роут по ключу из любого из источников
func getRoute(key models.RouteKey, specRoutes, codeRoutes, liveRoutes []models.Route) models.Route {
	// Пытаемся получить роут из спецификации, затем из кода, затем из живого API
	for _, r := range specRoutes {
		if r.Method == key.Method && normalizePath(r.Path) == key.Path {
			return r
		}
	}
	for _, r := range codeRoutes {
		if r.Method == key.Method && normalizePath(r.Path) == key.Path {
			return r
		}
	}
	for _, r := range liveRoutes {
		if r.Method == key.Method && normalizePath(r.Path) == key.Path {
			return r
		}
	}
	return models.Route{Method: key.Method, Path: key.Path}
}

// normalizePath нормализует путь для сравнения
func normalizePath(path string) string {
	// Простая нормализация: удаляем завершающий слэш
	path = strings.TrimSuffix(path, "/")
	if path == "" {
		return "/"
	}
	return path
}
