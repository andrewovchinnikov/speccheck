package frameworks

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/andrewovchinnikov/speccheck/pkg/models"
)

// NetHTTPExtractor извлекает роуты из net/http
type NetHTTPExtractor struct{}

// Name возвращает имя фреймворка
func (e *NetHTTPExtractor) Name() string {
	return frameworkNetHTTP
}

// CanExtract проверяет, может ли экстрактор обработать этот вызов
func (e *NetHTTPExtractor) CanExtract(call *ast.CallExpr, fset *token.FileSet) bool {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		if sel.Sel.Name == netHTTPHandleFuncName {
			if ident, ok := sel.X.(*ast.Ident); ok {
				// Проверяем, что это http.HandleFunc или mux.HandleFunc
				return ident.Name == netHTTPPackageName || ident.Name == muxPackageName
			}
		}
	}
	return false
}

// ExtractRoutes извлекает роуты из вызова функции регистрации роута
func (e *NetHTTPExtractor) ExtractRoutes(call *ast.CallExpr, fset *token.FileSet, filePath string, allNodes map[string]*ast.File) []models.Route {
	var routes []models.Route

	if len(call.Args) < minArgsForHandleFunc {
		return routes
	}

	// Извлекаем путь
	if pathLit, ok := call.Args[0].(*ast.BasicLit); ok && pathLit.Kind == token.STRING {
		path := strings.Trim(pathLit.Value, `"`)
		if IsDynamicPath(path) {
			return routes
		}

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
				Framework: frameworkNetHTTP,
				File:      filePath,
				Line:      fset.Position(call.Pos()).Line,
			})
		}
	}

	return routes
}

// extractMethodsFromHandler анализирует handler функцию и извлекает поддерживаемые HTTP методы
func extractMethodsFromHandler(handlerExpr ast.Expr, allNodes map[string]*ast.File) []string {
	var methods []string
	var handlerFunc *ast.FuncDecl
	var funcName string

	// Определяем имя функции
	switch expr := handlerExpr.(type) {
	case *ast.Ident:
		funcName = expr.Name
	case *ast.SelectorExpr:
		if expr.Sel != nil {
			funcName = expr.Sel.Name
		}
	}

	if funcName == "" {
		return methods
	}

	// Ищем функцию во всех файлах
	for _, node := range allNodes {
		handlerFunc = FindFunctionByName(funcName, node)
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
										if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == netHTTPPackageName {
											method := sel.Sel.Name
											// Преобразуем MethodGet -> GET, MethodPost -> POST и т.д.
											if strings.HasPrefix(method, "Method") {
												method = strings.TrimPrefix(method, "Method")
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
