package frameworks

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/andrewovchinnikov/speccheck/pkg/models"
)

// ChiExtractor извлекает роуты из Chi фреймворка
type ChiExtractor struct{}

// Name возвращает имя фреймворка
func (e *ChiExtractor) Name() string {
	return frameworkChi
}

// CanExtract проверяет, может ли экстрактор обработать этот вызов
func (e *ChiExtractor) CanExtract(call *ast.CallExpr, fset *token.FileSet) bool {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		// Методы Chi: Get, Post, Put, Delete, Patch, Head, Options, Route
		chiMethods := []string{chiMethodGet, chiMethodPost, chiMethodPut, chiMethodDelete, chiMethodPatch, chiMethodHead, chiMethodOptions, chiMethodRoute}
		for _, name := range chiMethods {
			if sel.Sel.Name == name {
				return true
			}
		}
	}
	return false
}

// ExtractRoutes извлекает роуты из вызова функции регистрации роута
func (e *ChiExtractor) ExtractRoutes(call *ast.CallExpr, fset *token.FileSet, filePath string, allNodes map[string]*ast.File) []models.Route {
	var routes []models.Route

	sel := call.Fun.(*ast.SelectorExpr)
	methodName := sel.Sel.Name

	// Определяем HTTP метод из имени функции
	httpMethod := chiMethodToHTTP(methodName)
	if httpMethod == "" && methodName != chiMethodRoute {
		return routes
	}

	// Обработка Route() для вложенных роутов
	if methodName == chiMethodRoute {
		return e.extractNestedRoutes(call, fset, filePath)
	}

	// Извлекаем путь
	if len(call.Args) > 0 {
		if pathLit, ok := call.Args[0].(*ast.BasicLit); ok && pathLit.Kind == token.STRING {
			path := strings.Trim(pathLit.Value, `"`)
			if !IsDynamicPath(path) {
				routes = append(routes, models.Route{
					Path:      path,
					Method:    httpMethod,
					Framework: frameworkChi,
					File:      filePath,
					Line:      fset.Position(call.Pos()).Line,
				})
			}
		}
	}

	return routes
}

// extractNestedRoutes извлекает роуты из вложенных Route() вызовов
func (e *ChiExtractor) extractNestedRoutes(call *ast.CallExpr, fset *token.FileSet, filePath string) []models.Route {
	var routes []models.Route

	if len(call.Args) < minArgsForRoute {
		return routes
	}

	// Извлекаем базовый путь
	var basePath string
	if pathLit, ok := call.Args[0].(*ast.BasicLit); ok && pathLit.Kind == token.STRING {
		basePath = strings.Trim(pathLit.Value, `"`)
	}

	// Ищем функцию-колбэк в аргументах
	if funcLit, ok := call.Args[1].(*ast.FuncLit); ok {
		// Используем общую функцию для извлечения вложенных роутов
		routes = extractNestedRoutesFromCallback(
			funcLit,
			basePath,
			fset,
			filePath,
			frameworkChi,
			chiMethodToHTTP,
		)
	}

	return routes
}

// chiMethodToHTTP преобразует имя метода Chi в HTTP метод
func chiMethodToHTTP(methodName string) string {
	methodMap := map[string]string{
		chiMethodGet:     httpMethodGET,
		chiMethodPost:    httpMethodPOST,
		chiMethodPut:     httpMethodPUT,
		chiMethodDelete:  httpMethodDELETE,
		chiMethodPatch:   httpMethodPATCH,
		chiMethodHead:    httpMethodHEAD,
		chiMethodOptions: httpMethodOPTIONS,
	}
	return methodMap[methodName]
}
