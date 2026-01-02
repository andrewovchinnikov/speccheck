package main

import (
	"os"

	"github.com/andrewovchinnikov/speccheck/cmd/speccheck/commands"
)

func main() {
	if err := commands.Execute(); err != nil {
		os.Exit(1)
	}
}

