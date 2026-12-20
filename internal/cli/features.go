package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/a1exv1/go-platform-template/internal/feature"
	"github.com/a1exv1/go-platform-template/internal/render"
	"github.com/a1exv1/go-platform-template/internal/stamp"
	"github.com/a1exv1/go-platform-template/internal/tree"
)

func (a *app) cmdFeatures(_ context.Context, args []string) error {
	var dir string
	pos, err := a.flags("features", args, func(f *flag.FlagSet) { f.StringVar(&dir, "dir", ".", "") })
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return usagef("у команды нет аргументов")
	}
	set, err := feature.Load(a.fsys)
	if err != nil {
		return err
	}
	// Штамп необязателен: вне сервиса столбца состояния нет.
	st, err := readStamp(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	all, err := set.Resolve(without(set.Names(), stamp.Base))
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
	header := "ВОЗМОЖНОСТЬ\tТРЕБУЕТ\tОПИСАНИЕ"
	if st != nil {
		header = "ВОЗМОЖНОСТЬ\tВ СЕРВИСЕ\tТРЕБУЕТ\tОПИСАНИЕ"
	}
	fmt.Fprintln(w, header)
	for _, f := range all {
		requires := "—"
		if len(f.Requires) > 0 {
			requires = strings.Join(f.Requires, ", ")
		}
		if st == nil {
			if f.Name == stamp.Base {
				requires = "всегда"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\n", f.Name, requires, f.Summary)
			continue
		}
		state := "нет"
		switch {
		case f.Name == stamp.Base:
			state = "всегда"
		case st.Has(f.Name):
			state = "да"
			for _, d := range st.Detached() {
				if d == f.Name {
					state = "отсоединена"
				}
			}
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", f.Name, state, requires, f.Summary)
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("вывод: %w", err)
	}
	return nil
}

func without(list []string, drop string) []string {
	var out []string
	for _, s := range list {
		if s != drop {
			out = append(out, s)
		}
	}
	return out
}

// readStamp читает штамп сервиса из каталога dir.
func readStamp(dir string) (*stamp.Stamp, error) {
	data, err := os.ReadFile(filepath.Join(dir, stamp.File)) //nolint:gosec // G304: каталог сервиса задаёт пользователь
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("в каталоге %s нет %s — это не сервис из шаблона: %w", dir, stamp.File, fs.ErrNotExist)
		}
		return nil, fmt.Errorf("прочитать штамп: %w", err)
	}
	return stamp.Parse(data)
}

// cmdRender — замороженный контракт между версиями генератора: чистая
// генерация по штампу. Её вызывает upgrade генератора другой версии.
func (a *app) cmdRender(_ context.Context, args []string) error {
	var stampFile, out, owners string
	pos, err := a.flags("render", args, func(f *flag.FlagSet) {
		f.StringVar(&stampFile, "stamp", "", "")
		f.StringVar(&out, "out", "", "")
		f.StringVar(&owners, "owners", "", "")
	})
	if err != nil {
		return err
	}
	if len(pos) != 0 || stampFile == "" || out == "" {
		return usagef("нужны флаги --stamp <файл> и --out <каталог>")
	}
	data, err := os.ReadFile(stampFile) //nolint:gosec // G304: файл штампа задаёт пользователь
	if err != nil {
		return fmt.Errorf("прочитать штамп: %w", err)
	}
	st, err := stamp.Parse(data)
	if err != nil {
		return err
	}
	if st.Template != a.version {
		return fmt.Errorf("штамп версии %s, а генератор — %s: чистую генерацию делает генератор той же версии", st.Template, a.version)
	}
	res, err := render.Render(a.fsys, a.version, render.SpecOf(st))
	if err != nil {
		return err
	}
	if err := writeNewDir(out, res); err != nil {
		return err
	}
	if owners == "" {
		return nil
	}
	return writeOwners(owners, res.Tree)
}

// owner — запись файла владельцев: класс файла и возможность, которой он
// принадлежит (у собираемых и сгенерированных файлов возможности нет).
type owner struct {
	Class   tree.Class `json:"class"`
	Feature string     `json:"feature,omitempty"`
}

// writeOwners записывает владельцев файлов генерации: путь → класс и
// возможность. По этому файлу upgrade другой версии узнаёт, чьи файлы
// исчезли из шаблона.
func writeOwners(path string, t *tree.Tree) error {
	owners := map[string]owner{}
	for _, p := range t.Paths() {
		f, _ := t.Get(p)
		owners[p] = owner{Class: f.Class, Feature: f.Feature}
	}
	data, err := json.MarshalIndent(owners, "", "  ")
	if err != nil {
		return fmt.Errorf("владельцы файлов: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), tree.FileMode); err != nil { //nolint:gosec // G306: права исходного кода сервиса
		return fmt.Errorf("записать владельцев файлов: %w", err)
	}
	return nil
}
