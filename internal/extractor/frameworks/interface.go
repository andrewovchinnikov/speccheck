package frameworks

import (
	"go/ast"
	"go/token"

	"github.com/andrewovchinnikov/speccheck/pkg/models"
)

// FrameworkExtractor интерфейс для извлечения роутов из разных фреймворков
type FrameworkExtractor interface {
	// Name возвращает имя фреймворка
	Name() string

	// CanExtract проверяет, может ли экстрактор обработать этот вызов
	CanExtract(call *ast.CallExpr, fset *token.FileSet) bool

	// ExtractRoutes извлекает роуты из вызова функции
	// allNodes используется для поиска функций и анализа вложенных структур
	ExtractRoutes(call *ast.CallExpr, fset *token.FileSet, filePath string, allNodes map[string]*ast.File) []models.Route
}
