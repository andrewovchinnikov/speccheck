package http

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/andrewovchinnikov/speccheck/pkg/models"
)

// Ошибки HTTP клиента
var (
	ErrInvalidURL      = errors.New("некорректный URL")
	ErrRequestFailed   = errors.New("не удалось выполнить HTTP запрос")
	ErrInvalidResponse = errors.New("некорректный ответ сервера")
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

// TestRoute проверяет, существует ли роут в живом API
func (c *Client) TestRoute(ctx context.Context, route models.Route) (bool, error) {
	// Проверка контекста
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	default:
	}

	if c == nil {
		return false, errors.New("клиент не инициализирован")
	}

	url := c.baseURL + route.Path

	req, err := http.NewRequestWithContext(ctx, route.Method, url, nil)
	if err != nil {
		return false, errors.Join(ErrInvalidURL, err)
	}

	// Добавляем кастомные заголовки
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return false, errors.Join(ErrRequestFailed, err)
	}
	defer resp.Body.Close()

	// Читаем тело ответа, чтобы убедиться, что соединение завершено
	io.Copy(io.Discard, resp.Body)

	// Считаем 2xx, 3xx, 4xx (кроме 404) как существующий роут
	// 404 означает, что роут не существует
	// 5xx может означать ошибку сервера, но роут существует
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}

	return true, nil
}

// ExtractLiveRoutes извлекает роуты из живого API, тестируя переданные пути
// ВАЖНО: функция тестирует только переданные роуты. Роуты, которые существуют
// в API, но не переданы в testRoutes, не будут обнаружены.
// Для обнаружения "скрытых" роутов нужны дополнительные методы (brute force,
// анализ конфигов, интеграция с другими инструментами).
func ExtractLiveRoutes(ctx context.Context, client *Client, testRoutes []models.Route) ([]models.Route, error) {
	if client == nil {
		return nil, errors.New("клиент не инициализирован")
	}

	var liveRoutes []models.Route
	var testErrors []error

	for _, route := range testRoutes {
		// Проверка контекста
		select {
		case <-ctx.Done():
			return liveRoutes, ctx.Err()
		default:
		}

		exists, err := client.TestRoute(ctx, route)
		if err != nil {
			// Логируем ошибку, но продолжаем
			testErrors = append(testErrors, fmt.Errorf("роут %s %s: %w", route.Method, route.Path, err))
			continue
		}

		if exists {
			liveRoutes = append(liveRoutes, route)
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
