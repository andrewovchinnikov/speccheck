package verifier

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/andrewovchinnikov/speccheck/internal/extractor"
	"github.com/andrewovchinnikov/speccheck/internal/http"
	"github.com/andrewovchinnikov/speccheck/internal/openapi"
	"github.com/andrewovchinnikov/speccheck/pkg/models"
	"github.com/getkin/kin-openapi/openapi3"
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
	specDoc    *openapi3.T
	specRoutes []models.Route
	codeRoutes []models.Route
	liveRoutes []http.LiveRouteInfo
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
	liveRoutes, err := http.ExtractLiveRoutes(ctx, httpClient, testRoutes, doc)
	if err != nil {
		return nil, errors.Join(ErrTestLiveFailed, err)
	}

	return &Verifier{
		specDoc:    doc,
		specRoutes: specRoutes,
		codeRoutes: codeRoutes,
		liveRoutes: liveRoutes,
	}, nil
}

// Verify сравнивает роуты из спецификации, кода и живого API
func (v *Verifier) Verify(ctx context.Context) *models.ComparisonResult {
	if v == nil {
		return &models.ComparisonResult{}
	}

	result := &models.ComparisonResult{}

	// Создаём карты для эффективного поиска
	specMap := makeRouteMap(v.specRoutes)
	codeMap := makeRouteMap(v.codeRoutes)
	liveMap := makeLiveRouteMap(v.liveRoutes)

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
			// Валидируем формат ответа
			validationErrs := v.validateRouteResponse(ctx, route)
			if len(validationErrs) > 0 {
				// Есть ошибки валидации - добавляем в несоответствия
				mismatch := models.MismatchInfo{
					Route:          route,
					InSpec:         true,
					InCode:         true,
					InLive:         true,
					Reason:         "формат ответа не соответствует спецификации",
					ValidationErrs: validationErrs,
				}
				result.Mismatches = append(result.Mismatches, mismatch)
			} else {
				result.AllMatch = append(result.AllMatch, route)
			}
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
			validationErrs := []string{}
			// Если роут есть в спецификации и работает в API, валидируем ответ
			if inSpec && inLive {
				validationErrs = v.validateRouteResponse(ctx, route)
			}
			mismatch := models.MismatchInfo{
				Route:          route,
				InSpec:         inSpec,
				InCode:         inCode,
				InLive:         inLive,
				Reason:         buildMismatchReason(inSpec, inCode, inLive),
				ValidationErrs: validationErrs,
			}
			result.Mismatches = append(result.Mismatches, mismatch)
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
func getRoute(key models.RouteKey, specRoutes, codeRoutes []models.Route, liveRoutes []http.LiveRouteInfo) models.Route {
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
	for _, lr := range liveRoutes {
		if lr.Route.Method == key.Method && normalizePath(lr.Route.Path) == key.Path {
			return lr.Route
		}
	}
	return models.Route{Method: key.Method, Path: key.Path}
}

// makeLiveRouteMap создаёт карту роутов из LiveRouteInfo
func makeLiveRouteMap(liveRoutes []http.LiveRouteInfo) map[models.RouteKey]bool {
	m := make(map[models.RouteKey]bool)
	for _, lr := range liveRoutes {
		key := models.RouteKey{
			Method: lr.Route.Method,
			Path:   normalizePath(lr.Route.Path),
		}
		m[key] = true
	}
	return m
}

// validateRouteResponse валидирует ответ роута против схемы из OpenAPI
func (v *Verifier) validateRouteResponse(ctx context.Context, route models.Route) []string {
	if v.specDoc == nil {
		return nil
	}

	// Находим информацию о роуте в живом API
	var liveInfo *http.LiveRouteInfo
	for _, lr := range v.liveRoutes {
		if lr.Route.Method == route.Method && normalizePath(lr.Route.Path) == normalizePath(route.Path) {
			liveInfo = &lr
			break
		}
	}

	if liveInfo == nil || liveInfo.Response == nil {
		return nil
	}

	// Валидируем ответ
	validationErrs, err := openapi.ValidateResponse(
		ctx,
		v.specDoc,
		route.Method,
		route.Path,
		liveInfo.Response.StatusCode,
		liveInfo.Response.Body,
		liveInfo.Response.ContentType,
	)

	if err != nil {
		return []string{fmt.Sprintf("ошибка валидации: %v", err)}
	}

	return validationErrs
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

// buildMismatchReason строит описание причины несоответствия
func buildMismatchReason(inSpec, inCode, inLive bool) string {
	var reasons []string

	// Логика: если роут работает в API, но не найден в коде,
	// это означает, что extractor не смог его извлечь, но роут есть в коде
	// (например, handler обрабатывает несколько методов через switch)

	if inSpec && !inCode && !inLive {
		reasons = append(reasons, "есть в спецификации, но нет в коде и не работает в API")
	}
	if !inSpec && inCode && !inLive {
		reasons = append(reasons, "есть в коде, но нет в спецификации и не работает в API")
	}
	if inSpec && inCode && !inLive {
		reasons = append(reasons, "есть в спецификации и коде, но не работает в API (возвращает 404)")
	}
	if !inSpec && !inCode && inLive {
		reasons = append(reasons, "работает в API, но нет в спецификации и коде")
	}
	if inSpec && !inCode && inLive {
		// Роут работает в API, значит он есть в коде, но extractor не смог его найти
		reasons = append(reasons, "есть в спецификации и работает в API, но не найден в коде (возможно, extractor не определил метод)")
	}
	if !inSpec && inCode && inLive {
		reasons = append(reasons, "есть в коде и работает в API, но нет в спецификации")
	}

	if len(reasons) == 0 {
		return "неизвестная причина несоответствия"
	}

	return strings.Join(reasons, "; ")
}
