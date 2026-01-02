package frameworks

import (
	"go/ast"
	"strings"
)

// IsDynamicPath проверяет, является ли путь динамически сгенерированным
func IsDynamicPath(path string) bool {
	// Простая эвристика: если путь содержит переменные или вызовы функций, он скорее всего динамический
	// Для MVP будем консервативны и не помечаем пути как динамические
	return false
}

// CombinePaths объединяет базовый путь и вложенный путь
func CombinePaths(basePath, nestedPath string) string {
	if basePath == "" {
		return nestedPath
	}
	if nestedPath == "" {
		return basePath
	}
	// Убираем trailing slash из базового пути
	basePath = strings.TrimSuffix(basePath, "/")
	// Убираем leading slash из вложенного пути
	nestedPath = strings.TrimPrefix(nestedPath, "/")
	return basePath + "/" + nestedPath
}

// FindFunctionByName находит функцию по имени в AST файла
func FindFunctionByName(name string, fileNode *ast.File) *ast.FuncDecl {
	if fileNode == nil {
		return nil
	}

	for _, decl := range fileNode.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok {
			if fn.Name != nil && fn.Name.Name == name {
				return fn
			}
		}
	}

	return nil
}
