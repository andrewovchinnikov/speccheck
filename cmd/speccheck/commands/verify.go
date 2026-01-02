package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/andrewovchinnikov/speccheck/internal/verifier"
	"github.com/andrewovchinnikov/speccheck/pkg/models"
	"github.com/spf13/cobra"
)

// Ошибки команды verify
var (
	ErrVerifyFailed    = errors.New("не удалось выполнить проверку")
	ErrSpecPathNotSet  = errors.New("не указан путь к OpenAPI спецификации")
	ErrTargetURLNotSet = errors.New("не указан URL целевого API")
)

// Константы
const (
	defaultRoutesFile = "routes.json"
)

var verifyCmd = &cobra.Command{
	Use:   "verify",
	Short: "Проверяет соответствие между OpenAPI спецификацией, кодом и живым API",
	Long: `Сравнивает роуты из трёх источников:
- OpenAPI спецификация (--spec)
- Роуты из кода (--routes, по умолчанию routes.json)
- Живое API (--target)

Выводит отчёт о несоответствиях.`,
	RunE: runVerify,
}

func init() {
	verifyCmd.Flags().StringP("spec", "s", "", "путь к OpenAPI спецификации (обязательно)")
	verifyCmd.Flags().StringP("routes", "r", defaultRoutesFile, "путь к файлу routes.json")
	verifyCmd.Flags().StringP("target", "t", "", "URL запущенного API (обязательно)")
	verifyCmd.Flags().StringArrayP("header", "H", []string{}, "HTTP заголовок (можно указать несколько раз)")
	if err := verifyCmd.MarkFlagRequired("spec"); err != nil {
		// Игнорируем ошибку, так как это инициализация и флаг точно существует
		_ = err
	}
	if err := verifyCmd.MarkFlagRequired("target"); err != nil {
		// Игнорируем ошибку, так как это инициализация и флаг точно существует
		_ = err
	}
}

// runVerify выполняет команду verify
func runVerify(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Получаем параметры
	specPath, err := cmd.Flags().GetString("spec")
	if err != nil {
		return errors.Join(ErrSpecPathNotSet, err)
	}

	routesPath, err := cmd.Flags().GetString("routes")
	if err != nil {
		routesPath = defaultRoutesFile
	}

	targetURL, err := cmd.Flags().GetString("target")
	if err != nil {
		return errors.Join(ErrTargetURLNotSet, err)
	}

	// Парсим заголовки
	headerStrings, err := cmd.Flags().GetStringArray("header")
	if err != nil {
		headerStrings = []string{}
	}

	headers := parseHeaders(headerStrings)

	// Создаём верификатор
	v, err := verifier.NewVerifier(ctx, specPath, routesPath, targetURL, headers)
	if err != nil {
		return errors.Join(ErrVerifyFailed, err)
	}

	// Выполняем проверку
	result := v.Verify(ctx)

	// Выводим результаты
	printVerificationResults(result)

	return nil
}

// parseHeaders парсит массив строк заголовков в map
func parseHeaders(headerStrings []string) map[string]string {
	headers := make(map[string]string)
	for _, h := range headerStrings {
		parts := strings.SplitN(h, ":", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])
			if key != "" && value != "" {
				headers[key] = value
			}
		}
	}
	return headers
}

// printVerificationResults выводит результаты проверки
func printVerificationResults(result *models.ComparisonResult) {
	if result == nil {
		fmt.Println("Результаты проверки недоступны")
		return
	}

	fmt.Println("\n=== Результаты проверки ===")

	if len(result.AllMatch) > 0 {
		fmt.Printf("\n✓ Роуты во всех источниках (%d):\n", len(result.AllMatch))
		for _, route := range result.AllMatch {
			fmt.Printf("  %s %s\n", route.Method, route.Path)
		}
	}

	if len(result.SpecOnly) > 0 {
		fmt.Printf("\n⚠ Роуты только в спецификации (%d):\n", len(result.SpecOnly))
		for _, route := range result.SpecOnly {
			fmt.Printf("  %s %s\n", route.Method, route.Path)
		}
	}

	if len(result.CodeOnly) > 0 {
		fmt.Printf("\n⚠ Роуты только в коде (%d):\n", len(result.CodeOnly))
		for _, route := range result.CodeOnly {
			fmt.Printf("  %s %s (%s:%d)\n", route.Method, route.Path, route.File, route.Line)
		}
	}

	if len(result.LiveOnly) > 0 {
		fmt.Printf("\n⚠ Роуты только в живом API (%d):\n", len(result.LiveOnly))
		for _, route := range result.LiveOnly {
			fmt.Printf("  %s %s\n", route.Method, route.Path)
		}
	}

	if len(result.Mismatches) > 0 {
		fmt.Printf("\n✗ Роуты с несоответствиями (%d):\n", len(result.Mismatches))
		for _, mismatch := range result.Mismatches {
			fmt.Printf("  %s %s\n", mismatch.Route.Method, mismatch.Route.Path)
			fmt.Printf("    └─ %s\n", mismatch.Reason)
			if len(mismatch.ValidationErrs) > 0 {
				fmt.Printf("    └─ Ошибки валидации формата ответа:\n")
				for _, err := range mismatch.ValidationErrs {
					fmt.Printf("      • %s\n", err)
				}
			}
			if mismatch.Route.File != "" {
				fmt.Printf("    └─ Файл: %s:%d\n", mismatch.Route.File, mismatch.Route.Line)
			}
		}
	}

	// Итоговая статистика
	total := len(result.AllMatch) + len(result.SpecOnly) + len(result.CodeOnly) + len(result.LiveOnly) + len(result.Mismatches)
	fmt.Printf("\n---\nВсего роутов: %d\n", total)
}
