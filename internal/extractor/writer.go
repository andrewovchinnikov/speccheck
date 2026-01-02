package extractor

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"github.com/andrewovchinnikov/speccheck/pkg/models"
)

// Ошибки записи/чтения роутов
var (
	ErrMarshalFailed   = errors.New("не удалось сериализовать роуты в JSON")
	ErrWriteFailed     = errors.New("не удалось записать файл")
	ErrReadFailed      = errors.New("не удалось прочитать файл")
	ErrUnmarshalFailed = errors.New("не удалось десериализовать JSON")
)

// Константы
const (
	defaultFilePerm = 0644
)

// WriteRoutes записывает роуты в JSON файл
func WriteRoutes(ctx context.Context, routes []models.Route, outputPath string) error {
	// Проверка контекста
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	routesFile := models.RoutesFile{
		Routes: routes,
	}

	data, err := json.MarshalIndent(routesFile, "", "  ")
	if err != nil {
		return errors.Join(ErrMarshalFailed, err)
	}

	if err := os.WriteFile(outputPath, data, defaultFilePerm); err != nil {
		return errors.Join(ErrWriteFailed, err)
	}

	return nil
}

// ReadRoutes читает роуты из JSON файла
func ReadRoutes(ctx context.Context, inputPath string) ([]models.Route, error) {
	// Проверка контекста
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	data, err := os.ReadFile(inputPath)
	if err != nil {
		return nil, errors.Join(ErrReadFailed, err)
	}

	var routesFile models.RoutesFile
	if err := json.Unmarshal(data, &routesFile); err != nil {
		return nil, errors.Join(ErrUnmarshalFailed, err)
	}

	return routesFile.Routes, nil
}
