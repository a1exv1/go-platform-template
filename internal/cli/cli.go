// Package cli — команды генератора go-platform и их вывод.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"strings"

	templatedata "github.com/a1exv1/go-platform-template/template"

	"github.com/a1exv1/go-platform-template/internal/version"
)

// Коды выхода.
const (
	exitOK    = 0
	exitFail  = 1 // ошибка или конфликты слияния
	exitUsage = 2 // неверный вызов
)

const usage = `go-platform — генератор сервисов платформы go-platform.

Команды:
  new <каталог> --module <путь> [--name <имя>] [--with a,b]… [--ci github|gitlab] [--offline] [--no-git]
        создать сервис
  add <возможность>… [--with-requires] [--offline] [--allow-dirty]
        добавить возможности в сервис
  upgrade [--to <версия>] [--offline] [--allow-dirty]
        обновить сервис до версии шаблона
  detach <возможность> [--allow-dirty]
        заморозить файлы возможности: add и upgrade их не трогают
  check
        проверить, что файлы платформы не изменены
  features
        показать возможности шаблона
  render --stamp <файл> --out <каталог> [--owners <файл>]
        служебная: чистая генерация по штампу
  version
        показать версию шаблона

add, upgrade, detach, check и features работают в текущем каталоге; другой — флаг --dir.
`

// errUsage — неверный вызов: печатается подсказка, код выхода 2.
type errUsage struct{ msg string }

func (e *errUsage) Error() string { return e.msg }

func usagef(format string, args ...any) error {
	return &errUsage{msg: fmt.Sprintf(format, args...)}
}

// errReported — команда уже напечатала итог; нужен только код выхода 1.
var errReported = errors.New("reported")

// app — окружение команды: вывод, данные шаблона, запуск внешних программ.
type app struct {
	stdout, stderr io.Writer
	fsys           fs.FS
	version        string
	run            runner
	// other отдаёт чистую генерацию другой версии шаблона.
	other func(ctx context.Context, a *app, ver string, stampData []byte) (string, func(), error)
}

// Main выполняет команду и возвращает код выхода процесса.
func Main(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a := &app{
		stdout: stdout, stderr: stderr,
		fsys: templatedata.FS, version: version.Version,
		run: execRunner{}, other: renderOther,
	}
	return a.main(ctx, args)
}

func (a *app) main(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.stderr, usage)
		return exitUsage
	}
	commands := map[string]func(context.Context, []string) error{
		"new":      a.cmdNew,
		"add":      a.cmdAdd,
		"upgrade":  a.cmdUpgrade,
		"detach":   a.cmdDetach,
		"check":    a.cmdCheck,
		"features": a.cmdFeatures,
		"render":   a.cmdRender,
		"version":  a.cmdVersion,
	}
	switch args[0] {
	case "help", "-h", "--help", "-help":
		fmt.Fprint(a.stdout, usage)
		return exitOK
	}
	cmd, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(a.stderr, "go-platform: нет команды %q\n\n%s", args[0], usage)
		return exitUsage
	}
	err := cmd(ctx, args[1:])
	var eu *errUsage
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, flag.ErrHelp):
		return exitOK
	case errors.Is(err, errReported):
		return exitFail
	case errors.As(err, &eu):
		fmt.Fprintf(a.stderr, "go-platform %s: %s\nСправка: go-platform help\n", args[0], eu.msg)
		return exitUsage
	}
	fmt.Fprintf(a.stderr, "go-platform %s: %s\n", args[0], err)
	return exitFail
}

// flags разбирает флаги команды. В отличие от пакета flag, флаги можно писать
// после позиционных аргументов: «new ./svc --module …».
func (a *app) flags(name string, args []string, setup func(*flag.FlagSet)) ([]string, error) {
	fset := flag.NewFlagSet(name, flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	setup(fset)
	var positional []string
	for {
		if err := fset.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprint(a.stdout, usage)
				return nil, flag.ErrHelp
			}
			if unknown, ok := strings.CutPrefix(err.Error(), "flag provided but not defined: "); ok {
				return nil, usagef("нет флага %s", unknown)
			}
			return nil, usagef("%v", err)
		}
		rest := fset.Args()
		if len(rest) == 0 {
			return positional, nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

func (a *app) cmdVersion(_ context.Context, args []string) error {
	if len(args) != 0 {
		return usagef("у команды нет аргументов")
	}
	fmt.Fprintln(a.stdout, a.version)
	return nil
}
