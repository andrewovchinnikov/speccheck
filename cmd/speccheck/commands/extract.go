package commands

import (
	"context"
	"errors"
	"fmt"

	"github.com/andrewovchinnikov/speccheck/internal/extractor"
	"github.com/spf13/cobra"
)

// Ошибки команды extract
var (
	ErrExtractFailed = errors.New("не удалось извлечь роуты")
	ErrWriteFailed   = errors.New("не удалось записать результаты")
)

// Константы
const (
	defaultOutputFile = "routes.json"
)

var extractCmd = &cobra.Command{
	Use:   "extract [путь]",
	Short: "Извлекает HTTP-роуты из Go исходного кода",
	Long: `Извлекает HTTP-роуты из Go исходных файлов, анализируя регистрацию роутов
в поддерживаемых фреймворках (net/http, chi, gin, fiber).

Результаты сохраняются в JSON файл (по умолчанию routes.json).`,
	Args: cobra.MaximumNArgs(1),
	RunE: runExtract,
}

func init() {
	extractCmd.Flags().StringP("output", "o", defaultOutputFile, "путь к выходному JSON файлу")
	extractCmd.Flags().StringP("path", "p", ".", "путь к директории с Go кодом")
}

// runExtract выполняет команду extract
func runExtract(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Получаем путь из аргументов или флага
	var path string
	if len(args) > 0 {
		path = args[0]
	} else {
		var err error
		path, err = cmd.Flags().GetString("path")
		if err != nil {
			path = "."
		}
	}

	// Получаем путь к выходному файлу
	output, err := cmd.Flags().GetString("output")
	if err != nil {
		output = defaultOutputFile
	}

	// Извлекаем роуты
	routes, err := extractor.Extract(ctx, path)
	if err != nil {
		return errors.Join(ErrExtractFailed, err)
	}

	// Записываем результаты
	if err := extractor.WriteRoutes(ctx, routes, output); err != nil {
		return errors.Join(ErrWriteFailed, err)
	}

	// Выводим результат
	verbose, _ := cmd.Flags().GetBool("verbose")
	if verbose {
		fmt.Printf("Найдено роутов: %d\n", len(routes))
		for _, route := range routes {
			fmt.Printf("  %s %s (%s:%d)\n", route.Method, route.Path, route.File, route.Line)
		}
	} else {
		fmt.Printf("Извлечено %d роутов, сохранено в %s\n", len(routes), output)
	}

	return nil
}
