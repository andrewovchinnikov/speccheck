package extractor

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/andrewovchinnikov/speccheck/pkg/models"
)

// Ошибки извлечения роутов
var (
	ErrInvalidPath    = errors.New("некорректный путь")
	ErrFileReadFailed = errors.New("не удалось прочитать файл")
	ErrParseFailed    = errors.New("не удалось распарсить файл")
)

// Константы
const (
	defaultHTTPMethod = "GET"
	netHTTPFramework  = "net/http"
	goFileExtension   = ".go"
)

// Extract извлекает роуты из Go исходных файлов
func Extract(ctx context.Context, rootPath string) ([]models.Route, error) {
	var routes []models.Route
	var extractErrors []error

	err := filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return errors.Join(ErrFileReadFailed, err)
		}

		// Проверка контекста
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if !strings.HasSuffix(path, goFileExtension) {
			return nil
		}

		fileRoutes, err := extractFromFile(ctx, path)
		if err != nil {
			// Логируем ошибку, но продолжаем обработку других файлов
			extractErrors = append(extractErrors, fmt.Errorf("файл %s: %w", path, err))
			return nil
		}

		routes = append(routes, fileRoutes...)
		return nil
	})

	if err != nil {
		return nil, errors.Join(ErrInvalidPath, err)
	}

	if len(extractErrors) > 0 {
		// Выводим предупреждения, но не прерываем выполнение
		for _, e := range extractErrors {
			fmt.Fprintf(os.Stderr, "Предупреждение: %v\n", e)
		}
	}

	return routes, nil
}

// extractFromFile извлекает роуты из одного Go файла
func extractFromFile(ctx context.Context, filePath string) ([]models.Route, error) {
	// Проверка контекста
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filePath, nil, parser.ParseComments)
	if err != nil {
		return nil, errors.Join(ErrParseFailed, err)
	}

	var routes []models.Route

	ast.Inspect(node, func(n ast.Node) bool {
		// Проверка контекста в процессе обхода AST
		select {
		case <-ctx.Done():
			return false
		default:
		}

		switch x := n.(type) {
		case *ast.CallExpr:
			route := extractRouteFromCall(x, fset, filePath)
			if route != nil {
				routes = append(routes, *route)
			}
		}
		return true
	})

	return routes, nil
}

// extractRouteFromCall извлекает роут из вызова функции регистрации роута
func extractRouteFromCall(call *ast.CallExpr, fset *token.FileSet, filePath string) *models.Route {
	// Проверка на http.HandleFunc или mux.HandleFunc
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		if sel.Sel.Name == "HandleFunc" {
			// Проверка, что это http.HandleFunc или mux.HandleFunc
			if ident, ok := sel.X.(*ast.Ident); ok {
				if ident.Name == "http" || ident.Name == "mux" {
					if len(call.Args) >= 2 {
						if pathLit, ok := call.Args[0].(*ast.BasicLit); ok && pathLit.Kind == token.STRING {
							path := strings.Trim(pathLit.Value, `"`)
							// Игнорируем динамические пути
							if !isDynamicPath(path) {
								return &models.Route{
									Path:      path,
									Method:    defaultHTTPMethod, // По умолчанию для HandleFunc
									Framework: netHTTPFramework,
									File:      filePath,
									Line:      fset.Position(call.Pos()).Line,
								}
							}
						}
					}
				}
			}
		}
	}

	return nil
}

// isDynamicPath проверяет, является ли путь динамически сгенерированным
func isDynamicPath(path string) bool {
	// Простая эвристика: если путь содержит переменные или вызовы функций, он скорее всего динамический
	// Для MVP будем консервативны и не помечаем пути как динамические
	return false
}
