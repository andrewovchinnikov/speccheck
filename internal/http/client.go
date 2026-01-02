package http

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/andrewovchinnikov/speccheck/internal/openapi"
	"github.com/andrewovchinnikov/speccheck/pkg/models"
	"github.com/getkin/kin-openapi/openapi3"
)

// Ошибки HTTP клиента
var (
	ErrInvalidURL      = errors.New("некорректный URL")
	ErrRequestFailed   = errors.New("не удалось выполнить HTTP запрос")
	ErrInvalidResponse = errors.New("некорректный ответ сервера")
	ErrClientNotInit   = errors.New("клиент не инициализирован")
)

// Константы
const (
	defaultTimeout = 10 * time.Second
)

// Client представляет HTTP клиент для тестирования API эндпоинтов
type Client struct {
	baseURL string
	headers map[string]string
	client  *http.Client
}

// NewClient создаёт новый HTTP клиент
func NewClient(baseURL string, headers map[string]string) *Client {
	if headers == nil {
		headers = make(map[string]string)
	}

	return &Client{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		headers: headers,
		client: &http.Client{
			Timeout: defaultTimeout,
		},
	}
}

// RouteResponse содержит информацию об ответе роута
type RouteResponse struct {
	Exists      bool   // Роут существует (не 404)
	StatusCode  int    // HTTP статус-код
	Body        []byte // Тело ответа
	ContentType string // Content-Type заголовок
}

// TestRoute проверяет, существует ли роут в живом API и возвращает информацию об ответе
// Если путь содержит параметры (например, {id}), они должны быть заменены на конкретные значения
func (c *Client) TestRoute(ctx context.Context, route models.Route, resolvedPath string) (*RouteResponse, error) {
	// Проверка контекста
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	if c == nil {
		return nil, ErrClientNotInit
	}

	url := c.baseURL + resolvedPath

	req, err := http.NewRequestWithContext(ctx, route.Method, url, nil)
	if err != nil {
		return nil, errors.Join(ErrInvalidURL, err)
	}

	// Добавляем кастомные заголовки
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, errors.Join(ErrRequestFailed, err)
	}
	defer resp.Body.Close()

	// Читаем тело ответа
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, errors.Join(ErrInvalidResponse, err)
	}

	contentType := resp.Header.Get("Content-Type")

	// Считаем 2xx, 3xx, 4xx (кроме 404) как существующий роут
	// 404 означает, что роут не существует
	// 5xx может означать ошибку сервера, но роут существует
	exists := resp.StatusCode != http.StatusNotFound

	return &RouteResponse{
		Exists:      exists,
		StatusCode:  resp.StatusCode,
		Body:        body,
		ContentType: contentType,
	}, nil
}

// LiveRouteInfo содержит информацию о роуте в живом API
type LiveRouteInfo struct {
	Route    models.Route
	Response *RouteResponse
}

// ExtractLiveRoutes извлекает роуты из живого API, тестируя переданные пути
// ВАЖНО: функция тестирует только переданные роуты. Роуты, которые существуют
// в API, но не переданы в testRoutes, не будут обнаружены.
// Для обнаружения "скрытых" роутов нужны дополнительные методы (brute force,
// анализ конфигов, интеграция с другими инструментами).
// specDoc используется для извлечения примеров параметров пути из OpenAPI спецификации
func ExtractLiveRoutes(ctx context.Context, client *Client, testRoutes []models.Route, specDoc interface{}) ([]LiveRouteInfo, error) {
	if client == nil {
		return nil, ErrClientNotInit
	}

	var liveRoutes []LiveRouteInfo
	var testErrors []error

	for _, route := range testRoutes {
		// Проверка контекста
		select {
		case <-ctx.Done():
			return liveRoutes, ctx.Err()
		default:
		}

		// Разрешаем параметры пути
		resolvedPath := resolvePathParameters(ctx, route, specDoc)

		response, err := client.TestRoute(ctx, route, resolvedPath)
		if err != nil {
			// Логируем ошибку, но продолжаем
			testErrors = append(testErrors, errors.Join(ErrRequestFailed, fmt.Errorf("роут %s %s: %w", route.Method, route.Path, err)))
			continue
		}

		if response != nil && response.Exists {
			liveRoutes = append(liveRoutes, LiveRouteInfo{
				Route:    route,
				Response: response,
			})
		}
	}

	// Выводим предупреждения об ошибках
	if len(testErrors) > 0 {
		for _, e := range testErrors {
			fmt.Printf("Предупреждение: не удалось протестировать %v\n", e)
		}
	}

	return liveRoutes, nil
}

// resolvePathParameters заменяет параметры пути на конкретные значения
// Использует примеры из OpenAPI спецификации или значения по умолчанию
func resolvePathParameters(ctx context.Context, route models.Route, specDoc interface{}) string {
	path := route.Path

	// Проверяем, есть ли параметры в пути
	if !strings.Contains(path, "{") {
		return path
	}

	// Пытаемся использовать OpenAPI спецификацию
	if doc, ok := specDoc.(*openapi3.T); ok && doc != nil {
		params, err := openapi.ExtractPathParameters(ctx, doc, route.Method, route.Path)
		if err == nil && len(params) > 0 {
			return openapi.ReplacePathParameters(path, params)
		}
	}

	// Если не удалось использовать спецификацию, используем значения по умолчанию
	// Заменяем {paramName} на значения по умолчанию
	result := path
	for {
		start := strings.Index(result, "{")
		if start == -1 {
			break
		}
		end := strings.Index(result[start:], "}")
		if end == -1 {
			break
		}
		end += start

		paramName := result[start+1 : end]
		// Определяем значение по умолчанию на основе имени параметра
		defaultValue := getDefaultParamValueFromName(paramName)
		result = result[:start] + defaultValue + result[end+1:]
	}

	return result
}

// getDefaultParamValueFromName возвращает значение по умолчанию на основе имени параметра
func getDefaultParamValueFromName(name string) string {
	nameLower := strings.ToLower(name)
	if strings.Contains(nameLower, "id") {
		return "1"
	}
	return "test"
}
