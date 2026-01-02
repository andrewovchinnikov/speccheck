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

	"github.com/andrewovchinnikov/speccheck/internal/extractor/frameworks"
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

	// Сначала собираем все Go файлы
	var goFiles []string
	err := filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return errors.Join(ErrFileReadFailed, err)
		}
		if strings.HasSuffix(path, goFileExtension) {
			goFiles = append(goFiles, path)
		}
		return nil
	})

	if err != nil {
		return nil, errors.Join(ErrInvalidPath, err)
	}

	// Парсим все файлы для поиска функций
	fileNodes := make(map[string]*ast.File)
	fset := token.NewFileSet()
	for _, filePath := range goFiles {
		// Проверка контекста
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		node, err := parser.ParseFile(fset, filePath, nil, parser.ParseComments)
		if err != nil {
			extractErrors = append(extractErrors, errors.Join(ErrParseFailed, fmt.Errorf("файл %s: %w", filePath, err)))
			continue
		}
		fileNodes[filePath] = node
	}

	// Теперь извлекаем роуты из всех файлов
	for _, filePath := range goFiles {
		// Проверка контекста
		select {
		case <-ctx.Done():
			return routes, ctx.Err()
		default:
		}

		node, ok := fileNodes[filePath]
		if !ok {
			continue
		}

		fileRoutes, err := extractFromFileWithNodes(ctx, filePath, node, fileNodes)
		if err != nil {
			extractErrors = append(extractErrors, errors.Join(ErrFileReadFailed, fmt.Errorf("файл %s: %w", filePath, err)))
			continue
		}

		routes = append(routes, fileRoutes...)
	}

	if len(extractErrors) > 0 {
		// Выводим предупреждения, но не прерываем выполнение
		for _, e := range extractErrors {
			fmt.Fprintf(os.Stderr, "Предупреждение: %v\n", e)
		}
	}

	return routes, nil
}

// extractFromFileWithNodes извлекает роуты из одного Go файла с использованием уже распарсенных файлов
func extractFromFileWithNodes(ctx context.Context, filePath string, node *ast.File, allNodes map[string]*ast.File) ([]models.Route, error) {
	// Проверка контекста
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	fset := token.NewFileSet()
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
			// Пытаемся извлечь роуты через зарегистрированные экстракторы фреймворков
			fileRoutes := frameworks.ExtractFromCall(x, fset, filePath, allNodes)
			if len(fileRoutes) > 0 {
				routes = append(routes, fileRoutes...)
			} else {
				// Fallback на старый метод для обратной совместимости
				fileRoutes = extractRoutesFromCall(x, fset, filePath, allNodes)
				if len(fileRoutes) > 0 {
					routes = append(routes, fileRoutes...)
				} else {
					route := extractRouteFromCall(x, fset, filePath)
					if route != nil {
						routes = append(routes, *route)
					}
				}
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
							if !frameworks.IsDynamicPath(path) {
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

// extractRoutesFromCall извлекает все роуты из вызова функции регистрации роута
// Анализирует handler функцию, чтобы определить поддерживаемые HTTP методы
func extractRoutesFromCall(call *ast.CallExpr, fset *token.FileSet, filePath string, allNodes map[string]*ast.File) []models.Route {
	var routes []models.Route

	// Проверка на http.HandleFunc или mux.HandleFunc
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		if sel.Sel.Name == "HandleFunc" {
			if ident, ok := sel.X.(*ast.Ident); ok {
				if ident.Name == "http" || ident.Name == "mux" {
					if len(call.Args) >= 2 {
						if pathLit, ok := call.Args[0].(*ast.BasicLit); ok && pathLit.Kind == token.STRING {
							path := strings.Trim(pathLit.Value, `"`)
							if !frameworks.IsDynamicPath(path) {
								// Пытаемся определить методы из handler функции
								methods := extractMethodsFromHandler(call.Args[1], allNodes)
								if len(methods) == 0 {
									// Если не удалось определить методы, используем дефолтный
									methods = []string{defaultHTTPMethod}
								}

								// Создаем роут для каждого метода
								for _, method := range methods {
									routes = append(routes, models.Route{
										Path:      path,
										Method:    method,
										Framework: netHTTPFramework,
										File:      filePath,
										Line:      fset.Position(call.Pos()).Line,
									})
								}
							}
						}
					}
				}
			}
		}
	}

	return routes
}

// extractMethodsFromHandler анализирует handler функцию и извлекает поддерживаемые HTTP методы
func extractMethodsFromHandler(handlerExpr ast.Expr, allNodes map[string]*ast.File) []string {
	var methods []string

	// Пытаемся найти функцию-обработчик
	var handlerFunc *ast.FuncDecl
	var funcName string

	switch expr := handlerExpr.(type) {
	case *ast.Ident:
		// Прямая ссылка на функцию: UsersHandler
		funcName = expr.Name
	case *ast.SelectorExpr:
		// Селектор: handlers.UsersHandler
		if expr.Sel != nil {
			funcName = expr.Sel.Name
		}
	}

	if funcName == "" {
		return methods
	}

	// Ищем функцию во всех файлах
	for _, node := range allNodes {
		handlerFunc = frameworks.FindFunctionByName(funcName, node)
		if handlerFunc != nil {
			break
		}
	}

	if handlerFunc == nil {
		return methods
	}

	// Ищем switch по r.Method в теле функции
	ast.Inspect(handlerFunc.Body, func(n ast.Node) bool {
		switch stmt := n.(type) {
		case *ast.SwitchStmt:
			// Проверяем, что это switch по r.Method
			if sel, ok := stmt.Tag.(*ast.SelectorExpr); ok {
				if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == "r" {
					if sel.Sel.Name == "Method" {
						// Извлекаем методы из case'ов
						for _, stmt := range stmt.Body.List {
							if caseClause, ok := stmt.(*ast.CaseClause); ok {
								for _, expr := range caseClause.List {
									if sel, ok := expr.(*ast.SelectorExpr); ok {
										if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == "http" {
											method := sel.Sel.Name
											// Преобразуем MethodGet -> GET, MethodPost -> POST и т.д.
											if strings.HasPrefix(method, "Method") {
												method = strings.TrimPrefix(method, "Method")
												// Преобразуем в верхний регистр: Get -> GET, Post -> POST
												method = strings.ToUpper(method)
												methods = append(methods, method)
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
		return true
	})

	return methods
}
