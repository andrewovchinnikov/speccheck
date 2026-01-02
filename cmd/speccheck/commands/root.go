package commands

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "speccheck",
	Short: "Инструмент для проверки соответствия между OpenAPI спецификацией, Go кодом и живым API",
	Long: `speccheck — инструмент командной строки, который помогает обнаружить:
- Незадокументированные эндпоинты (есть в коде или runtime, но нет в OpenAPI)
- Нереализованные эндпоинты (есть в OpenAPI, но возвращают 404)
- Скрытые пути (например, /debug, /metrics), которые работают, но не описаны.`,
}

// Execute запускает корневую команду
func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.PersistentFlags().BoolP("verbose", "v", false, "подробный вывод")
	rootCmd.AddCommand(extractCmd)
	rootCmd.AddCommand(verifyCmd)
}

// getVerbose возвращает значение флага verbose
func getVerbose() bool {
	verbose, _ := rootCmd.Flags().GetBool("verbose")
	return verbose
}

// printError выводит ошибку в stderr
func printError(err error) {
	fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
}

// getContext возвращает контекст для выполнения команд
func getContext() context.Context {
	return context.Background()
}
