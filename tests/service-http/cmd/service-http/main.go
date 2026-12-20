// Command service-http — точка входа сервиса: сборка и запуск — в internal/bootstrap.
package main

import (
	"os"

	"github.com/a1exv1/go-platform-template/tests/service-http/internal/bootstrap"
)

func main() {
	os.Exit(bootstrap.Main())
}
