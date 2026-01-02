package frameworks

import (
	"go/ast"
	"go/token"

	"github.com/andrewovchinnikov/speccheck/pkg/models"
)

// extractors хранит зарегистрированные экстракторы
var extractors []FrameworkExtractor

// RegisterExtractor регистрирует экстрактор фреймворка
func RegisterExtractor(extractor FrameworkExtractor) {
	if extractor == nil {
		return
	}
	extractors = append(extractors, extractor)
}

// init регистрирует все экстракторы
func init() {
	RegisterExtractor(&NetHTTPExtractor{})
	RegisterExtractor(&ChiExtractor{})
	RegisterExtractor(&GinExtractor{})
	// Можно добавить другие экстракторы:
	// RegisterExtractor(&FiberExtractor{})
	// RegisterExtractor(&EchoExtractor{})
}

// ExtractFromCall пытается извлечь роуты из вызова функции, используя все зарегистрированные экстракторы
func ExtractFromCall(call *ast.CallExpr, fset *token.FileSet, filePath string, allNodes map[string]*ast.File) []models.Route {
	// Пробуем все зарегистрированные экстракторы
	for _, extractor := range extractors {
		if extractor.CanExtract(call, fset) {
			routes := extractor.ExtractRoutes(call, fset, filePath, allNodes)
			if len(routes) > 0 {
				return routes
			}
		}
	}
	return nil
}
