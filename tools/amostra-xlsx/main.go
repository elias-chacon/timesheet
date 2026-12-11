// Command amostra-xlsx grava o xlsx de amostra da importação (internal/xlsx/amostra)
// no caminho dado. Usado pelo e2e da importação (RF12); dados neutros.
//
//	go run ./tools/amostra-xlsx <saida.xlsx>
package main

import (
	"fmt"
	"os"

	"github.com/elias-chacon/timesheet/internal/xlsx/amostra"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "amostra-xlsx:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("uso: amostra-xlsx <saida.xlsx>")
	}
	arquivo, err := os.Create(args[0])
	if err != nil {
		return err
	}
	if err := amostra.Gravar(arquivo); err != nil {
		arquivo.Close()
		return err
	}
	return arquivo.Close()
}
