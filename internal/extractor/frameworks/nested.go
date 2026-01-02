package frameworks

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/andrewovchinnikov/speccheck/pkg/models"
)

// extractNestedRoutesFromCallback извлекает роуты из функции-колбэка
// Используется для обработки вложенных роутов (Route в Chi, Group в Gin)
func extractNestedRoutesFromCallback(
	funcLit *ast.FuncLit,
	basePath string,
	fset *token.FileSet,
	filePath string,
	framework string,
	methodConverter func(string) string,
) []models.Route {
	var routes []models.Route

	ast.Inspect(funcLit.Body, func(n ast.Node) bool {
		if callExpr, ok := n.(*ast.CallExpr); ok {
			if sel, ok := callExpr.Fun.(*ast.SelectorExpr); ok {
				methodName := sel.Sel.Name
				httpMethod := methodConverter(methodName)
				if httpMethod != "" {
					// Извлекаем путь из вложенного вызова
					if len(callExpr.Args) > 0 {
						if pathLit, ok := callExpr.Args[0].(*ast.BasicLit); ok && pathLit.Kind == token.STRING {
							nestedPath := strings.Trim(pathLit.Value, `"`)
							// Преобразуем формат пути (если нужно)
							nestedPath = normalizePathForFramework(nestedPath, framework)
							// Объединяем базовый путь и вложенный путь
							fullPath := CombinePaths(basePath, nestedPath)
							if !IsDynamicPath(fullPath) {
								routes = append(routes, models.Route{
									Path:      fullPath,
									Method:    httpMethod,
									Framework: framework,
									File:      filePath,
									Line:      fset.Position(callExpr.Pos()).Line,
								})
							}
						}
					}
				}
			}
		}
		return true
	})

	return routes
}

// normalizePathForFramework нормализует путь для конкретного фреймворка
func normalizePathForFramework(path, framework string) string {
	switch framework {
	case frameworkGin:
		// Преобразуем Gin формат :id в OpenAPI формат {id}
		return convertGinPathToOpenAPI(path)
	case frameworkChi:
		// Chi уже использует формат {id}
		return path
	default:
		return path
	}
}
