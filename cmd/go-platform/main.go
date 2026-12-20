// Command go-platform создаёт сервис из шаблона платформы, добавляет в него
// возможности и обновляет его до новой версии шаблона.
package main

import (
	"os"

	"github.com/a1exv1/go-platform-template/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr))
}
