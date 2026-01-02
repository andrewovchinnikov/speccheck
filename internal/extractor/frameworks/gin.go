package frameworks

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/andrewovchinnikov/speccheck/pkg/models"
)

// GinExtractor извлекает роуты из Gin фреймворка
type GinExtractor struct{}

// Name возвращает имя фреймворка
func (e *GinExtractor) Name() string {
	return frameworkGin
}

// CanExtract проверяет, может ли экстрактор обработать этот вызов
func (e *GinExtractor) CanExtract(call *ast.CallExpr, fset *token.FileSet) bool {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		// Методы Gin: GET, POST, PUT, DELETE, PATCH, HEAD, OPTIONS, Group, Any
		ginMethods := []string{ginMethodGET, ginMethodPOST, ginMethodPUT, ginMethodDELETE, ginMethodPATCH, ginMethodHEAD, ginMethodOPTIONS, ginMethodGroup, ginMethodAny}
		for _, name := range ginMethods {
			if sel.Sel.Name == name {
				return true
			}
		}
	}
	return false
}

// ExtractRoutes извлекает роуты из вызова функции регистрации роута
func (e *GinExtractor) ExtractRoutes(call *ast.CallExpr, fset *token.FileSet, filePath string, allNodes map[string]*ast.File) []models.Route {
	var routes []models.Route

	sel := call.Fun.(*ast.SelectorExpr)
	methodName := sel.Sel.Name

	// Обработка Group() для вложенных роутов
	if methodName == ginMethodGroup {
		return e.extractGroupRoutes(call, fset, filePath)
	}

	// Определяем HTTP метод
	httpMethod := ginMethodToHTTP(methodName)
	if httpMethod == "" {
		return routes
	}

	// Извлекаем путь
	if len(call.Args) > 0 {
		if pathLit, ok := call.Args[0].(*ast.BasicLit); ok && pathLit.Kind == token.STRING {
			path := strings.Trim(pathLit.Value, `"`)
			// Преобразуем Gin формат :id в OpenAPI формат {id}
			path = convertGinPathToOpenAPI(path)
			if !IsDynamicPath(path) {
				routes = append(routes, models.Route{
					Path:      path,
					Method:    httpMethod,
					Framework: frameworkGin,
					File:      filePath,
					Line:      fset.Position(call.Pos()).Line,
				})
			}
		}
	}

	return routes
}

// extractGroupRoutes извлекает роуты из вложенных Group() вызовов
func (e *GinExtractor) extractGroupRoutes(call *ast.CallExpr, fset *token.FileSet, filePath string) []models.Route {
	var routes []models.Route

	if len(call.Args) < minArgsForGroup {
		return routes
	}

	// Извлекаем базовый путь группы
	var basePath string
	if pathLit, ok := call.Args[0].(*ast.BasicLit); ok && pathLit.Kind == token.STRING {
		basePath = strings.Trim(pathLit.Value, `"`)
	}

	// Ищем функцию-колбэк
	if funcLit, ok := call.Args[1].(*ast.FuncLit); ok {
		// Используем общую функцию для извлечения вложенных роутов
		routes = extractNestedRoutesFromCallback(
			funcLit,
			basePath,
			fset,
			filePath,
			frameworkGin,
			ginMethodToHTTP,
		)
	}

	return routes
}

// ginMethodToHTTP преобразует имя метода Gin в HTTP метод
func ginMethodToHTTP(methodName string) string {
	methodMap := map[string]string{
		ginMethodGET:     httpMethodGET,
		ginMethodPOST:    httpMethodPOST,
		ginMethodPUT:     httpMethodPUT,
		ginMethodDELETE:  httpMethodDELETE,
		ginMethodPATCH:   httpMethodPATCH,
		ginMethodHEAD:    httpMethodHEAD,
		ginMethodOPTIONS: httpMethodOPTIONS,
		ginMethodAny:     httpMethodANY, // Специальный метод Gin для всех методов
	}
	return methodMap[methodName]
}

// convertGinPathToOpenAPI преобразует Gin формат :id в OpenAPI формат {id}
func convertGinPathToOpenAPI(path string) string {
	// Заменяем :id на {id}
	// Обрабатываем случаи: :id, :userId, :postId
	result := path
	for {
		start := strings.Index(result, ":")
		if start == -1 {
			break
		}
		// Находим конец параметра (до следующего / или конца строки)
		end := start + 1
		for end < len(result) && result[end] != '/' && result[end] != ' ' {
			end++
		}
		paramName := result[start+1 : end]
		// Заменяем :paramName на {paramName}
		result = result[:start] + "{" + paramName + "}" + result[end:]
	}
	return result
}
